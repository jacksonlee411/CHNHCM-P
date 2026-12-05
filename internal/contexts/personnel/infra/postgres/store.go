package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	d "chnhcm.local/chnhcm/internal/contexts/personnel/domain"
	p "chnhcm.local/chnhcm/internal/contexts/personnel/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type authorizePersonnel func(context.Context, pgx.Tx, f.Credentials) (access.PersonAccess, access.PersonnelGuard, error)
type Store struct {
	ProfileCatalog     org.ProfileCatalog
	Pool               *pgxpool.Pool
	Authorize          authorizePersonnel
	AuthorizeDirectory authorizePersonnel
}
type request struct {
	profileCatalog org.ProfileCatalog
	credentials    f.Credentials
	ctx            context.Context
	tx             pgx.Tx
	a              access.PersonAccess
	instance       string
}

func run[T any](ctx context.Context, s *Store, c f.Credentials, fn func(*request) (T, error)) (T, error) {
	return runAuthorized(ctx, s, c, s.Authorize, fn)
}
func runAuthorized[T any](ctx context.Context, s *Store, c f.Credentials, authorize authorizePersonnel, fn func(*request) (T, error)) (T, error) {
	var zero T
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return zero, e
	}
	defer tx.Rollback(ctx)
	a, g, e := authorize(ctx, tx, c)
	if e != nil {
		return zero, e
	}
	r := request{ctx: dbtx.With(g.Bind(ctx), tx), tx: tx, a: a, instance: a.Principal.InstanceID, credentials: c, profileCatalog: s.ProfileCatalog}
	v, e := fn(&r)
	if e != nil {
		return zero, e
	}
	if e = g.RecordSessionActivity(ctx); e != nil {
		return zero, e
	}
	return v, tx.Commit(ctx)
}
func hash(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (r *request) lock(key string) error {
	// A grant or purpose may expire while a command or receipt waits for the lock.
	return r.tx.QueryRow(r.ctx, "select clock_timestamp() from pg_advisory_xact_lock(hashtextextended($1,0))", r.instance+":"+key).Scan(&r.a.At)
}
func (r *request) allowed(action, id string, fields ...string) bool {
	return r.a.Allows(action, id, fields...)
}
func (r *request) visible(id string) bool {
	return requiredPolicy(r) == nil && r.allowed("read", id, "name", "number")
}
func (r *request) entry() p.Entry {
	v := p.Entry{CanRead: requiredPolicy(r) == nil && r.a.CanReadDirectory(), CanRegister: requiredPolicy(r) == nil && r.allowed("register", "", "name"), ContactKinds: []string{}}
	v.CanReadAddressTypes = r.allowed("address-type.read", "")
	v.CanRegisterDocument = v.CanRegister && r.allowed("register", "", "name", "document")
	v.CanRegisterEvidence = v.CanRegister && r.allowed("register", "", "name", "evidence")
	for _, k := range []string{"phone", "email"} {
		if v.CanRegister && r.allowed("register", "", "name", k) {
			v.ContactKinds = append(v.ContactKinds, k)
		}
	}
	return v
}
func (s *Store) Entry(ctx context.Context, c f.Credentials) (p.Entry, error) {
	return run(ctx, s, c, func(r *request) (p.Entry, error) { return r.entry(), nil })
}
func (r *request) readable(id string) (bool, error) {
	if !r.visible(id) {
		return false, nil
	}
	var ok bool
	e := r.tx.QueryRow(r.ctx, "select exists(select from personnel.person where instance_id=$1 and person_id=$2 and ordinary_until>clock_timestamp())", r.instance, id).Scan(&ok)
	return ok, e
}
func requiredPolicy(r *request) error {
	if r.a.Policy.Version == "" || !r.a.Policy.ValidUntil.IsZero() && !r.a.At.Before(r.a.Policy.ValidUntil) {
		return f.Fail(409, "PERSON_POLICY", "缺少有效的人员用途政策，请联系管理员")
	}
	return nil
}
func noRows(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return d.Missing()
	}
	return e
}

type snapshot struct {
	materialUntil, materialEvidenceUntil time.Time
	profileItems                         []profileItem
	docs                                 []p.DocumentRow
	policy                               string
	p.Detail
	ordinary, evidence time.Time
	items              []item
}
type item struct {
	policy string
	p.Contact
	ordinary, evidence time.Time
}

func (r *request) load(id, version string) (snapshot, error) {
	var v snapshot
	var name, kind, ref *string
	e := r.tx.QueryRow(r.ctx, `select s.person_id,s.number,s.version,s.recorded_at,s.operator_name,s.action,personnel.renumber_decision(s),n.name,e.kind,e.reference,coalesce(personnel.basic_fields(n),'{}'),personnel.nationality_reference(n),b.ordinary_until,b.evidence_until,b.policy_version,b.material_until,b.material_evidence_until
 from personnel.person b join personnel.source s on s.instance_id=b.instance_id and s.person_id=b.person_id and s.version=coalesce(nullif($3,'')::uuid,b.head)
 left join personnel.identity_payload n on (n.instance_id,n.person_id,n.version)=(s.instance_id,s.person_id,s.version) left join personnel.evidence_payload e on (e.instance_id,e.person_id,e.version)=(s.instance_id,s.person_id,s.version)
 where b.instance_id=$1 and b.person_id=$2`, r.instance, id, version).Scan(&v.ID, &v.Number, &v.Version, &v.At, &v.Operator, &v.Action, &v.Decision, &name, &kind, &ref, &v.Basic, &v.Nationality, &v.ordinary, &v.evidence, &v.policy, &v.materialUntil, &v.materialEvidenceUntil)
	if e != nil {
		return v, noRows(e)
	}
	if name != nil {
		v.Name = *name
	}
	if kind != nil {
		v.Evidence = &p.Evidence{Kind: *kind, Reference: *ref}
	}
	// Read all payloads against the selected source version in one round trip.
	payloads := &pgx.Batch{}
	payloads.Queue(`select item_id,revision,
		jsonb_strip_nulls(jsonb_build_object('documentKind',kind,'documentNumber',number,'documentName',document_name,
			'issuingCountry',issuing_country,'issuer',issuer,'issueDate',issue_date,'expiryDate',expiry_date)),
		case when issuing_country_id is not null then jsonb_build_object('id',issuing_country_id,
			'sourceVersion',issuing_country_source_version,'recordId',issuing_country_record_id,
			'revision',issuing_country_revision,'date',issuing_country_adoption_date) end,
		long_term,is_primary from personnel.document_payload
		where instance_id=$1 and person_id=$2 and version=$3 order by ordinal`, r.instance, id, v.Version).Query(func(rows pgx.Rows) error {
		var err error
		v.docs, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (p.DocumentRow, error) {
			var x p.DocumentRow
			err := row.Scan(&x.ItemID, &x.Revision, &x.Fields, &x.IssuingCountry, &x.LongTerm, &x.Primary)
			return x, err
		})
		return err
	})
	if version == "" {
		payloads.Queue(`select section,item_id,revision,personnel.item_fields(i),personnel.item_place_references(i),
            case when address_type_id is not null then jsonb_build_object('id',address_type_id,'revision',address_type_revision,'date',address_type_day) end,ordinary_until,evidence_until,collection_policy from personnel.profile_item_payload i where instance_id=$1 and person_id=$2 and version=$3 and ordinary_until>$4 order by section,ordinal`, r.instance, id, v.Version, r.a.At).Query(func(rows pgx.Rows) error {
			var err error
			v.profileItems, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (profileItem, error) {
				var x profileItem
				err := row.Scan(&x.Section, &x.ItemID, &x.Revision, &x.Fields, &x.Adoptions, &x.AddressType, &x.ordinary, &x.evidence, &x.policy)
				return x, err
			})
			return err
		})
	}
	payloads.Queue(`select item_id,revision,kind,value,purpose,is_primary,ordinary_until,evidence_until,collection_policy from personnel.contact_payload where instance_id=$1 and person_id=$2 and version=$3 order by ordinal`, r.instance, id, v.Version).Query(func(rows pgx.Rows) error {
		for rows.Next() {
			var x item
			if err := rows.Scan(&x.ItemID, &x.Revision, &x.Kind, &x.Value.Value, &x.Purpose, &x.Primary, &x.ordinary, &x.evidence, &x.policy); err != nil {
				return err
			}
			v.items = append(v.items, x)
		}
		return rows.Err()
	})
	if e = r.tx.SendBatch(r.ctx, payloads).Close(); e != nil {
		return v, e
	}
	v.PrimaryDocument = v.primaryValue()
	return v, nil
}
