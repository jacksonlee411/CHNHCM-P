//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	staffdb "chnhcm.local/chnhcm/internal/contexts/staffing/infra/postgres"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
)

func TestHRServiceUpgradeKeepsUnregisteredOriginals(t *testing.T) {
	ctx := t.Context()
	db := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, db, hireMigrationSet(t, func(v string) bool { return v <= "00040" })))
	instance, person, employer := f.NewID(), f.NewID(), f.NewID()
	relation, term, bu, department, job := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	hire, revision, actor := f.NewID(), f.NewID(), f.NewID()
	tx, err := db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	exec := func(sql string, args ...any) { t.Helper(); _, e := tx.Exec(ctx, sql, args...); must(t, e) }
	exec(`INSERT INTO staffing.employment VALUES($1,$2,$3,$4,'Employee',daterange('2026-01-01',NULL,'[)'))`, instance, relation, person, employer)
	exec(`INSERT INTO staffing.assignment VALUES($1,$2,$3,$4,$5,$6,NULL)`, instance, term, relation, department, job, bu)
	exec(`INSERT INTO staffing.assignment_segment VALUES($1,$2,daterange('2026-01-01',NULL,'[)'),jsonb_build_object('jobRevision',$3::uuid,'seats',0))`, instance, term, revision)
	exec(`INSERT INTO staffing.employment_action(instance_id,id,revision,kind,employment_id,assignment_id,business_date,actor,notice,adoption)
		VALUES($1,$2,$3,'Hire',$4,$5,'2026-01-01',$6,'迁移前合成入职通知',jsonb_build_object('primaryAssignment',$5::uuid))`, instance, hire, revision, relation, term, actor)
	exec(`INSERT INTO staffing.hire_terminal VALUES($1,$2,$3,'原摘要','accepted',$4)`, instance, actor, f.NewID(), hire)
	exec(`INSERT INTO staffing.employment_outbox VALUES($1,$2,$3)`, instance, f.NewID(), hire)
	exec(`INSERT INTO staffing.employment_primary VALUES($1,$2,'employment',$3,$4,'personnel',daterange('2026-01-01',NULL,'[)')),
		($1,$2,'assignment',$4,$5,'personnel',daterange('2026-01-01',NULL,'[)'))`, instance, hire, person, relation, term)
	must(t, tx.Commit(ctx))
	must(t, bootstrap.Migrate(ctx, db, hireMigrationSet(t, func(v string) bool { return v <= "00114" })))
	contract, process, key := f.NewID(), f.NewID(), f.NewID()
	tx, err = db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	exec(`INSERT INTO staffing.employment_contract(instance_id,id,employment_id,number,signed,period) VALUES($1,$2,$3,'319-旧合同','2026-01-01',daterange('2026-01-01',NULL,'[)'))`, instance, contract, relation)
	exec(`INSERT INTO staffing.contract_process(instance_id,contract_id,version,operation,business_date,actor,operator_name,basis) VALUES($1,$2,$3,'sign','2026-01-01',$4,'原经办人','原采用')`, instance, contract, process, actor)
	exec(`INSERT INTO staffing.contract_submission VALUES($1,$2,$3,'原合同摘要',$4,$5,$6)`, instance, actor, key, term, contract, process)
	exec(`INSERT INTO staffing.contract_outbox VALUES($1,$2,$3)`, instance, contract, process)
	must(t, tx.Commit(ctx))
	originals := func() string {
		t.Helper()
		var original string
		must(t, db.QueryRow(ctx, `SELECT jsonb_build_array(to_jsonb(c),to_jsonb(p),to_jsonb(s),to_jsonb(o))::text
			FROM staffing.employment_contract c JOIN staffing.contract_process p ON (p.instance_id,p.contract_id)=(c.instance_id,c.id)
			JOIN staffing.contract_submission s ON (s.instance_id,s.contract_id,s.version)=(p.instance_id,p.contract_id,p.version)
			JOIN staffing.contract_outbox o ON (o.instance_id,o.contract_id,o.version)=(p.instance_id,p.contract_id,p.version)
			WHERE c.instance_id=$1 AND c.id=$2`, instance, contract).Scan(&original))
		return original
	}
	before := originals()
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	must(t, bootstrap.Migrate(ctx, db, migrations.Files))
	if originals() != before {
		t.Fatal("迁移或重复运行改写原合同、过程、成功回执或出站")
	}
	s := &staffdb.Store{Instance: instance}
	tx, err = db.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	bound := dbtx.With(ctx, tx)
	for _, assignment := range []string{"", term} {
		fact, err := s.HRServiceAt(bound, relation, assignment, "2026-01-01")
		must(t, err)
		if fact.SourceKind != "unregistered" || fact.Area != "" || fact.Revision != "" {
			t.Fatalf("旧任职 BU 被当作了归属：%+v", fact)
		}
	}
	terms, err := s.HRServiceReportTerms(bound, "2026-01-01", "", 1)
	must(t, err)
	if len(terms) != 1 || terms[0].Employer != employer || terms[0].Department != department || terms[0].BU != bu || terms[0].Person != person || terms[0].Employment != relation || terms[0].Assignment != term || terms[0].Action != hire || terms[0].Revision != revision || !f.ValidID(terms[0].Source) {
		t.Fatalf("旧任职采用或未登记有效任期丢失：%+v", terms)
	}
	one, active, err := s.HRServiceReportTermAt(bound, term, "2026-01-01")
	must(t, err)
	if !active || one != terms[0] {
		t.Fatalf("当日具体任期原件不符：%+v", one)
	}
	_, active, err = s.HRServiceReportTermAt(bound, term, "2025-12-31")
	must(t, err)
	if active {
		t.Fatal("入职前一天被计为在任")
	}
	for _, q := range []struct{ day, after string }{{"2025-12-31", ""}, {"2026-01-01", term}} {
		rows, e := s.HRServiceReportTerms(bound, q.day, q.after, 1)
		must(t, e)
		if len(rows) != 0 {
			t.Fatal("报告日或游标无效", rows)
		}
	}
}
