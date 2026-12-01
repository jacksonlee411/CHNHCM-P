package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

// The composer authorizes each source independently. This cache holds only
// references and is addressed by the authenticated owner, including the session.
func (s *Store) SaveHistoryScope(ctx context.Context, owner p.HistoryOwner, scope p.HistoryScope) (string, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "DELETE FROM personnel.history_query WHERE expires_at < clock_timestamp() - interval '1 day'")
	if err != nil {
		return "", err
	}
	ref := f.NewID()
	_, err = tx.Exec(ctx, `INSERT INTO personnel.history_query(instance_id,subject_id,session_id,person_id,assignment_id,ref,scope)
	 VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,$7)`, owner.Instance, owner.Subject, owner.Session, owner.Person, owner.Assignment, ref, scope)
	if err != nil {
		return "", err
	}
	return ref, tx.Commit(ctx)
}

func (s *Store) LoadHistoryScope(ctx context.Context, owner p.HistoryOwner, ref string) (scope p.HistoryScope, err error) {
	if !f.ValidID(ref) {
		return scope, f.Fail(404, "PERSON_UNAVAILABLE", "所选资料不可用")
	}
	var live bool
	err = s.Pool.QueryRow(ctx, `SELECT expires_at>clock_timestamp(),scope FROM personnel.history_query
	 WHERE ref=$1 AND instance_id=$2 AND subject_id=$3 AND session_id=$4 AND person_id=$5 AND assignment_id IS NOT DISTINCT FROM nullif($6,'')::uuid`,
		ref, owner.Instance, owner.Subject, owner.Session, owner.Person, owner.Assignment).Scan(&live, &scope)
	if errors.Is(err, pgx.ErrNoRows) {
		return scope, f.Fail(404, "PERSON_UNAVAILABLE", "所选资料不可用")
	}
	if err == nil && !live {
		return scope, f.Fail(410, "HISTORY_EXPIRED", "日志范围已过期，请重新读取")
	}
	return scope, err
}
