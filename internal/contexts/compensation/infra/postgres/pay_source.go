package postgres

import (
	"context"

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
	query := "SELECT id::text FROM compensation.plan_version WHERE instance_id=$1 AND plan_id=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'"
	if kind == "graderate" {
		query = "SELECT id::text FROM compensation.grade_rate_version WHERE instance_id=$1 AND rate_id=$2 AND record_id=$3 AND revision=$4 AND action<>'DELETE'"
	}
	var source string
	err := u.tx.QueryRow(ctx, query, u.guard.Principal().InstanceID, id, record, revision).Scan(&source)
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
