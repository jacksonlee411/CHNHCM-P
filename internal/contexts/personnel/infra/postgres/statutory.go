package postgres

import (
	"context"
	"errors"

	p "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// StatutoryIdentities takes the configured instance from the composition root.
type StatutoryIdentities struct{ Instance string }

var _ p.StatutoryIdentities = StatutoryIdentities{}

func (s StatutoryIdentities) StatutoryPerson(ctx context.Context, person string) (p.Summary, error) {
	var out p.Summary
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return out, err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) {
		return out, f.Fail(400, "STATUTORY_PERSON", "人员标识无效")
	}
	// Recheck the retention boundary after acquiring the same identity lock as
	// maintenance. Waiting for a concurrent renumbering can cross that boundary.
	var head string
	err = tx.QueryRow(ctx, "SELECT head::text FROM personnel.person WHERE instance_id=$1 AND person_id=$2 FOR SHARE", s.Instance, person).Scan(&head)
	if err == nil {
		err = tx.QueryRow(ctx, `SELECT p.person_id::text,p.head::text,n.name,p.number
 FROM personnel.person p JOIN personnel.identity_payload n ON (p.instance_id,p.person_id,p.head)=(n.instance_id,n.person_id,n.version)
 WHERE p.instance_id=$1 AND p.person_id=$2 AND p.head=$3 AND p.ordinary_until>clock_timestamp()`, s.Instance, person, head).Scan(&out.ID, &out.SourceVersion, &out.Name, &out.Number)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return p.Summary{}, f.Fail(404, "STATUTORY_PERSON", "人员不可用")
	}
	if err != nil {
		return p.Summary{}, err
	}
	return out, nil
}
