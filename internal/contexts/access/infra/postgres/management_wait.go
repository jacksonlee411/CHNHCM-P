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

type managementWait struct{ subject string }

// A payroll seal can hold the subject row much longer than a management
// request. Queue for that row alone, without blocking other administrators.
// No command, receipt, guard or business mutation has run at this point.
func (m *manager) lockCommand(cmd access.ManagementCommand, rootIssue bool) error {
	ctx, tx := m.ctx, m.tx
	if _, err := tx.Exec(ctx, "SAVEPOINT x03_management"); err != nil {
		return err
	}
	var waiting managementWait
	for {
		// Even the administrator's appointment can change while the
		// instance lock is released. Only keep a successful attempt.
		attempt := manager{store: m.store, ctx: ctx, tx: tx, instance: m.instance, actor: m.actor}
		err := attempt.enterManagement(ctx, waiting.subject, strings.HasPrefix(cmd.Operation, "role."))
		waiting = managementWait{}
		if err == nil {
			err = attempt.lockCommandInputs(cmd, rootIssue, &waiting)
		}
		if err == nil {
			if _, err = tx.Exec(ctx, "RELEASE SAVEPOINT x03_management"); err != nil {
				return err
			}
			*m = attempt
			return nil
		}
		if !errors.Is(err, errManagementBusy) {
			return err
		}
		if _, err = tx.Exec(ctx, "ROLLBACK TO SAVEPOINT x03_management"); err != nil {
			return err
		}
		if waiting.subject == "" {
			// Do not queue a role writer in front of other business readers.
			// Retrying a retired version also starts from the original order.
			select {
			case <-ctx.Done():
				return ctx.Err()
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
