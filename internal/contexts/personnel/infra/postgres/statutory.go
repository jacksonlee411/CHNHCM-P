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

// SameStatutoryIdentity runs only after StatutoryPerson has locked this
// person. Keep the proof local: neither document numbers nor unrelated
// profile details are part of the answer. A document revision identifies
// the immutable row, including its effective attributes and primary flag.
func (s StatutoryIdentities) SameStatutoryIdentity(ctx context.Context, person, adopted, head string) (bool, error) {
	tx, err := dbtx.Require(ctx)
	if err != nil {
		return false, err
	}
	if !f.ValidID(s.Instance) || !f.ValidID(person) || !f.ValidID(adopted) || !f.ValidID(head) {
		return false, f.Fail(400, "STATUTORY_PERSON", "人员版本无效")
	}
	// UNION stops a malformed cycle without a depth limit. Stop at the
	// adopted revision even if the employee has a long earlier history.
	var complete, same bool
	err = tx.QueryRow(ctx, `WITH RECURSIVE retained_person AS (
 SELECT head,number,ordinary_until FROM personnel.person
 WHERE instance_id=$1 AND person_id=$2 AND head=$4 FOR SHARE
), identity_path AS (
 SELECT v.version,v.previous,v.number,v.action FROM retained_person p
 JOIN personnel.source v ON v.instance_id=$1 AND v.person_id=$2 AND v.version=$4 AND v.number=p.number
 UNION
 SELECT v.version,v.previous,v.number,v.action FROM identity_path b
 CROSS JOIN LATERAL (
  SELECT version,previous,number,action FROM personnel.source
  WHERE instance_id=$1 AND person_id=$2 AND version=b.previous LIMIT 1
 ) v WHERE b.version<>$3
), identities AS (
 SELECT b.version,b.action,b.number,i.*,
   ARRAY(SELECT ARRAY[d.item_id,d.revision] FROM personnel.document_payload d
     WHERE d.instance_id=$1 AND d.person_id=$2 AND d.version=b.version ORDER BY d.item_id) AS documents
 FROM identity_path b LEFT JOIN LATERAL (
  SELECT name,former_name,birth_date,gender,marital_status,nationality,ethnicity,native_place,
         birth_place,household_category,household_nature,political_status,nationality_id,
         nationality_source_version,nationality_record_id,nationality_revision,nationality_adoption_date
  FROM personnel.identity_payload WHERE instance_id=$1 AND person_id=$2 AND version=b.version LIMIT 1
 ) i ON true
)
SELECT EXISTS(SELECT FROM retained_person WHERE ordinary_until>clock_timestamp())
 AND EXISTS(SELECT FROM identity_path b WHERE b.version=$3 AND NOT EXISTS(SELECT FROM identity_path n WHERE n.version=b.previous))
 AND count(*)=count(name),
 count(DISTINCT (number,name,former_name,birth_date,gender,marital_status,nationality,ethnicity,
  native_place,birth_place,household_category,household_nature,political_status,nationality_id,
  nationality_source_version,nationality_record_id,nationality_revision,nationality_adoption_date,documents))=1
 AND coalesce(bool_and(version=$3 OR action='correct'),false)
FROM identities`, s.Instance, person, adopted, head).Scan(&complete, &same)
	if err != nil {
		return false, err
	}
	if !complete {
		return false, f.Fail(409, "STATUTORY_IDENTITY_PENDING", "人员身份原件待核")
	}
	return same, nil
}
