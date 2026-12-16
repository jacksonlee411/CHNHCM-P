//go:build integration

package bootstrap_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func TestEmploymentGrantDeadlineAtDelivery(t *testing.T) {
	m := managed(t)
	svc := m.runtime.Management.(*accessdb.Store)
	u, err := url.Parse(m.server.URL)
	must(t, err)
	cred := a.Credentials{Token: m.root.client.Jar.Cookies(u)[0].Value}
	actor := m.root.subject
	employer, dept := foundation.NewID(), foundation.NewID()
	for _, tc := range []struct {
		name                                                string
		parentShort, release, alternative, permanent, allow bool
	}{
		{name: "child_rollback", allow: true},
		{name: "parent_rollback", parentShort: true},
		{name: "child_release", release: true},
		{name: "parent_release", parentShort: true, release: true},
		{name: "later_complete", release: true, alternative: true, allow: true},
		{name: "permanent_complete", release: true, permanent: true, allow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			person := foundation.NewID()
			var cutoff time.Time
			// The longer grants each miss either a field or the actual target.
			must(t, m.admin.QueryRow(m.ctx, `INSERT INTO access.employment_grant
				(instance_id,principal_id,person_id,employer_id,department_id,action,fields,expires_at)
				VALUES($1,$2,$3,$4,$5,'register.read',ARRAY['arrangement','basis','operator','department'],clock_timestamp()+interval '2 seconds')
				RETURNING expires_at`, m.instance, actor, person, employer, dept).Scan(&cutoff))
			m.exec(`INSERT INTO access.employment_grant
				(instance_id,principal_id,person_id,employer_id,department_id,action,fields)
				VALUES ($1,$2,$3,$4,$5,'history',ARRAY['arrangement','basis']),
				($1,$2,$3,$4,$5,'register.read',ARRAY['arrangement','basis','department']),
				($1,$2,$3,$4,$5,'register.read',ARRAY['arrangement','basis','operator']),
				($1,$2,$3,$4,gen_random_uuid(),'register.read',ARRAY['arrangement','basis','operator','department'])`, m.instance, actor, person, employer, dept)
			if tc.alternative || tc.permanent {
				m.exec(`INSERT INTO access.employment_grant
					(instance_id,principal_id,person_id,employer_id,department_id,action,fields,expires_at)
					VALUES ($1,$2,$3,$4,$5,'register.read',ARRAY['arrangement','basis','operator','department'],
					CASE WHEN $6 THEN NULL ELSE clock_timestamp()+interval '1 hour' END)`, m.instance, actor, person, employer, dept, tc.permanent)
			}
			tx, err := svc.Pool.Begin(m.ctx)
			must(t, err)
			defer tx.Rollback(m.ctx)
			parent, err := svc.Guard(m.ctx, tx, cred)
			must(t, err)
			bound := parent.Bind(m.ctx)
			for _, candidate := range []bool{true, false} {
				ok, err := svc.EmploymentAllowed(bound, tx, actor, "history", person, employer, "", candidate)
				must(t, err)
				if ok != candidate {
					t.Fatal("candidate permission crossed into a concrete decision")
				}
			}
			sp, err := tx.Begin(m.ctx)
			must(t, err)
			child, err := svc.Guard(bound, sp, cred)
			must(t, err)
			short, long := child, parent
			if tc.parentShort {
				short, long = parent, child
			}
			ok, err := svc.EmploymentAllowed(short.Bind(m.ctx), sp, actor, "register.read", person, employer, dept, false, "operator", "department")
			must(t, err)
			if !ok {
				t.Fatal("initial complete grant missing")
			}
			ok, err = svc.EmploymentAllowed(long.Bind(m.ctx), sp, actor, "history", person, employer, dept, false)
			must(t, err)
			if !ok {
				t.Fatal("permanent grant missing")
			}
			if tc.release {
				must(t, sp.Commit(m.ctx))
			} else {
				must(t, sp.Rollback(m.ctx))
				if ok, err := svc.EmploymentAllowed(child.Bind(m.ctx), tx, actor, "history", person, employer, dept, false); ok || err == nil {
					t.Fatal("rolled back child binding survived")
				}
			}
			_, err = tx.Exec(m.ctx, "SELECT pg_sleep(greatest(0,extract(epoch from $1::timestamptz-clock_timestamp())))", cutoff)
			must(t, err)
			check := func(err error) {
				t.Helper()
				if tc.allow {
					must(t, err)
					return
				}
				var f *foundation.Fault
				if !errors.As(err, &f) || f.Status != 403 || f.Code != "ACCESS_DENIED" {
					t.Fatalf("session live, authorization expired: %v", err)
				}
			}
			check(parent.ValidateUse())
			check(parent.RecordSessionActivity(m.ctx))
			ok, err = svc.EmploymentAllowed(bound, tx, actor, "register.read", person, employer, dept, false, "operator", "department")
			must(t, err)
			if ok != (tc.alternative || tc.permanent) {
				t.Fatal("incomplete or unrelated grant affected fresh decision")
			}
		})
	}
}
