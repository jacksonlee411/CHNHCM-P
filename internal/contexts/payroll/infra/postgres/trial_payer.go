package postgres

import (
	"context"
	"slices"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func samePayerEvidence(a, b p.PayerAdoption) bool {
	return a.EntityVersion == b.EntityVersion && a.EntityRevision == b.EntityRevision &&
		a.PurposeVersion == b.PurposeVersion && a.Declaration == b.Declaration && slices.Equal(a.Bindings, b.Bindings)
}

func validPayerEvidence(a p.PayerAdoption) bool {
	return a.Period.Valid() && f.ValidID(a.EntityVersion) && f.ValidID(a.EntityRevision) &&
		f.ValidID(a.PurposeVersion) && f.ValidID(a.Declaration) && len(a.Bindings) <= 2 &&
		!slices.ContainsFunc(a.Bindings, func(id string) bool { return !f.ValidID(id) })
}

func completePayerWindow(span f.Period, uses []p.PayerAdoption) bool {
	next := span.From
	for _, a := range uses {
		if !validPayerEvidence(a) || a.From != next || a.Until == "" {
			return false
		}
		next = a.Until
	}
	return len(uses) > 0 && span.Valid() && next == span.Until
}

// A line may cover just one item or day. Its member records the whole
// attribution window, even if the line's amount is zero.
func payerLines(t p.Trial, part p.AttributionSegment) ([]p.PayerAdoption, error) {
	var saved []p.PayerAdoption
	for _, line := range t.Lines {
		if line.Member == nil || !line.Period.Overlaps(part.Period) || memberSegment(part.Period, line.Member) != part {
			continue
		}
		uses := line.Member.Legal
		if !completePayerWindow(part.Period, uses) || saved != nil && !samePayerWindow(saved, uses) {
			return nil, unverifiedPayer()
		}
		saved = uses
	}
	return saved, nil
}

func samePayerWindow(a, b []p.PayerAdoption) bool {
	return slices.EqualFunc(a, b, func(x, y p.PayerAdoption) bool {
		return x.Period == y.Period && samePayerEvidence(x, y)
	})
}

// References are positions in the original, unfiltered membership or group.
func payerReference(uses []p.PayerAdoption, actual p.PayerAdoption) int {
	for i, a := range uses {
		if validPayerEvidence(a) && a.From <= actual.From && (a.Until == "" || a.Until >= actual.Until) && samePayerEvidence(a, actual) {
			return i + 1
		}
	}
	return 0
}

type trialPayerSource struct {
	membership, group         string
	share, shareUse, groupUse int
	direct                    p.PayerAdoption
}

func payerSource(m memberWindow, actual p.PayerAdoption) trialPayerSource {
	if n := payerReference(m.shareLegal, actual); n != 0 && m.sharePosition > 0 {
		return trialPayerSource{membership: m.basis.Membership, share: m.sharePosition, shareUse: n}
	}
	if n := payerReference(m.basis.Group.Legal, actual); n != 0 {
		return trialPayerSource{group: m.basis.Group.Revision, groupUse: n}
	}
	return trialPayerSource{direct: actual}
}

func (s *Store) saveTrialPayers(ctx context.Context, u *unit, t p.Trial, members []memberWindow) error {
	if len(members) != len(t.Attributions) {
		return notRegular()
	}
	for i, m := range members {
		part := t.Attributions[i]
		if memberSegment(m.span, &m.basis) != part || !completePayerWindow(m.span, m.basis.Legal) {
			return notRegular()
		}
		lines, err := payerLines(t, part)
		if err != nil {
			return err
		}
		if lines != nil {
			if !samePayerWindow(lines, m.basis.Legal) {
				return notRegular()
			}
			continue
		}
		for j, a := range m.basis.Legal {
			r := payerSource(m, a)
			d := r.direct
			var bindings [2]string
			copy(bindings[:], d.Bindings)
			_, err := u.tx.Exec(ctx, `INSERT INTO payroll.trial_payer_adoption
(instance_id,trial_id,attribution,position,segment_count,period,
 membership_revision,share_position,share_use,group_revision,group_use,
 entity_version,entity_revision,purpose_version,declaration,first_binding,second_binding)
VALUES ($1,$2,$3,$4,$5,daterange($6,$7,'[)'),nullif($8,'')::uuid,nullif($9::integer,0),nullif($10::integer,0),
 nullif($11,'')::uuid,nullif($12::integer,0),nullif($13,'')::uuid,nullif($14,'')::uuid,
 nullif($15,'')::uuid,nullif($16,'')::uuid,nullif($17,'')::uuid,nullif($18,'')::uuid)`,
				s.Instance, t.ID, i+1, j+1, len(m.basis.Legal), a.From, a.Until,
				r.membership, r.share, r.shareUse, r.group, r.groupUse, d.EntityVersion, d.EntityRevision,
				d.PurposeVersion, d.Declaration, bindings[0], bindings[1])
			if err != nil {
				return err
			}
		}
	}
	return nil
}

type trialUse struct {
	position, count int
	adoption        p.PayerAdoption
}

func (s *Store) originalTrialPayers(ctx context.Context, u *unit, t p.Trial, i int) ([]p.PayerAdoption, error) {
	part := t.Attributions[i]
	lines, err := payerLines(t, part)
	if err != nil {
		return nil, err
	}
	rows, err := u.tx.Query(ctx, `SELECT position,segment_count,lower(period)::text,upper(period)::text,
coalesce(entity_version::text,''),coalesce(entity_revision::text,''),coalesce(purpose_version::text,''),coalesce(declaration::text,''),
array_remove(ARRAY[first_binding::text,second_binding::text],NULL),
CASE WHEN membership_revision=$4 THEN payroll.share_payer_use_value(instance_id,membership_revision,share_position,share_use)
 WHEN group_revision=$5 THEN payroll.group_payer_use_value(instance_id,group_revision,group_use) END
FROM payroll.trial_payer_adoption WHERE instance_id=$1 AND trial_id=$2 AND attribution=$3 ORDER BY position`,
		s.Instance, t.ID, i+1, part.Membership, part.GroupRevision)
	if err != nil {
		return nil, err
	}
	uses, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (v trialUse, err error) {
		a := &v.adoption
		var ref *p.PayerAdoption
		err = row.Scan(&v.position, &v.count, &a.From, &a.Until, &a.EntityVersion, &a.EntityRevision, &a.PurposeVersion, &a.Declaration, &a.Bindings, &ref)
		if err == nil && ref != nil {
			span := a.Period
			if !validPayerEvidence(*ref) || ref.From > span.From || ref.Until != "" && ref.Until < span.Until {
				return v, unverifiedPayer()
			}
			*a = *ref
			a.Period = span
		}
		return
	})
	if err != nil {
		return nil, err
	}
	if lines != nil {
		if len(uses) != 0 {
			return nil, unverifiedPayer()
		}
		return lines, nil
	}
	saved := make([]p.PayerAdoption, len(uses))
	for j, v := range uses {
		if v.count != len(uses) || v.position != j+1 {
			return nil, unverifiedPayer()
		}
		saved[j] = v.adoption
	}
	if !completePayerWindow(part.Period, saved) {
		return nil, unverifiedPayer()
	}
	return saved, nil
}

// Neither a stale decision nor an inaccessible row. Returning a local
// conflict here could drop an unverified candidate from a complete list.
func unverifiedPayer() error {
	return f.Fail(503, "M10_VERIFICATION", "工资付款依据暂时无法核实")
}

// A stale or superseded plan may be excluded only after its immutable
// payer evidence is known. Never infer the evidence from today's group.
func (s *Store) checkOriginalPayers(ctx context.Context, u *unit, trials []p.Trial) error {
	if len(trials) == 0 {
		return unverifiedPayer()
	}
	for _, trial := range trials {
		if len(trial.Attributions) == 0 {
			return unverifiedPayer()
		}
		for i := range trial.Attributions {
			if _, err := s.originalTrialPayers(ctx, u, trial, i); err != nil {
				return err
			}
		}
	}
	return nil
}
