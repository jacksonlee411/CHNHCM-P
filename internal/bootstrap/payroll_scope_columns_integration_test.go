//go:build integration

package bootstrap_test

import (
	"reflect"
	"strings"
	"testing"

	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// Exercise four separate upgrade transactions on the same old DB. Each malformed
// original must survive its own rollback along with its earlier, valid sibling.
func TestPayrollScopeColumnRecovery037(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v <= "00101" })))
	migrate := originalColumnsUpgrader(t, pool)
	exec := func(query string, args ...any) { t.Helper(); _, e := pool.Exec(ctx, query, args...); must(t, e) }
	inst, assignment, person, payer := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	rev, part, other, delivery1, delivery2 := f.NewID(), f.NewID(), f.NewID(), f.NewID(), f.NewID()
	foreign := planBody{"id": f.NewID(), "revision": rev, "name": "首部门"}
	local := planBody{"id": f.NewID(), "revision": rev, "name": "次部门"}
	for i, d := range []string{delivery1, delivery2} {
		ids := []string{part, other, part}
		if i > 0 {
			ids = []string{other, part}
		}
		quote := planBody{"awardId": assignment, "revision": rev, "amount": "251.00", "planId": part, "planRevision": rev, "rateRevision": "", "componentId": part, "componentName": "固定待遇", "appliedSteps": ids}
		event := planBody{"deliveryId": d, "instanceId": inst, "personId": person, "assignmentId": assignment, "assignmentSource": rev, "employerId": payer, "version": i + 1, "from": "2027-04-01", "purpose": "BASE_PAY", "action": "FIRST", "reason": "", "decisionDate": "2027-04-01", "recordedAt": "2027-04-01T00:00:00.123456789+08:00", "original": quote}
		if i > 0 {
			event["predecessor"] = delivery1
		}
		exec("INSERT INTO payroll.inbox(instance_id,source_id,version,delivery_id,envelope) VALUES($1,$2,$3,$4,$5)", inst, assignment, i+1, d, event)
	}
	exec("INSERT INTO payroll.basic_scheme VALUES($1,$2,'月薪日历','BASIC','CNY','v1',2)", inst, f.NewID())
	exec("INSERT INTO payroll.mapping(instance_id,component_id,purpose,effective_date,revision,frequency,factor,item) VALUES($1,$2,'BASE_PAY','1900-01-01',$3,'MONTH',1,'BASIC')", inst, part, rev)
	key := f.NewID()
	mapping := planBody{"revision": rev, "from": "1900-01-01", "frequency": "MONTH", "factor": 1, "item": "BASIC"}
	for i := 1; i <= 2; i++ {
		samples := []planBody{mapping}
		if i == 2 {
			samples = append(samples, mapping)
		}
		exec("INSERT INTO payroll.adoption(instance_id,source_id,version,id,mappings) VALUES($1,$2,$3,$4,$5)", inst, assignment, i, f.NewID(), samples)
	}
	exec("INSERT INTO payroll.setup_receipt(instance_id,subject_id,request_id,operation,target,revision,digest,result,operator_name) VALUES($1,$2,$3,'mapping',$4,$5,'old',$6,'原经办')", inst, person, key, part, rev, mapping)
	period, trial := f.NewID(), f.NewID()
	exec("INSERT INTO payroll.pay_period(instance_id,id,month) VALUES($1,$2,'2027-04-01')", inst, period)
	wage := planBody{"id": trial, "month": "2027-04", "status": "READY", "periodId": period, "calendarId": period, "item": "BASIC", "submissionId": key, "watermark": 2, "assignmentId": assignment, "personId": person, "allocationId": assignment, "assignmentSource": rev, "employerId": payer, "calendar": planBody{"id": period, "month": "2027-04", "basis": "CALENDAR", "denominator": 30}, "calendarName": "原工资期", "rule": "原规则", "gross": "251.00", "lines": []planBody{{"from": "2027-04-01", "until": "2027-05-01", "awardId": assignment, "revision": rev, "deliveryId": delivery1, "adoptionId": part, "version": 1, "componentId": part, "currency": "CNY", "unit": "PER_MONTH", "frequency": "MONTH", "amount": "251.00", "appliedSteps": []string{"月薪", "原核定"}, "mapping": mapping, "covered": 30, "exact": "251"}}}
	exec("INSERT INTO payroll.trial(instance_id,id,subject_id,request_id,assignment_id,period_id,result,status) VALUES($1,$2,$3,$4,$5,$6,$7,'READY')", inst, trial, person, key, assignment, period, wage)
	exec("INSERT INTO access.principal(instance_id,principal_id,initialization_digest,login,normalized_login,state) VALUES($1,$2,sha256('合成授权'::bytea),'columns037','columns037','active')", inst, person)
	role, scope, fields := f.NewID(), f.NewID(), f.NewID()
	exec("INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,actions) VALUES($1,'role',$2,$2,1,ARRAY['basepay.first'])", inst, role)
	exec("INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,scope_kind,scope_id) VALUES($1,'scope',$2,$2,1,'enterprise',$3)", inst, scope, payer)
	exec("INSERT INTO access.policy_version(instance_id,kind,version_id,definition_id,version_no,read_fields,write_fields) VALUES($1,'fields',$2,$2,1,ARRAY['amount'],ARRAY['amount'])", inst, fields)
	request1, request2 := f.NewID(), f.NewID()
	var grants []string
	for i := range 2 {
		grant := f.NewID()
		grants = append(grants, grant)
		deps := []planBody{foreign, local}
		if i == 1 {
			deps = []planBody{local, foreign}
		}
		tx, e := pool.Begin(ctx)
		must(t, e)
		_, e = tx.Exec(ctx, "INSERT INTO access.grant_assignment(instance_id,grant_id,principal_id,source,purpose,revision) VALUES($1,$2,$3,'duty','basepay',1)", inst, grant, person)
		must(t, e)
		_, e = tx.Exec(ctx, "INSERT INTO access.query_target(instance_id,grant_id,purpose,pay_scope) VALUES($1,$2,'basepay',$3)", inst, grant, planBody{"planMode": "all", "departments": deps, "grades": []string{}, "plans": []string{}})
		must(t, e)
		request := []string{request1, request2}[i]
		command := planBody{"Operation": "issue", "ID": grant, "Subject": person, "Actor": "", "RequestID": request, "ExpectedRevision": 0,
			"Binding": planBody{"Role": role, "Scope": scope, "Fields": fields}, "Source": "duty", "Purpose": "basepay"}
		if i == 0 {
			command["ValidFrom"], command["PayScope"], command["Attribution"] = nil, nil, nil
		} else {
			command["ValidUntil"] = "2027-04-01T00:00:00.00001000+08:00"
			command["PayScope"] = planBody{"planMode": "all", "departments": []planBody{foreign}, "grades": []string{}, "plans": []string{}}
		}
		_, e = tx.Exec(ctx, "INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation,request_id,command) VALUES($1,$2,1,$3,$4,$5,'issue',$6,$7)", inst, grant, role, scope, fields, request, command)
		must(t, e)
		must(t, tx.Commit(ctx))
	}

	type check struct {
		version                                      int
		table, key, column, read, extra, bad, remove string
	}
	checks := []check{
		{106, "payroll.inbox", "source_id,version", "envelope", "payroll.received_delivery_value(instance_id,delivery_id)", "", "UPDATE payroll.inbox SET envelope=jsonb_set(envelope,'{original,undocumented}','null')", "UPDATE payroll.inbox SET envelope=envelope #- '{original,undocumented}'"},
		{107, "payroll.setup_receipt", "subject_id,request_id", "result", "payroll.setup_result(instance_id,subject_id,request_id)", "immutable_receipt", "UPDATE payroll.setup_receipt SET result=result||'{\"undocumented\":false}'", "UPDATE payroll.setup_receipt SET result=result-'undocumented'"},
		{108, "payroll.trial", "assignment_id,id", "result", "payroll.trial_original_result(instance_id,id)", "", "UPDATE payroll.trial SET result=jsonb_set(result,'{lines,0,undocumented}','1')", "UPDATE payroll.trial SET result=result #- '{lines,0,undocumented}'"},
		{109, "access.query_target", "grant_id", "pay_scope", "access.salary_selection_value(instance_id,salary_selection_id)", "immutable_query_target", "UPDATE access.query_target SET pay_scope=jsonb_set(pay_scope,'{departments,0,undocumented}','1')", "UPDATE access.query_target SET pay_scope=pay_scope #- '{departments,0,undocumented}'"},
	}
	snapshot := func(c check, field string) []string {
		t.Helper()
		rows, e := pool.Query(ctx, "SELECT jsonb_build_array("+c.key+","+field+")::text FROM "+c.table+" ORDER BY "+c.key)
		must(t, e)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var v string
			must(t, rows.Scan(&v))
			out = append(out, v)
		}
		must(t, rows.Err())
		return out
	}
	mutate := func(c check, query string) {
		t.Helper()
		if c.extra != "" {
			query = "ALTER TABLE " + c.table + " DISABLE TRIGGER " + c.extra + "; " + query + "; ALTER TABLE " + c.table + " ENABLE TRIGGER " + c.extra
		}
		exec(query)
	}
	commandCheck := check{table: "access.grant_revision", key: "grant_id,revision"}
	originalCommands := snapshot(commandCheck, "command")
	original := make(map[int][]string)
	for _, c := range checks {
		original[c.version] = snapshot(c, c.column)
		mutate(c, c.bad)
	}
	for _, c := range checks {
		out, e := migrate()
		if e == nil || !strings.Contains(out, c.table+"."+c.column) || !strings.Contains(out, "undocumented=") {
			t.Fatalf("migration %d expected field and affected rows: %s %v", c.version, out, e)
		}
		var applied bool
		must(t, pool.QueryRow(ctx, "SELECT EXISTS(SELECT FROM public.goose_db_version WHERE is_applied AND version_id=$1)", c.version).Scan(&applied))
		if applied || len(snapshot(c, c.column)) != len(original[c.version]) {
			t.Fatalf("migration %d changed the old table or ledger after rejection", c.version)
		}
		mutate(c, c.remove)
		if c.version == 106 {
			exec(`CREATE FUNCTION public.omit_step_037() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RETURN NULL; END $$;
				CREATE FUNCTION public.install_omit_037() RETURNS event_trigger LANGUAGE plpgsql AS $$
				BEGIN
					IF EXISTS (SELECT FROM pg_event_trigger_ddl_commands() WHERE object_identity='payroll.received_original_step') THEN
						CREATE TRIGGER omit_step_037 BEFORE INSERT ON payroll.received_original_step FOR EACH ROW
							WHEN (NEW.position1=2 AND NEW.member_count=3) EXECUTE FUNCTION public.omit_step_037();
					END IF;
				END $$;
				CREATE EVENT TRIGGER install_omit_037 ON ddl_command_end WHEN TAG IN ('CREATE TABLE') EXECUTE FUNCTION public.install_omit_037()`)
			out, err := migrate()
			if err == nil || !strings.Contains(out, "payroll.inbox.envelope=1") {
				t.Fatalf("漏迁首份来件第二个步骤，预期逐行对账失败并准确计数: %v %s", err, out)
			}
			var completeRollback bool
			must(t, pool.QueryRow(ctx, "SELECT to_regclass('payroll.received_original_step') IS NULL AND NOT EXISTS(SELECT FROM public.goose_db_version WHERE version_id=106 AND is_applied)").Scan(&completeRollback))
			if !completeRollback {
				t.Fatal("漏迁后仍有新账本或明细表")
			}
			exec("DROP EVENT TRIGGER install_omit_037; DROP FUNCTION public.install_omit_037(); DROP FUNCTION public.omit_step_037()")
		}
		if !reflect.DeepEqual(snapshot(c, c.column), original[c.version]) {
			t.Fatalf("migration %d damaged a prior row", c.version)
		}
	}
	for run := 1; run <= 2; run++ {
		if out, e := migrate(); e != nil {
			t.Fatalf("retry %d: %v %s", run, e, out)
		}
		for _, c := range checks {
			if !reflect.DeepEqual(snapshot(c, c.read), original[c.version]) {
				t.Fatalf("migration %d: original identities, amounts or member order changed", c.version)
			}
		}
	}
	if !reflect.DeepEqual(snapshot(commandCheck, "access.original_command(instance_id,request_id)"), originalCommands) {
		t.Fatal("授权原命令丢失显式空值、缺失字段、分秒精度或逐份选择")
	}
	tx, err := pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	request := f.NewID()
	_, err = tx.Exec(ctx, "INSERT INTO access.grant_revision(instance_id,grant_id,revision,role_id,scope_id,fields_id,operation,request_id) VALUES($1,$2,2,$3,$4,$5,'revoke',$6)", inst, grants[0], role, scope, fields, request)
	must(t, err)
	_, err = tx.Exec(ctx, `INSERT INTO access.assignment_input(instance_id,request_id,id,subject,valid_from_present,valid_until_present,salary_selection_present,payroll_selection_present,salary_selection)
		SELECT instance_id,$2,$3,$4,false,false,true,false,salary_selection_id FROM access.query_target WHERE instance_id=$1 AND grant_id=$5`, inst, request, grants[0], person, grants[1])
	must(t, err)
	if _, err = tx.Exec(ctx, "SET CONSTRAINTS access.input_selection_owner IMMEDIATE"); err == nil || !strings.Contains(err.Error(), "scope belongs to a different grant") {
		t.Fatalf("原命令引用别份授予的选择应被拒绝: %v", err)
	}
}
