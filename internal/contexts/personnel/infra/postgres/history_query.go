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
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO personnel.history_query(instance_id,subject_id,session_id,person_id,assignment_id,ref,through_version)
		VALUES($1,$2,$3,$4,nullif($5,'')::uuid,$6,nullif($7,'')::uuid)`,
		owner.Instance, owner.Subject, owner.Session, owner.Person, owner.Assignment, ref, scope.Through)
	batch.Queue(`INSERT INTO personnel.history_query_source(ref,ordinal,source_name)
		SELECT $1,ordinal,name FROM unnest($2::text[]) WITH ORDINALITY s(name,ordinal)`, ref, scope.Sources)
	for name, versions := range scope.Versions {
		batch.Queue("INSERT INTO personnel.history_query_version_set(ref,source_name) VALUES($1,$2)", ref, name)
		batch.Queue(`INSERT INTO personnel.history_query_version(ref,source_name,version_ref,included)
			SELECT $1,$2,key,value::boolean FROM jsonb_each_text($3::jsonb)`, ref, name, versions)
	}
	if err = tx.SendBatch(ctx, batch).Close(); err != nil {
		return "", err
	}
	return ref, tx.Commit(ctx)
}

func (s *Store) LoadHistoryScope(ctx context.Context, owner p.HistoryOwner, ref string) (scope p.HistoryScope, err error) {
	if !f.ValidID(ref) {
		return scope, f.Fail(404, "PERSON_UNAVAILABLE", "所选资料不可用")
	}
	var live bool
	err = s.Pool.QueryRow(ctx, `SELECT expires_at>clock_timestamp(),personnel.history_selection(q) FROM personnel.history_query q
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
