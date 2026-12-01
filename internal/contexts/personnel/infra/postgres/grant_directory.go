package postgres

import (
	"context"
	"errors"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/personnel/domain"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// GrantPeople is used by the authenticated delegation workflow. It projects only
// the current identity for retained people within the supplied management scope.
func (s *Store) GrantPeople(ctx context.Context, instance string, ids []string, search string, offset, limit int, protect bool) ([]access.QueryCandidate, int, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return nil, 0, errors.New("identity lookup requires management transaction")
	}
	if protect {
		// Saving locks the selected current identity, including its retention boundary.
		if len(ids) != 1 {
			return nil, 0, errors.New("saving a grant requires one selected person")
		}
		if _, err := tx.Exec(ctx, "SELECT person_id FROM personnel.person WHERE instance_id=$1 AND person_id=$2 FOR SHARE", instance, ids[0]); err != nil {
			return nil, 0, err
		}
	}
	number, _ := d.Number(search)
	const source = ` FROM personnel.person p JOIN personnel.identity_payload n ON (p.instance_id,p.person_id,p.head)=(n.instance_id,n.person_id,n.version)
 WHERE p.instance_id=$1 AND p.ordinary_until>clock_timestamp() AND ($2::uuid[] IS NULL OR p.person_id=ANY($2))
 AND ($3='' OR strpos(n.name,$3)>0 OR strpos(p.number,$3)>0 OR p.number=$4)`
	args := []any{instance, ids, strings.TrimSpace(search), number}
	var count int
	if e := tx.QueryRow(ctx, "SELECT count(*)"+source, args...).Scan(&count); e != nil {
		return nil, 0, e
	}
	rows, e := tx.Query(ctx, "SELECT p.person_id,p.head,n.name,p.number"+source+" ORDER BY p.number,p.person_id OFFSET $5 LIMIT NULLIF($6,0)", append(args, offset, limit)...)
	if e != nil {
		return nil, 0, e
	}
	data, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (access.QueryCandidate, error) {
		var v access.QueryCandidate
		e := r.Scan(&v.ID, &v.Version, &v.Name, &v.Number)
		v.Person = v.ID
		return v, e
	})
	return data, count, e
}
