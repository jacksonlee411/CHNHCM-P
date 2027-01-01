package postgres

import (
	"context"
	"errors"
	"strings"
	"time"

	"chnhcm.local/chnhcm/internal/contexts/access/infra/postgres/generated"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"github.com/jackc/pgx/v5"
)

var errManagementBusy = errors.New("management lock unavailable")

type managementLockResult struct {
	subject     string // blocked subject, only on conflict
	actorPolicy int64  // valid only after a successful attempt
}

// A payroll seal can hold the subject row much longer than a management
// request. Queue for that row alone, without blocking other administrators.
// No command, receipt, guard or business mutation has run at this point.
func (m *manager) lockCommand(cmd access.ManagementCommand, rootIssue bool) (int64, error) {
	ctx, tx := m.ctx, m.tx
	if _, err := tx.Exec(ctx, "SAVEPOINT x03_management"); err != nil {
		return 0, err
	}
	var blocked string
	for {
		// Even the administrator's appointment can change while the
		// instance lock is released. Only keep a successful attempt.
		attempt := manager{store: m.store, ctx: ctx, tx: tx, instance: m.instance, actor: m.actor}
		err := attempt.enterManagement(ctx, blocked, strings.HasPrefix(cmd.Operation, "role."))
		var result managementLockResult
		if err == nil {
			err = attempt.lockCommandInputs(cmd, rootIssue, &result)
		}
		if err == nil {
			if _, err = tx.Exec(ctx, "RELEASE SAVEPOINT x03_management"); err != nil {
				return 0, err
			}
			*m = attempt
			return result.actorPolicy, nil
		}
		if !errors.Is(err, errManagementBusy) {
			return 0, err
		}
		if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT x03_management"); err != nil {
			return 0, err
		}
		blocked = result.subject
		if blocked == "" {
			// Do not queue a role writer in front of other business readers.
			// Retrying a retired version also starts from the original order.
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
}

func (m *manager) enterManagement(ctx context.Context, subject string, roleWrite bool) error {
	if subject == "" {
		if err := lockManager(ctx, m.tx, m.instance, true); err != nil {
			return err
		}
	} else {
		_, err := generated.New(m.tx).LockPolicyExclusive(ctx, generated.LockPolicyExclusiveParams{
			InstanceID: m.instance, PrincipalID: subject,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return managementDenied()
		}
		if err != nil {
			return err
		}
		// Never wait in reverse order. If an administrator has already
		// entered, let go of this row before joining the normal queue.
		if err := m.tryManagementLock(ctx, "SELECT pg_try_advisory_xact_lock(914027,hashtext($1))"); err != nil {
			return err
		}
	}
	if roleWrite {
		return m.tryManagementLock(ctx, "SELECT pg_try_advisory_xact_lock(914033,hashtext($1))")
	}
	return nil
}

func (m *manager) tryManagementLock(ctx context.Context, query string) error {
	var locked bool
	if err := m.tx.QueryRow(ctx, query, m.instance).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errManagementBusy
	}
	return nil
}
