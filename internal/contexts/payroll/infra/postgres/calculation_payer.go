package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

const payerOptionColumns = `payer_id::text,lower(effective)::text,revision::text,
coalesce(predecessor::text,''),recorded_at,eligibility_override,deleted`

func scanPayerOption(row pgx.Row) (p.PayerCalculationOption, error) {
	var out p.PayerCalculationOption
	var at time.Time
	err := row.Scan(&out.Payer, &out.From, &out.Revision, &out.Predecessor, &at, &out.EligibilityOverride, &out.Deleted)
	if err == nil {
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
	}
	return out, err
}

func (s *Store) payerOptionAt(ctx context.Context, u *unit, payer, day string) (p.PayerCalculationOption, error) {
	value, err := scanPayerOption(u.tx.QueryRow(ctx, `SELECT `+payerOptionColumns+`
FROM payroll.calculation_payer_period WHERE instance_id=$1 AND payer_id=$2 AND period @> $3::date`, s.Instance, payer, day))
	if errors.Is(err, pgx.ErrNoRows) {
		return p.PayerCalculationOption{Payer: payer, From: day}, nil
	}
	return value, err
}

func (s *Store) payerOptionOriginal(ctx context.Context, u *unit, payer, revision string) (p.PayerCalculationOption, error) {
	value, err := scanPayerOption(u.tx.QueryRow(ctx, `SELECT `+payerOptionColumns+`
FROM payroll.calculation_payer_option WHERE instance_id=$1 AND payer_id=$2 AND revision=$3`, s.Instance, payer, revision))
	if errors.Is(err, pgx.ErrNoRows) {
		return value, missing()
	}
	return value, err
}

func (s *Store) payerOptionScope(ctx context.Context, u *unit, value p.PayerCalculationOption) (CalculationPolicyFact, error) {
	fact := CalculationPolicyFact{PayerOption: &value}
	var until string
	err := u.tx.QueryRow(ctx, `SELECT coalesce(min(lower(period))::text,'') FROM payroll.calculation_payer_period
WHERE instance_id=$1 AND payer_id=$2 AND lower(period)>$3::date`, s.Instance, value.Payer, value.From).Scan(&until)
	if err != nil {
		return fact, err
	}
	rows, err := u.tx.Query(ctx, `SELECT employer_id::text,definition_id::text,group_id::text,
lower(g.period * s.span)::text,coalesce(upper(g.period * s.span)::text,'')
FROM payroll.group_period g CROSS JOIN (SELECT daterange($3::date,nullif($4,'')::date,'[)') span) s
WHERE g.instance_id=$1 AND g.employer_id=$2 AND g.period && s.span ORDER BY g.group_id,lower(g.period)`, s.Instance, value.Payer, value.From, until)
	if err != nil {
		return fact, err
	}
	fact.Scope, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (span InputPolicyScope, err error) {
		err = row.Scan(&span.Payer, &span.Definition, &span.Group, &span.From, &span.Until)
		return
	})
	if len(fact.Scope) == 0 {
		fact.Scope = []InputPolicyScope{{PayrollAttribution: a.PayrollAttribution{Payer: value.Payer}, Period: f.Period{From: value.From, Until: until}}}
	}
	return fact, err
}

// Restored rows have a current period again. Superseded rows and
// tombstones must use the group timeline at the instant they left it.
func (s *Store) storedPayerScope(ctx context.Context, u *unit, value p.PayerCalculationOption) (CalculationPolicyFact, error) {
	fact := CalculationPolicyFact{PayerOption: &value}
	var live bool
	if err := u.tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM payroll.calculation_payer_period
WHERE instance_id=$1 AND payer_id=$2 AND revision=$3)`, s.Instance, value.Payer, value.Revision).Scan(&live); err != nil {
		return fact, err
	}
	if live {
		return s.payerOptionScope(ctx, u, value)
	}
	var at time.Time
	var until string
	err := u.tx.QueryRow(ctx, `WITH revisions AS (
 SELECT ordinal,revision,lower(effective) AS start_day,deleted,recorded_at
 FROM payroll.calculation_payer_option WHERE instance_id=$1 AND payer_id=$2
), boundary AS (
 SELECT b.ordinal,b.recorded_at FROM revisions a JOIN revisions b ON b.start_day=a.start_day
 WHERE a.revision=$3 AND (a.deleted AND b.ordinal=a.ordinal OR NOT a.deleted AND b.ordinal>a.ordinal)
 ORDER BY b.ordinal LIMIT 1
), latest AS (
 SELECT DISTINCT ON (r.start_day) r.* FROM revisions r,boundary b
 WHERE r.ordinal<b.ordinal ORDER BY r.start_day,r.ordinal DESC
), actual AS (
 SELECT revision,start_day,lead(start_day) OVER (ORDER BY start_day) AS next_day
 FROM latest WHERE NOT deleted
)
SELECT b.recorded_at,coalesce(a.next_day::text,'')
FROM boundary b,actual a WHERE a.start_day=$4::date AND ($5 OR a.revision=$3)`, s.Instance, value.Payer, value.Revision, value.From, value.Deleted).Scan(&at, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return fact, missing()
	}
	if err != nil {
		return fact, err
	}
	fact.Scope, err = s.historicalGroupScopes(ctx, u, "", value.Payer, value.From, until, at)
	return fact, err
}

func (s *Store) filterPayerPredecessor(ctx context.Context, u *unit, value *p.PayerCalculationOption) error {
	if value.Predecessor == "" {
		return nil
	}
	prior, err := s.payerOptionOriginal(ctx, u, value.Payer, value.Predecessor)
	if err == nil {
		err = s.readPayerOption(ctx, u, prior)
	}
	if hidden(err) {
		value.Predecessor = ""
		return nil
	}
	return err
}

func (s *Store) readPayerOption(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	if value.Revision == "" {
		return s.readDefaultPayerOption(ctx, u, value)
	}
	fact, err := s.storedPayerScope(ctx, u, value)
	if err != nil {
		return err
	}
	return s.requireCalculationPolicy(ctx, u, "read", fact, nil, nil)
}

func (s *Store) readDefaultPayerOption(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	scopes, payers, err := s.payerOptionScopesAt(ctx, u, value.Payer, value.From)
	if err != nil {
		return err
	}
	_, err = s.visiblePayerOptionChoice(ctx, u, value, scopes[value.Payer], payers)
	return err
}

type payerOptionAttribution struct {
	scope  InputPolicyScope
	target a.PayerContext
}

func (s *Store) payerOptionScopesAt(ctx context.Context, u *unit, payer, day string) (map[string][]payerOptionAttribution, map[a.PayerContext]a.ScopeValue, error) {
	byDay := dayPeriod(day)
	rows, err := u.tx.Query(ctx, `SELECT employer_id::text,definition_id::text,group_id::text,coalesce(bu::text,''),coalesce(location,'')
FROM payroll.group_period
WHERE instance_id=$1 AND (nullif($2::text,'') IS NULL OR employer_id=nullif($2::text,'')::uuid) AND period @> $3::date
ORDER BY employer_id,group_id`, s.Instance, payer, day)
	if err != nil {
		return nil, nil, err
	}
	groups := make(map[string][]payerOptionAttribution)
	var group payerOptionAttribution
	var lookup []a.PayerContext
	scope := &group.scope.PayrollAttribution
	group.scope.Period = byDay
	_, err = pgx.ForEachRow(rows, []any{&group.target.Entity, &scope.Definition, &scope.Group, &group.target.BU, &group.target.Location}, func() error {
		scope.Payer = group.target.Entity
		groups[scope.Payer] = append(groups[scope.Payer], group)
		lookup = append(lookup, group.target)
		return nil
	})
	if err != nil || len(lookup) == 0 || s.Payers == nil {
		return groups, nil, err
	}
	resolved, err := s.Payers(ctx, lookup, day, true)
	return groups, resolved, err
}

func (s *Store) visiblePayerOptionChoice(ctx context.Context, u *unit, value p.PayerCalculationOption, groups []payerOptionAttribution, payers map[a.PayerContext]a.ScopeValue) (p.PayerCalculationChoice, error) {
	if len(groups) == 0 {
		return p.PayerCalculationChoice{}, missing()
	}
	fact := CalculationPolicyFact{PayerOption: &value}
	var choice p.PayerCalculationChoice
	for _, group := range groups {
		actual := payers[group.target]
		if actual.ID != value.Payer || !f.ValidID(actual.Revision) {
			return choice, missing()
		}
		choice = p.PayerCalculationChoice{Payer: actual.ID, Name: actual.Name}
		fact.Scope = append(fact.Scope, group.scope)
	}
	if err := s.requireCalculationPolicy(ctx, u, "read-default", fact, nil, nil); err != nil {
		if hidden(err) {
			err = missing()
		}
		return p.PayerCalculationChoice{}, err
	}
	return choice, nil
}

func (s *Store) PayerCalculationChoices(ctx context.Context, cred f.Credentials, query p.PayerCalculationChoiceQuery) (out p.PayerCalculationChoices, err error) {
	if query.BusinessAt != "" && !f.ValidDate(query.BusinessAt) || query.Payer != "" && !f.ValidID(query.Payer) {
		return out, invalid("请选择实际薪资责任主体和有效日期")
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		day := query.BusinessAt
		if day == "" {
			day = u.today
		}
		scopes, payers, err := s.payerOptionScopesAt(ctx, u, query.Payer, day)
		if err != nil {
			return err
		}
		search := strings.ToLower(strings.TrimSpace(query.Search))
		items := make([]p.PayerCalculationChoice, 0, len(scopes))
		for _, payer := range slices.Sorted(maps.Keys(scopes)) {
			value := p.PayerCalculationOption{Payer: payer, From: day}
			choice, err := s.visiblePayerOptionChoice(ctx, u, value, scopes[payer], payers)
			if hidden(err) {
				continue
			}
			if err != nil {
				return err
			}
			if search == "" || strings.Contains(strings.ToLower(choice.Name), search) {
				items = append(items, choice)
			}
		}
		slices.SortStableFunc(items, func(a, b p.PayerCalculationChoice) int { return strings.Compare(a.Name, b.Name) })
		out.Total = len(items)
		out.Items, out.Page = inputPage(items, query.Page, query.Size)
		return nil
	})
	return
}

func (s *Store) checkCalculationPayer(ctx context.Context, u *unit, value p.PayerCalculationOption) error {
	checkDay := value.From
	if checkDay == f.DefaultEffectiveDate {
		checkDay = u.today
	}
	day, _ := time.Parse(time.DateOnly, checkDay)
	_, err := s.Purposes.CheckPurpose(ctx, u.cred, value.Payer, org.PurposeCheck{
		Role: "payroll", Period: f.Period{From: checkDay, Until: day.AddDate(0, 0, 1).Format(time.DateOnly)},
	})
	return err
}

func (s *Store) PayerCalculationOption(ctx context.Context, cred f.Credentials, payer, day string) (out p.PayerCalculationOption, err error) {
	if !f.ValidID(payer) || day != "" && !f.ValidDate(day) {
		return out, invalid("请选择实际薪资责任主体和有效日期")
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		if day == "" {
			day = u.today
		}
		value, err := s.payerOptionAt(ctx, u, payer, day)
		if err != nil {
			return err
		}
		out = value
		err = s.readPayerOption(ctx, u, value)
		if hidden(err) {
			return missing()
		}
		if err != nil {
			return err
		}
		return s.filterPayerPredecessor(ctx, u, &out)
	})
	return
}

func (s *Store) PayerCalculationRevision(ctx context.Context, cred f.Credentials, payer, revision string) (out p.PayerCalculationOption, err error) {
	if !f.ValidID(payer) || !f.ValidID(revision) {
		return out, missing()
	}
	err = s.within(ctx, cred, "calculation-rules", func(ctx context.Context, u *unit) error {
		value, err := s.payerOptionOriginal(ctx, u, payer, revision)
		if err != nil {
			return err
		}
		out = value
		err = s.readPayerOption(ctx, u, out)
		if hidden(err) {
			return missing()
		}
		if err != nil {
			return err
		}
		return s.filterPayerPredecessor(ctx, u, &out)
	})
	return
}

func (s *Store) SavePayerCalculationOption(ctx context.Context, cred f.Credentials, payer, key string, in p.PayerCalculationCommand) (out p.PayerCalculationOption, err error) {
	if in.From == "" && in.Expected == "" && !in.Delete {
		in.From = f.DefaultEffectiveDate
	}
	if !f.ValidID(payer) || !f.ValidID(key) || !f.ValidDate(in.From) || in.Expected != "" && !f.ValidID(in.Expected) || in.Delete == (in.EligibilityOverride != nil) {
		return out, invalid("请选择责任主体、日期及本次资格覆盖设置")
	}
	body, err := json.Marshal(in)
	if err != nil {
		return out, err
	}
	digest := sha256.Sum256(body)
	err = s.within(ctx, cred, "calculation-rules-write", func(ctx context.Context, u *unit) error {
		var savedPayer, revision string
		var savedDigest []byte
		err := u.tx.QueryRow(ctx, `SELECT payer_id::text,revision::text,digest FROM payroll.calculation_payer_receipt
WHERE instance_id=$1 AND subject_id=$2 AND request_id=$3`, s.Instance, u.subject, key).Scan(&savedPayer, &revision, &savedDigest)
		if err == nil {
			if payer != savedPayer || !bytes.Equal(savedDigest, digest[:]) {
				return conflict("该主体规则申请号已用于其他办理")
			}
			out, err = s.payerOptionOriginal(ctx, u, payer, revision)
			if err != nil {
				return err
			}
			if err = s.readPayerOption(ctx, u, out); err != nil {
				return err
			}
			return s.filterPayerPredecessor(ctx, u, &out)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out, err = s.preparePayerOption(ctx, u, payer, in)
		if err != nil {
			return err
		}
		var at time.Time
		err = u.tx.QueryRow(ctx, `INSERT INTO payroll.calculation_payer_option
(instance_id,payer_id,revision,predecessor,effective,eligibility_override,deleted,operator_id)
VALUES ($1,$2,$3,nullif($4,'')::uuid,daterange($5::date,NULL,'[)'),$6,$7,$8) RETURNING recorded_at`,
			s.Instance, payer, out.Revision, out.Predecessor, out.From, out.EligibilityOverride, out.Deleted, u.subject).Scan(&at)
		if err != nil {
			return err
		}
		out.RecordedAt = at.UTC().Format(time.RFC3339Nano)
		_, err = u.tx.Exec(ctx, `INSERT INTO payroll.calculation_payer_receipt
(instance_id,subject_id,request_id,digest,payer_id,revision) VALUES ($1,$2,$3,$4,$5,$6)`, s.Instance, u.subject, key, digest[:], payer, out.Revision)
		if err != nil {
			return err
		}
		return s.filterPayerPredecessor(ctx, u, &out)
	})
	return
}

func (s *Store) preparePayerOption(ctx context.Context, u *unit, payer string, in p.PayerCalculationCommand) (out p.PayerCalculationOption, err error) {
	out = p.PayerCalculationOption{Payer: payer, From: in.From, Revision: f.NewID(), Deleted: in.Delete}
	if in.EligibilityOverride != nil {
		out.EligibilityOverride = *in.EligibilityOverride
	}
	prior, err := s.payerOptionAt(ctx, u, payer, in.From)
	if err != nil {
		return out, err
	}
	var original *CalculationPolicyFact
	if prior.Revision != "" {
		fact, err := s.payerOptionScope(ctx, u, prior)
		if err != nil {
			return out, err
		}
		original = &fact
	}
	fact, err := s.payerOptionScope(ctx, u, out)
	if err != nil {
		return out, err
	}
	var fields []string
	if prior.Revision == "" || prior.From != out.From || out.Deleted {
		fields = append(fields, "ruleEffectiveDate")
	}
	if !out.Deleted && (prior.Revision == "" || prior.EligibilityOverride != out.EligibilityOverride) {
		fields = append(fields, "ruleEligibilityOverride")
	}
	if err = s.requireCalculationPolicy(ctx, u, "maintain", fact, original, fields); err != nil {
		return out, err
	}
	if err = u.tx.QueryRow(ctx, `SELECT coalesce((SELECT revision::text FROM payroll.calculation_payer_option
WHERE instance_id=$1 AND payer_id=$2 ORDER BY ordinal DESC LIMIT 1),'')`, s.Instance, payer).Scan(&out.Predecessor); err != nil {
		return out, err
	}
	if out.Predecessor != in.Expected {
		return out, conflict("主体资格覆盖已变化，请重新读取")
	}
	if in.Delete && (prior.Revision == "" || prior.From != in.From) {
		return out, field("from", "请选择要删除的确切生效记录")
	}
	if len(fields) == 0 {
		return out, conflict("主体资格覆盖没有可更正的变化")
	}
	if !in.Delete && fact.Scope[0].Group == "" {
		err = s.checkCalculationPayer(ctx, u, out)
	}
	return out, err
}
