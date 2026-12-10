package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

func (u *unit) sourceFact(kind, id, day, source, record, revision string) access.PaySourceFact {
	return access.PaySourceFact{InstanceID: u.guard.Principal().InstanceID, EnterpriseID: u.enterprise.ID,
		Kind: kind, ObjectID: id, BusinessAt: day, SourceVersion: source, RecordID: record, Revision: revision}
}

func (u *unit) sourceEntry(ctx context.Context, kind string) error {
	allowed, err := access.PaySourceEntry(ctx, u.guard, u.enterprise.ID, kind)
	if err == nil && !allowed {
		return unavailable()
	}
	return err
}

// A newer publication on the same object may already exist. Resolve the
// publication of the selected revision, just as the award adoption does.
func (u *unit) recordFact(ctx context.Context, kind, id, day, record, revision string) (access.PaySourceFact, error) {
	table, owner := "plan", "plan_id"
	if kind == "graderate" {
		table, owner = "grade_rate", "rate_id"
	}
	lookup := fmt.Sprintf(`SELECT id::text FROM compensation.%[1]s_version
		WHERE instance_id=$1 AND %[2]s=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'`, table, owner)
	args := []any{u.guard.Principal().InstanceID, id, record, revision}
	var source string
	err := u.tx.QueryRow(ctx, lookup, args...).Scan(&source)
	if errors.Is(err, pgx.ErrNoRows) {
		// A propagated inactive revision has no separate publication. The current
		// snapshot, or a later change recording its exact predecessor, attests it.
		witness := fmt.Sprintf(`SELECT h.head::text FROM compensation.%[1]s h
			JOIN compensation.%[1]s_period p ON (h.instance_id,h.id)=(p.instance_id,p.%[2]s)
			WHERE h.instance_id=$1 AND h.id=$2 AND p.record_id=$3 AND p.revision=$4 AND NOT p.active
			UNION ALL SELECT v.predecessor::text FROM compensation.%[1]s_version v
			JOIN compensation.%[1]s_revision r ON (v.instance_id,v.%[2]s,v.previous_record_id,v.previous_revision)=(r.instance_id,r.%[2]s,r.record_id,r.revision)
			WHERE v.instance_id=$1 AND v.%[2]s=$2 AND r.record_id=$3 AND r.revision=$4 AND NOT r.active AND v.predecessor IS NOT NULL LIMIT 1`, table, owner)
		err = u.tx.QueryRow(ctx, witness, args...).Scan(&source)
	}
	return u.sourceFact(kind, id, day, source, record, revision), err
}

func (u *unit) sourceRead(ctx context.Context, fact access.PaySourceFact, history bool) (access.Decision, error) {
	return access.PaySourceRead(ctx, u.guard, fact, history)
}

func (u *unit) recordFields(ctx context.Context, kind, id, day, record, revision string, history bool) (access.Decision, error) {
	fact, err := u.recordFact(ctx, kind, id, day, record, revision)
	if err != nil {
		return access.Decision{}, err
	}
	return u.sourceRead(ctx, fact, history)
}

func (u *unit) requireRecord(ctx context.Context, kind, id, day, record, revision string, history bool) (access.Decision, error) {
	fact, err := u.recordFact(ctx, kind, id, day, record, revision)
	if err != nil {
		return access.Decision{}, err
	}
	read, err := u.sourceRead(ctx, fact, false)
	if err != nil {
		return read, err
	}
	if !read.Allowed {
		return read, unavailable()
	}
	if history {
		read, err = u.sourceRead(ctx, fact, true)
		if err == nil && !read.Allowed {
			return read, denied()
		}
	}
	return read, err
}

func includeFields(fields, more []string) []string {
	for _, key := range more {
		if !has(fields, key) {
			fields = append(fields, key)
		}
	}
	return fields
}
