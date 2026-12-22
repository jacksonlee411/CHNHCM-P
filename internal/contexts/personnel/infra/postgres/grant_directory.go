package postgres

import (
	"context"
	"errors"
	"strings"

	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	d "chnhcm.local/chnhcm/internal/contexts/personnel/domain"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

// GrantPeople is used by the authenticated delegation workflow. It projects only
// the current identity for retained people within the supplied management scope.
func (s *Store) GrantPeople(ctx context.Context, instance string, ids []string, search string, offset, limit int, protect bool) (access.QueryCandidates, error) {
	tx, ok := dbtx.From(ctx)
	if !ok {
		return access.QueryCandidates{}, errors.New("identity lookup requires management transaction")
	}
	if protect {
		// Saving locks the selected current identity, including its retention boundary.
		if len(ids) != 1 {
			return access.QueryCandidates{}, errors.New("saving a grant requires one selected person")
		}
		if _, err := tx.Exec(ctx, "SELECT person_id FROM personnel.person WHERE instance_id=$1 AND person_id=$2 FOR SHARE", instance, ids[0]); err != nil {
			return access.QueryCandidates{}, err
		}
	}
	number, _ := d.Number(search)
	// One statement fixes the visibility instant for both projections.
	// Aggregate before paging. The left join also preserves an empty page's
	// count and deadline. Only the requested identities cross the port.
	const candidates = `WITH matches AS NOT MATERIALIZED (
        SELECT p.person_id,p.head,n.name,p.number,p.ordinary_until
        FROM personnel.person p JOIN personnel.identity_payload n ON (p.instance_id,p.person_id,p.head)=(n.instance_id,n.person_id,n.version)
        WHERE p.instance_id=$1 AND p.ordinary_until>statement_timestamp()
        AND ($2::uuid[] IS NULL OR p.person_id=ANY($2))
        AND ($3='' OR strpos(n.name,$3)>0 OR strpos(p.number,$3)>0 OR p.number=$4)
    ), totals AS (
        SELECT count(*) AS n,min(ordinary_until) FILTER (WHERE isfinite(ordinary_until)) AS deadline FROM matches
    ), selected AS (
        SELECT person_id,head,name,number,ordinary_until FROM matches ORDER BY number,person_id OFFSET $5 LIMIT NULLIF($6,0)
    )
    SELECT t.n,t.deadline,coalesce(p.person_id::text,''),coalesce(p.head::text,''),coalesce(p.name,''),coalesce(p.number,''),
           CASE WHEN isfinite(p.ordinary_until) THEN p.ordinary_until END
    FROM totals t LEFT JOIN selected p ON true ORDER BY p.number,p.person_id`
	rows, err := tx.Query(ctx, candidates, instance, ids, strings.TrimSpace(search), number, offset, limit)
	if err != nil {
		return access.QueryCandidates{}, err
	}
	defer rows.Close()
	out := access.QueryCandidates{Rows: []access.QueryCandidate{}}
	for rows.Next() {
		var v access.QueryCandidate
		if err = rows.Scan(&out.Total, &out.OrdinaryUntil, &v.ID, &v.Version, &v.Name, &v.Number, &v.OrdinaryUntil); err != nil {
			return access.QueryCandidates{}, err
		}
		if v.ID != "" {
			v.Person = v.ID
			out.Rows = append(out.Rows, v)
		}
	}
	if err = rows.Err(); err != nil {
		return access.QueryCandidates{}, err
	}
	return out, nil
}
