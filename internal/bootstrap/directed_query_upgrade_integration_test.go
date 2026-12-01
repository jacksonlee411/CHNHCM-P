//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	accessdb "chnhcm.local/chnhcm/internal/contexts/access/infra/postgres"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	"chnhcm.local/chnhcm/internal/foundation"
	"github.com/jackc/pgx/v5"
)

func TestDirectedQueryUpgradeAndInitializerReplay(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(version string) bool { return version <= "00066" })))
	inst, grant, person, term, plan, source, item := foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID(), foundation.NewID()
	account := bootstrap.InitInput{Instance: inst, EnterpriseCode: "LOCAL", EnterpriseName: "测试企业", Login: "admin", Password: foundation.NewID()}
	must(t, bootstrap.Initialize(ctx, pool, account))
	other := account
	other.Login = "worker"
	other.Password = foundation.NewID()
	must(t, bootstrap.Initialize(ctx, pool, other))
	var actor, subject string
	must(t, pool.QueryRow(ctx, "SELECT principal_id FROM access.principal WHERE instance_id=$1 AND login='admin'", inst).Scan(&actor))
	must(t, pool.QueryRow(ctx, "SELECT principal_id FROM access.principal WHERE instance_id=$1 AND login='worker'", inst).Scan(&subject))
	exec := func(q string, args ...any) { t.Helper(); _, e := pool.Exec(ctx, q, args...); must(t, e) }
	exec(`INSERT INTO access.person_grant(instance_id,principal_id,grant_id,action,purpose,fields,person_ids,denied,expires_at) VALUES
 ($1,$2,$3,'read','directory',ARRAY['name','number'],NULL,false,'2037-01-01'),
 ($1,$2,gen_random_uuid(),'read','directory',ARRAY['name'],ARRAY[$4::uuid],true,NULL),
 ($1,$2,gen_random_uuid(),'read','directory',ARRAY['number'],'{}',false,NULL)`, inst, subject, grant, person)
	exec(`INSERT INTO access.person_grant(instance_id,principal_id,action,purpose,fields,person_ids,source_version)
 VALUES($1,$2,'read','directory',ARRAY['name','number'],ARRAY[$3::uuid],$4)`, inst, subject, person, source)
	exec(`INSERT INTO access.employment_grant(instance_id,principal_id,action,fields,person_id,employer_id,department_id,expires_at)
 SELECT $1,$2,action,ARRAY['arrangement','basis','location'],$3,$4,$5,'2035-01-01' FROM unnest(ARRAY['directory','read']) action`, inst, subject, person, source, item)
	exec(`INSERT INTO access.base_pay_grant(instance_id,principal_id,assignment_id,action,plan_id)
 SELECT $1::uuid,$2::uuid,$3::uuid,op,NULL::uuid FROM unnest(ARRAY['read','history','first','adjust','correct','withdraw','use']) op
 UNION ALL SELECT $1,$2,$3,'use',$4::uuid`, inst, subject, term, plan)
	// A duplicate original identity on a second subject cannot be silently renumbered.
	exec("INSERT INTO access.person_grant(instance_id,principal_id,grant_id,action,purpose,fields) VALUES($1,$2,$3,'read','directory',ARRAY['name'])", inst, actor, grant)
	if e := bootstrap.Migrate(ctx, pool, migrations.Files); e == nil {
		t.Fatal("colliding grant identity admitted")
	}
	var rolledBack bool
	must(t, pool.QueryRow(ctx, "SELECT to_regclass('access.query_target') IS NULL AND (SELECT count(*)=8 FROM access.base_pay_grant) AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=69)").Scan(&rolledBack))
	if !rolledBack {
		t.Fatal("failed migration retained partial rights")
	}
	exec("DELETE FROM access.person_grant WHERE principal_id=$1 AND grant_id=$2", actor, grant)
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.CheckCurrentStorage(ctx, pool))
	var intact bool
	must(t, pool.QueryRow(ctx, `SELECT (SELECT count(*)=14 FROM access.query_permission WHERE principal_id=$1)
 AND EXISTS(SELECT FROM access.query_permission WHERE grant_id=$2 AND person_ids IS NULL AND valid_until='2037-01-01')
 AND EXISTS(SELECT FROM access.query_permission WHERE principal_id=$1 AND person_ids='{}'::uuid[] AND NOT denied)
 AND EXISTS(SELECT FROM access.query_permission WHERE principal_id=$1 AND person_ids=ARRAY[$3::uuid] AND denied)
 AND EXISTS(SELECT FROM access.query_permission WHERE principal_id=$1 AND source_version=$4 AND item_id IS NULL)
 AND (SELECT count(*)=2 FROM access.query_permission WHERE principal_id=$1 AND purpose='employment' AND person_ids=ARRAY[$3::uuid] AND employer_id=$4 AND department_id=$5 AND valid_until='2035-01-01')
 AND (SELECT count(*)=8 FROM access.query_permission WHERE assignment_id=$6 AND purpose='basepay')
 AND EXISTS(SELECT FROM access.query_permission WHERE assignment_id=$6 AND action='basepay.use' AND plan_id IS NULL)
 AND EXISTS(SELECT FROM access.query_permission WHERE assignment_id=$6 AND action='basepay.use' AND plan_id=$7)
 AND NOT EXISTS(SELECT FROM access.grant_revision r JOIN access.query_target t USING(instance_id,grant_id) WHERE r.actor_id IS NOT NULL OR r.recorded_at IS NOT NULL)`, subject, grant, person, source, item, term, plan).Scan(&intact))
	if !intact {
		t.Fatal("original rights or unknown provenance changed")
	}
	// The normal initializer creates a third, synthetic ordinary account from its explicit declaration.
	newcomer := other
	newcomer.Login = "initial-reader"
	newcomer.PersonnelProfile = "reader"
	must(t, bootstrap.Initialize(ctx, pool, newcomer))
	var id, initial string
	must(t, pool.QueryRow(ctx, `SELECT q.grant_id,q.principal_id FROM access.query_permission q JOIN access.principal p USING(instance_id,principal_id) WHERE p.login=$1 AND q.action='directory.read'`, newcomer.Login).Scan(&id, &initial))
	must(t, pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, e := accessdb.ChangeAssignment(ctx, tx, inst, access.AssignmentChange{Actor: actor, Subject: initial, ID: id, ExpectedRevision: 1, RequestID: foundation.NewID(), Operation: "revoke"})
		return e
	}))
	must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
	must(t, bootstrap.Initialize(ctx, pool, newcomer))
	must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM access.query_permission WHERE principal_id=$1)
 AND (SELECT count(*)=2 FROM access.grant_revision WHERE grant_id=$2)`, initial, id).Scan(&intact))
	if !intact {
		t.Fatal("startup restored revoked directory access")
	}
}
