package postgres

import (
	"chnhcm.local/chnhcm/internal/contexts/access/domain"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Store) Personnel(ctx context.Context, tx pgx.Tx, c foundation.Credentials) (access.PersonAccess, access.PersonnelGuard, error) {
	return s.personnel(ctx, tx, c, false)
}

// PersonnelDirectory restricts the grant projection to ordinary identity reads.
// A large per-person scope on unrelated profile or history rights is not needed
// to authorize a directory search or its session-owned reference.
func (s *Store) PersonnelDirectory(ctx context.Context, tx pgx.Tx, c foundation.Credentials) (access.PersonAccess, access.PersonnelGuard, error) {
	return s.personnel(ctx, tx, c, true)
}
func (s *Store) personnel(ctx context.Context, tx pgx.Tx, c foundation.Credentials, directoryOnly bool) (access.PersonAccess, access.PersonnelGuard, error) {
	var a access.PersonAccess
	projection := personnelObjectGrants
	if directoryOnly {
		projection = noObjectGrants
	}
	g, e := s.authenticatedGuard(ctx, tx, c, projection)
	if e != nil {
		return a, nil, e
	}
	a.Principal = g.Principal()
	// PostgreSQL takes the two policy locks in order. Sample the decision time
	// after both reads, including any wait for a policy writer.
	terms := &pgx.Batch{}
	terms.Queue(`select version,ordinary_days,evidence_days,allow_permanent_decision,case when isfinite(valid_until) then valid_until else null end,material_days,material_evidence_days,contact_days,contact_evidence_days from access.person_policy_for_use($1)`, s.Instance).QueryRow(func(row pgx.Row) error {
		var until *time.Time
		err := row.Scan(&a.Policy.Version, &a.Policy.OrdinaryDays, &a.Policy.EvidenceDays, &a.Policy.AllowPermanentDecision, &until, &a.Policy.MaterialDays, &a.Policy.MaterialEvidenceDays, &a.Policy.ContactDays, &a.Policy.ContactEvidenceDays)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if until != nil {
			a.Policy.ValidUntil = *until
		}
		return err
	})
	terms.Queue(`select purpose,version,case when isfinite(valid_until) then valid_until end,ordinary_days,evidence_days from access.person_data_purposes_for_use($1)`, s.Instance).Query(func(rows pgx.Rows) error {
		a.Purposes = map[string]access.PersonDataPurpose{}
		for rows.Next() {
			var key string
			var p access.PersonDataPurpose
			var until *time.Time
			if err := rows.Scan(&key, &p.Version, &until, &p.OrdinaryDays, &p.EvidenceDays); err != nil {
				return err
			}
			if until != nil {
				p.ValidUntil = *until
			}
			a.Purposes[key] = p
		}
		return rows.Err()
	})
	terms.Queue("select clock_timestamp()").QueryRow(func(row pgx.Row) error { return row.Scan(&a.At) })
	if e = tx.SendBatch(ctx, terms).Close(); e != nil {
		return a, nil, e
	}
	guard := g.(*guard)
	rules, e := guard.queryRules(ctx)
	if e != nil {
		return a, nil, e
	}
	var identity []queryRule
	for _, r := range rules {
		if r.action == "directory.read" && (!directoryOnly || r.source == "" && r.item == "") {
			identity = append(identity, r)
		}
	}
	a.At, e = guard.observe()
	if e != nil {
		return a, nil, e
	}
	project := func(at time.Time) access.PersonAccess {
		v := access.PersonAccess{Principal: a.Principal, At: at, Policy: a.Policy, Purposes: a.Purposes, Grants: directoryGrants(identity, at)}
		if hasQueryWindow(identity) || !v.Policy.ValidUntil.IsZero() {
			v.RetainRead = func(check func(access.PersonAccess) bool) {
				guard.queryChecks = append(guard.queryChecks, domain.RetainUse(at, ruleChanges(identity, at), func(now time.Time) bool {
					return (v.Policy.ValidUntil.IsZero() || now.Before(v.Policy.ValidUntil)) && check(access.PersonAccess{At: now, Grants: directoryGrants(identity, now)})
				}))
			}
		}
		v.RetainUntil = func(until time.Time) {
			guard.queryChecks = append(guard.queryChecks, func(now time.Time) bool { return now.Before(until) })
		}
		return v
	}
	a = project(a.At)
	if directoryOnly {
		if fixedDirectory(a, identity) {
			a.ObserveDirectory = guard.observeTime
		}
		a.CurrentDirectory = func() (access.PersonAccess, error) {
			at, e := guard.observe()
			if e != nil {
				return access.PersonAccess{}, e
			}
			return project(at), nil
		}
		return a, g, nil
	}
	rows, e := tx.Query(ctx, `select action,purpose,fields,person_ids::text[],denied,expires_at,coalesce(source_version::text,''),coalesce(item_id::text,'') from access.person_grant where instance_id=$1 and principal_id=$2 and (expires_at is null or expires_at>$3) and (not $4 or (action='read' and purpose='directory' and source_version is null and item_id is null))`, s.Instance, a.Principal.ID, a.At, directoryOnly)
	if e != nil {
		return a, nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var v access.PersonGrant
		var expiry *time.Time
		if e = rows.Scan(&v.Action, &v.Purpose, &v.Fields, &v.IDs, &v.Denied, &expiry, &v.Source, &v.ItemID); e != nil {
			return a, nil, e
		}
		if expiry != nil {
			v.Expires = *expiry
		}
		a.Grants = append(a.Grants, v)
	}
	if e = rows.Err(); e != nil {
		return a, nil, e
	}
	e = guard.personnelTerms(ctx, &a)
	return a, g, e
}

// For a static projection the caller can authorize both fields before
// sending the clock read and the single-person query on one connection.
// Even a future permit that has not started yet needs a fresh projection.
func fixedDirectory(a access.PersonAccess, rules []queryRule) bool {
	if a.Policy.Version == "" || !a.Policy.ValidUntil.IsZero() || a.RetainRead != nil {
		return false
	}
	for _, r := range rules {
		if r.until != nil || r.from != nil && r.from.After(a.At) {
			return false
		}
	}
	return true
}

// Only an explicit local fixture declaration provisions the synthetic purpose
// policy and grants. A repeated initializer must not reinstate revoked rights.
func InitializePersonnel(ctx context.Context, tx pgx.Tx, instance, subject, profile string) error {
	if profile == "" {
		return nil
	}
	if profile != "registrar" && profile != "reader" {
		return errors.New("unknown personnel fixture")
	}
	tag, e := tx.Exec(ctx, `insert into access.person_fixture(instance_id,principal_id,profile) values($1,$2,$3) on conflict do nothing`, instance, subject, profile)
	if e != nil {
		return e
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, e = tx.Exec(ctx, `insert into access.person_policy values($1,'local-retention-1','infinity',365,730,true,365,730,365,730) on conflict do nothing`, instance)
	if e != nil {
		return e
	}
	actions := []string{"read", "history.read"}
	if profile == "registrar" {
		actions = append(actions, "verify", "register", "correct", "renumber", "renumber.decide")
	}
	fields := []string{"name", "number", "evidence", "phone", "email", "document.masked"}
	if profile == "registrar" {
		fields = append(fields, "document")
	}
	for _, a := range actions {
		if a == "read" {
			_, e = tx.Exec(ctx, `SELECT access.import_query_grant($1,$2,gen_random_uuid(),'development','directory.read',$3,NULL,NULL,NULL,NULL,NULL,false,NULL,NULL,NULL)`, instance, subject, fields)
			if e != nil {
				return e
			}
			continue
		}
		_, e = tx.Exec(ctx, `insert into access.person_grant(instance_id,principal_id,action,purpose,fields) values($1,$2,$3,$4,$5)`, instance, subject, a, access.PersonPurpose(a), fields)
		if e != nil {
			return e
		}
	}
	return nil
}

// InitializePersonalProfileFixture is an explicit opt-in, separate from a T01 login.
func InitializePersonalProfileFixture(ctx context.Context, tx pgx.Tx, instance, subject string) error {
	var profile string
	if err := tx.QueryRow(ctx, "select profile from access.person_fixture where instance_id=$1 and principal_id=$2", instance, subject).Scan(&profile); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, "insert into access.person_profile_fixture values($1,$2) on conflict do nothing", instance, subject)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		fields := append([]string{}, access.PersonalProfileFields...)
		actions := []string{"profile.read"}
		if profile == "registrar" {
			if _, err = tx.Exec(ctx, `insert into access.person_grant(instance_id,principal_id,action,purpose,fields)
                select $1,$2,a,'address-types','{}' from unnest(array['address-type.read','address-type.maintain']) a
                where exists (select from pg_constraint where conrelid='access.person_grant'::regclass and conname='person_address_type_grant_scope')`, instance, subject); err != nil {
				return err
			}
			fields = append(fields, "documentNumber")
			actions = append(actions, "profile.correct")
		} else {
			fields = append(fields, "documentNumber.masked")
		}
		for _, action := range actions {
			if _, err = tx.Exec(ctx, "insert into access.person_grant(instance_id,principal_id,action,purpose,fields) values($1,$2,$3,$4,$5)", instance, subject, action, access.PersonPurpose(action), fields); err != nil {
				return err
			}
		}
	}
	if err := initializeQualifications(ctx, tx, instance, subject, profile); err != nil {
		return err
	}
	tag, err = tx.Exec(ctx, "insert into access.person_address_family_fixture values($1,$2) on conflict do nothing", instance, subject)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	for _, group := range []struct {
		action string
		fields []string
	}{
		{"profile", []string{"addressType", "addressCountry", "province", "area", "street", "postalCode", "addressPrimary"}},
		{"family", []string{"familyName", "relationship", "familyBirthDate", "employer", "familyJob", "familyPhone", "familyEmail", "emergency"}},
	} {
		fields := group.fields
		if group.action == "family" && profile == "reader" {
			fields = append([]string{}, group.fields[:5]...)
			fields = append(fields, "familyPhone.masked", "familyEmail.masked", "emergency")
		}
		for _, verb := range []string{"read", "correct"} {
			if verb == "correct" && profile != "registrar" {
				continue
			}
			action := group.action + "." + verb
			if _, err = tx.Exec(ctx, "insert into access.person_grant(instance_id,principal_id,action,purpose,fields) values($1,$2,$3,$4,$5)", instance, subject, action, access.PersonPurpose(action), fields); err != nil {
				return err
			}
		}
	}
	return nil
}

func initializeQualifications(ctx context.Context, tx pgx.Tx, instance, subject, profile string) error {
	fields := []string{"educationType", "school", "major", "educationLevel", "degree", "studyMode", "educationPath", "startMonth", "endMonth", "completion", "awardDate", "highestEducation", "highestDegree", "credentialKind", "credentialName", "credentialLevel", "specialty", "awardingBody", "issuedOn", "validFrom", "validUntil", "indefinite"}
	actions := []string{"qualification.read"}
	if profile == "registrar" {
		fields = append(fields, "certificateNumber")
		actions = append(actions, "qualification.correct")
	} else {
		fields = append(fields, "certificateNumber.masked")
	}
	_, err := tx.Exec(ctx, `WITH enabled AS (
 INSERT INTO access.person_qualification_fixture VALUES ($1,$2) ON CONFLICT DO NOTHING RETURNING instance_id,principal_id
 ) INSERT INTO access.person_grant(instance_id,principal_id,action,purpose,fields)
 SELECT instance_id,principal_id,action,$3,$4 FROM enabled CROSS JOIN unnest($5::text[]) AS action`, instance, subject, access.PersonPurpose("qualification.read"), fields, actions)
	return err
}

// InitializeHireIdentity explicitly enables purpose-bound identity use for the local actor.
func InitializeHireIdentity(ctx context.Context, tx pgx.Tx, instance, subject string) error {
	_, err := tx.Exec(ctx, `WITH first AS (
	 INSERT INTO access.hire_identity_fixture VALUES ($1,$2) ON CONFLICT DO NOTHING RETURNING *
	) INSERT INTO access.person_grant(instance_id,principal_id,action,purpose,fields)
	SELECT instance_id,principal_id,'hire.check','hire',ARRAY['name','document','missing.document','missing.expiryDate','missing.inspection'] FROM first`, instance, subject)
	return err
}

// Only an explicitly provisioned synthetic maintainer receives these purposes.
func InitializeSensitiveProfileFixture(ctx context.Context, tx pgx.Tx, instance, subject string) error {
	tag, err := tx.Exec(ctx, `insert into access.person_sensitive_fixture select instance_id,principal_id from access.person_fixture
 where instance_id=$1 and principal_id=$2 and profile='registrar' on conflict do nothing`, instance, subject)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	for _, group := range []struct {
		action string
		fields []string
	}{
		{"bank", []string{"bankName", "branchName", "accountHolder", "accountNumber", "currency", "bankPrimary"}},
		{"health", []string{"healthSummary"}},
	} {
		purpose := access.PersonPurpose(group.action + ".read")
		if _, err = tx.Exec(ctx, `insert into access.person_data_purpose values($1,$2,'local-sensitive-1','infinity',365,730) on conflict do nothing`, instance, purpose); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `insert into access.person_grant(instance_id,principal_id,action,purpose,fields) select $1,$2,action,$3,$4 from unnest($5::text[]) action`, instance, subject, purpose, group.fields, []string{group.action + ".read", group.action + ".correct"}); err != nil {
			return err
		}
	}
	return nil
}
