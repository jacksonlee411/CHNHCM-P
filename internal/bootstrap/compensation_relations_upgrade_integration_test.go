//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	"chnhcm.local/chnhcm/internal/foundation"
)

// Each scope owns its ordered members, including when both scopes adopted the same two original revisions.
func TestCompensationScopeRelationUpgradeAndOrder(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	prior := hireMigrationSet(t, func(version string) bool { return version <= "00088" || version == "00090" })
	must(t, bootstrap.Migrate(ctx, pool, prior))
	_, err := pool.Exec(ctx, `WITH ids AS (
 SELECT gen_random_uuid() instance,gen_random_uuid() enterprise,gen_random_uuid() plan,
        gen_random_uuid() source,gen_random_uuid() record,gen_random_uuid() original
), members AS (
 SELECT ids.*,jsonb_build_object('dimension','grade','id',original,'sourceVersion',source,'recordId',record,'revision',original,'name','甲') a,
 jsonb_build_object('dimension','jobFamily','id',record,'sourceVersion',source,'recordId',record,'revision',original,'name','乙') b FROM ids
), revisions AS (
 SELECT members.*,sequence,gen_random_uuid() version FROM members CROSS JOIN generate_series(1,5) sequence
) INSERT INTO configuration.plan_scope_version(instance_id,enterprise_id,plan_id,version,policy)
 SELECT instance,enterprise,plan,version,jsonb_build_object('version',version,'mode',CASE WHEN sequence<=2 THEN 'SELECTED' ELSE 'ENTERPRISE' END,
 'observedFor',jsonb_build_object('from','2026-05-01')) ||
 CASE sequence WHEN 1 THEN jsonb_build_object('members',jsonb_build_array(a,b))
 WHEN 2 THEN jsonb_build_object('members',jsonb_build_array(b,a))
 WHEN 3 THEN '{"members":[]}'::jsonb WHEN 4 THEN '{"members":null}'::jsonb ELSE '{"unmapped227":true}'::jsonb END FROM revisions;
 CREATE TABLE expected_227_scope AS TABLE configuration.plan_scope_version`)
	must(t, err)
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "configuration.plan_scope_version.policy reconciliation (rows): 1") {
		t.Fatalf("一个范围版带有未知键，实际迁移结果为 %v", err)
	}
	var intact bool
	must(t, pool.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=96 AND is_applied)
 AND NOT EXISTS(TABLE expected_227_scope EXCEPT ALL TABLE configuration.plan_scope_version)
 AND NOT EXISTS(TABLE configuration.plan_scope_version EXCEPT ALL TABLE expected_227_scope)
 AND to_regclass('compensation.plan_component') IS NULL`).Scan(&intact))
	if !intact {
		t.Fatal("失败后原范围或本迁移之前的计划修订已改变")
	}
	_, err = pool.Exec(ctx, `ALTER TABLE configuration.plan_scope_version DISABLE TRIGGER immutable_scope_version;
 UPDATE configuration.plan_scope_version SET policy=policy-'unmapped227' WHERE policy ? 'unmapped227';
 ALTER TABLE configuration.plan_scope_version ENABLE TRIGGER immutable_scope_version;
 UPDATE expected_227_scope SET policy=policy-'unmapped227' WHERE policy ? 'unmapped227'`)
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		must(t, pool.QueryRow(ctx, `SELECT count(*)=5 AND bool_and(configuration.plan_scope_original(s)=old.policy)
 AND (SELECT count(*)=4 FROM configuration.plan_scope_member)
 AND NOT EXISTS(SELECT FROM expected_227_scope prior
 CROSS JOIN LATERAL jsonb_array_elements(nullif(prior.policy->'members','null'::jsonb)) WITH ORDINALITY AS item(value,n)
 LEFT JOIN configuration.plan_scope_member m ON (m.instance_id,m.enterprise_id,m.plan_id,m.version,m.ordinal)=
 (prior.instance_id,prior.enterprise_id,prior.plan_id,prior.version,item.n)
 WHERE (m.name,m.target_id::text,m.adopted_source::text,m.adopted_record::text,m.adopted_revision::text) IS DISTINCT FROM
 (item.value->>'name',item.value->>'id',item.value->>'sourceVersion',item.value->>'recordId',item.value->>'revision'))
 FROM configuration.plan_scope_version s JOIN expected_227_scope old USING(instance_id,enterprise_id,plan_id,version)`).Scan(&intact))
		if !intact {
			t.Fatal("各自的顺序、原采用、空数组、显式空值或缺失成员已改变")
		}
	}
	_, err = pool.Exec(ctx, `INSERT INTO configuration.plan_scope_member
 (instance_id,enterprise_id,plan_id,version,ordinal,dimension,target_id,adopted_source,adopted_record,adopted_revision)
 SELECT instance_id,enterprise_id,plan_id,version,3,dimension,target_id,adopted_source,adopted_record,adopted_revision
 FROM configuration.plan_scope_member WHERE ordinal=1 LIMIT 1`)
	if err == nil || !strings.Contains(err.Error(), "sealed configuration.plan_scope_member") {
		t.Fatalf("已保存的范围不能追加第三个成员，实际为 %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO configuration.plan_scope_version
 (instance_id,enterprise_id,plan_id,version,mode,observed_from,has_members,members_count)
 SELECT instance_id,enterprise_id,plan_id,gen_random_uuid(),'SELECTED',observed_from,true,1
 FROM configuration.plan_scope_version LIMIT 1`)
	if err == nil || !strings.Contains(err.Error(), "incomplete configuration.plan_scope_member") {
		t.Fatalf("保存缺少预期成员的范围应整笔失败，实际为 %v", err)
	}
}

func TestCompensationOriginalOperatorsFollowCurrentFieldAccess(t *testing.T) {
	h := staffingSetup307(t)
	b := h.b
	grade := h.create("grade", "HIST-227", "")["id"]
	rate := b.call("POST", rates210, planBody{"action": "CREATE", "gradeId": grade, "frequency": "MONTH", "currency": "CNY",
		"unit": "PER_MONTH", "effectiveDate": "2027-01-01", "changes": planBody{"form": "FIXED", "amount": "10000.00"}}, foundation.NewID(), 200)
	plan := b.call("POST", plans210, newPlan210("HIST-227", planBody{"mode": "ENTERPRISE"},
		fixed210("MEAL", "餐补", "50.00", "MONTH")), foundation.NewID(), 200)
	for _, object := range []struct {
		base, permission string
		saved            planBody
	}{{rates210, "graderate.history.read", rate}, {plans210, "compplan.history.read", plan}} {
		t.Run(object.permission, func(t *testing.T) {
			path := resultPath210(object.base, object.saved) + "/history?sourceVersion=" + object.saved["sourceVersion"].(string)
			read := func() planBody {
				t.Helper()
				rows := b.call("GET", path, nil, "", 200)["items"].([]any)
				if len(rows) != 1 {
					t.Fatalf("按原来源查询返回 %d 行", len(rows))
				}
				item := rows[0].(planBody)
				if item["sourceVersion"] != object.saved["sourceVersion"] || item["after"].(planBody)["revision"] != object.saved["revision"] {
					t.Fatal("办理人的字段权变化影响了原来源或修订")
				}
				return item
			}
			original, ok := read()["operator"].(string)
			if !ok || original == "" {
				t.Fatal("有权经办人未读到保存时的办理人")
			}
			h.f.exec(`UPDATE access.subject_grant SET read_fields=array_remove(read_fields,'operator')
			 WHERE principal_id=$1 AND action=$2 AND 'operator'=ANY(read_fields)`, b.subject, object.permission)
			if _, visible := read()["operator"]; visible {
				t.Fatal("撤回历史办理人字段权后仍可见该字段")
			}
			h.f.exec(`UPDATE access.subject_grant SET read_fields=array_append(read_fields,'operator')
			 WHERE principal_id=$1 AND action=$2 AND NOT 'operator'=ANY(read_fields)`, b.subject, object.permission)
			if read()["operator"] != original {
				t.Fatal("恢复权限后读到的办理人与原件不同")
			}
		})
	}
}
