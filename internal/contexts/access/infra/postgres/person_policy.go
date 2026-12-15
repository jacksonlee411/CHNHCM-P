package postgres

import (
	"context"
	"errors"
	"time"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func validPersonnelPolicy(instance string, c access.PersonPolicyCommand) bool {
	if !foundation.ValidID(instance) || instance != c.InstanceID || !foundation.ValidID(c.RequestID) || c.Expected == c.RequestID {
		return false
	}
	if c.Operation == "stop" {
		return c.Expected != "" && c == (access.PersonPolicyCommand{InstanceID: instance, Operation: "stop", RequestID: c.RequestID, Expected: c.Expected})
	}
	// A policy can be used up to (but not including) its expiration. All
	// adopted cutoffs must survive both the DB microsecond and API date encodings.
	last := c.ValidUntil.Add(-time.Microsecond).In(foundation.Shanghai)
	pair := func(a, b int) bool {
		return a > 0 && a <= b && b <= 2147483647 && last.AddDate(0, 0, b).Year() <= 9999
	}
	return c.Operation == "set" && c.Registration && c.HireCheck && !c.ValidUntil.IsZero() && c.ValidUntil.Nanosecond()%1000 == 0 &&
		pair(c.OrdinaryDays, c.EvidenceDays) && pair(c.MaterialDays, c.MaterialEvidenceDays) && pair(c.ContactDays, c.ContactEvidenceDays)
}

// One writer per initialized instance. Check the request before comparing the
// current head so an old receipt survives subsequent replacements and stops.
func ChangePersonnelPolicy(ctx context.Context, tx pgx.Tx, instance string, c access.PersonPolicyCommand) error {
	if !validPersonnelPolicy(instance, c) {
		return errors.New("invalid personnel policy or instance")
	}
	var initialized string
	if e := tx.QueryRow(ctx, "SELECT instance_id FROM access.management_root WHERE instance_id=$1 FOR UPDATE", instance).Scan(&initialized); e != nil {
		return e
	}
	var current string
	e := tx.QueryRow(ctx, "SELECT version FROM access.person_policy WHERE instance_id=$1 FOR UPDATE", instance).Scan(&current)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	// An upgraded or explicitly provisioned customer may predate the journal.
	_, e = tx.Exec(ctx, `INSERT INTO access.person_policy_revision(instance_id,version,operation,valid_until,ordinary_days,evidence_days,
 allow_permanent_decision,material_days,material_evidence_days,contact_days,contact_evidence_days,registration,hire_check)
 SELECT instance_id,version,'legacy',valid_until,ordinary_days,evidence_days,allow_permanent_decision,
 material_days,material_evidence_days,contact_days,contact_evidence_days,true,true FROM access.person_policy WHERE instance_id=$1
 ON CONFLICT DO NOTHING`, instance)
	if e != nil {
		return e
	}
	args := []any{instance, c.RequestID, c.Expected, c.Operation, c.ValidUntil, c.OrdinaryDays, c.EvidenceDays, c.MaterialDays, c.MaterialEvidenceDays, c.ContactDays, c.ContactEvidenceDays}
	var same bool
	e = tx.QueryRow(ctx, `SELECT operation=$4 AND coalesce(previous_version,'')=$3 AND (operation='stop' OR
 (valid_until,ordinary_days,evidence_days,material_days,material_evidence_days,contact_days,contact_evidence_days)=($5,$6,$7,$8,$9,$10,$11))
 FROM access.person_policy_revision WHERE instance_id=$1 AND version=$2`, args...).Scan(&same)
	if e == nil {
		if !same {
			return errors.New("personnel policy request conflicts with an existing revision")
		}
		return nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if current != c.Expected {
		return errors.New("personnel policy predecessor has changed")
	}
	if c.Operation == "stop" {
		_, e = tx.Exec(ctx, `UPDATE access.person_policy SET version=$2,valid_until=least(clock_timestamp(),valid_until) WHERE instance_id=$1`, instance, c.RequestID)
	} else {
		var accepted bool
		e = tx.QueryRow(ctx, `INSERT INTO access.person_policy(instance_id,version,valid_until,ordinary_days,evidence_days,
 allow_permanent_decision,material_days,material_evidence_days,contact_days,contact_evidence_days)
 SELECT $1,$2,$3::timestamptz,$4,$5,false,$6,$7,$8,$9 WHERE $3>clock_timestamp()
 ON CONFLICT(instance_id) DO UPDATE SET version=excluded.version,valid_until=excluded.valid_until,
 ordinary_days=excluded.ordinary_days,evidence_days=excluded.evidence_days,material_days=excluded.material_days,
 material_evidence_days=excluded.material_evidence_days,contact_days=excluded.contact_days,contact_evidence_days=excluded.contact_evidence_days
 RETURNING valid_until>clock_timestamp()`, append(args[:2:2], args[4:]...)...).Scan(&accepted)
		if errors.Is(e, pgx.ErrNoRows) || e == nil && !accepted {
			return errors.New("personnel policy already expired")
		}
	}
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO access.person_policy_revision(instance_id,version,previous_version,operation,valid_until,ordinary_days,evidence_days,
 allow_permanent_decision,material_days,material_evidence_days,contact_days,contact_evidence_days,registration,hire_check)
 SELECT instance_id,version,nullif($2,''),$3,valid_until,ordinary_days,evidence_days,allow_permanent_decision,
 material_days,material_evidence_days,contact_days,contact_evidence_days,$3<>'stop',$3<>'stop' FROM access.person_policy WHERE instance_id=$1`, instance, c.Expected, c.Operation)
	return e
}
