package postgres

import (
	"context"
	"errors"
	"slices"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errMissingPolicyVersion = errors.New("referenced policy version missing")

// LockManagement fixes participants and definitions before a management use
// case checks delegation in this same transaction. The retired row alone
// needs an exclusive version lock. All callers order keys the same way.
func LockManagement(ctx context.Context, tx pgx.Tx, instance, actor, target string, binding access.VersionBinding, retireKind, retireID string) error {
	return lockManagement(ctx, tx, instance, actor, target, binding, retireKind, retireID, lockBusiness)
}

type managementLockMode uint8

const (
	lockBusiness managementLockMode = iota
	lockDelegation
	lockRootDuty
)

func lockManagement(ctx context.Context, tx pgx.Tx, instance, actor, target string, binding access.VersionBinding, retireKind, retireID string, mode managementLockMode) error {
	return lockManagementAttempt(ctx, tx, instance, actor, target, binding, retireKind, retireID, mode, nil)
}

func lockManagementAttempt(ctx context.Context, tx pgx.Tx, instance, actor, target string, binding access.VersionBinding, retireKind, retireID string, mode managementLockMode, waiting *managementLockResult) error {
	subjects := []string{}
	if actor != "" {
		subjects = append(subjects, actor)
	}
	if target != "" {
		subjects = append(subjects, target)
	}
	slices.Sort(subjects)
	for _, subject := range slices.Compact(subjects) {
		if waiting != nil {
			var version int64
			// Use a single extended-protocol exchange even on a new connection.
			err := tx.QueryRow(ctx, `SELECT policy_no FROM access.policy_guard WHERE instance_id=$1 AND principal_id=$2 FOR UPDATE NOWAIT`, pgx.QueryExecModeExec, instance, subject).Scan(&version)
			if rowBusy(err) {
				waiting.subject = subject
				return errManagementBusy
			}
			if err != nil {
				return err
			}
			if subject == actor {
				waiting.actorPolicy = version
			}
			continue
		}
		if _, err := generated.New(tx).LockPolicyExclusive(ctx, generated.LockPolicyExclusiveParams{InstanceID: instance, PrincipalID: subject}); err != nil {
			return err
		}
	}
	mandates := ""
	// A verified root issuing a duty relies on its appointment, not on any
	// business grants it may have held before handover. Keep both subject
	// locks above and the requested and resolved version locks below.
	if mode == lockRootDuty {
		actor = ""
	}
	if mode == lockDelegation {
		mandates = ` UNION SELECT ref.kind,ref.id FROM access.management_mandate m
  CROSS JOIN LATERAL (VALUES ('fields',m.fields_id),('role',m.role_id),('scope',m.scope_id)) ref(kind,id)
  WHERE m.instance_id=$1 AND m.principal_id=$2 AND m.revoked_at IS NULL`
	}
	rows, err := tx.Query(ctx, `WITH keys(kind,id) AS (
 SELECT ref.kind,ref.id FROM access.grant_assignment a JOIN access.grant_revision b USING(instance_id,grant_id,revision)
 CROSS JOIN LATERAL (VALUES ('fields',b.fields_id),('role',b.role_id),('scope',b.scope_id)) ref(kind,id)
 WHERE a.instance_id=$1 AND a.principal_id=$2 AND b.operation<>'revoke' `+mandates+`
 UNION SELECT * FROM (VALUES ('fields',$3::uuid),('role',$4::uuid),('scope',$5::uuid),($6::text,$7::uuid)) input
 ) SELECT kind,id::text FROM keys WHERE id IS NOT NULL ORDER BY kind COLLATE "C",id`,
		instance, nullable(actor), nullable(binding.Fields), nullable(binding.Role), nullable(binding.Scope), retireKind, nullable(retireID))
	if err != nil {
		return err
	}
	type key struct{ kind, id string }
	keys, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (key, error) { var k key; err := r.Scan(&k.kind, &k.id); return k, err })
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for _, k := range keys {
		query := `SELECT version_id FROM access.policy_version WHERE instance_id=$1 AND kind=$2 AND version_id=$3 FOR SHARE`
		if k.kind == retireKind && k.id == retireID {
			query = `SELECT version_id FROM access.policy_version WHERE instance_id=$1 AND kind=$2 AND version_id=$3 FOR UPDATE`
			if waiting != nil {
				query += " NOWAIT"
			}
		}
		batch.Queue(query, instance, k.kind, k.id)
	}
	result := tx.SendBatch(ctx, batch)
	defer result.Close()
	for _, k := range keys {
		tag, err := result.Exec()
		if waiting != nil && k.kind == retireKind && k.id == retireID && rowBusy(err) {
			return errManagementBusy
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errMissingPolicyVersion
		}
	}
	return result.Close()
}

func rowBusy(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "55P03"
}
