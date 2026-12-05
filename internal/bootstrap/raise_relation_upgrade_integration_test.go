//go:build integration

package bootstrap_test

import (
	"strings"
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
)

func TestRaiseRelationUpgradeRollbackAndOrder(t *testing.T) {
	pool := newStaffingMigrationPool(t)
	ctx := t.Context()
	old := hireMigrationSet(t, func(number string) bool { return number <= "00088" })
	must(t, bootstrap.Migrate(ctx, pool, old))
	_, err := pool.Exec(ctx, `INSERT INTO compensation.raise_cycle
 SELECT gen_random_uuid(),gen_random_uuid(),gen_random_uuid(),
 '{"name":"试算","fiscalFrom":"2027-01-01","fiscalThrough":"2027-12-31","effectiveDate":"2027-04-01","openDate":"2026-11-01","closeDate":"2027-04-30"}';
 INSERT INTO compensation.raise_pool SELECT instance_id,id,'拨付甲','FISCAL',500000 FROM compensation.raise_cycle;
 INSERT INTO compensation.raise_pool SELECT instance_id,id,'拨付乙','ANNUAL',500000 FROM compensation.raise_cycle;
 INSERT INTO compensation.raise_line SELECT instance_id,gen_random_uuid(),id,gen_random_uuid(),gen_random_uuid(),0,
 jsonb_build_object('assignmentSource',gen_random_uuid(),'monthlyCents',0,'issue','待补生效日的原基本月薪') FROM compensation.raise_cycle;
 INSERT INTO compensation.raise_allocation(instance_id,line_id,version,state,parts,costs,basis_token,operator_id)
 SELECT instance_id,id,1,'RESERVED',
 '[{"reason":"绩效","reference":"拨付甲","monthlyCents":30000},{"reason":"普调","reference":"拨付甲","monthlyCents":20000}]',
 '{"拨付甲":450000,"拨付乙":0}','冻结依据',gen_random_uuid() FROM compensation.raise_line;
 INSERT INTO compensation.raise_receipt
 SELECT instance_id,gen_random_uuid(),gen_random_uuid(),'\x01',jsonb_build_object('cycleId',id,'unknown',true) FROM compensation.raise_cycle;
 CREATE TABLE public.raise_prior_ledger AS TABLE goose_db_version`)
	must(t, err)
	if err = bootstrap.Migrate(ctx, pool, migrations.Files); err == nil || !strings.Contains(err.Error(), "compensation.raise_receipt.fact=1") {
		t.Fatalf("原回执含未知键，应报告受影响的一行，实际为 %v", err)
	}
	var intact bool
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('compensation.raise_increment') IS NULL
 AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=90)
 AND (SELECT fact ? 'unknown' FROM compensation.raise_receipt)
 AND (SELECT parts->1->>'reason'='普调' FROM compensation.raise_allocation)`).Scan(&intact))
	if !intact {
		t.Fatal("迁移失败后原分配、回执或账本有变")
	}
	// Repair only the deliberately malformed old fixture, then retry the same database.
	_, err = pool.Exec(ctx, `ALTER TABLE compensation.raise_receipt DISABLE TRIGGER immutable_fact;
 UPDATE compensation.raise_receipt SET fact=fact-'unknown';
 ALTER TABLE compensation.raise_receipt ENABLE TRIGGER immutable_fact`)
	must(t, err)
	_, err = pool.Exec(ctx, `ALTER TABLE compensation.raise_receipt DISABLE TRIGGER immutable_fact;
 UPDATE compensation.raise_receipt SET fact=jsonb_set(fact,'{cycleId}',to_jsonb(gen_random_uuid()));
 ALTER TABLE compensation.raise_receipt ENABLE TRIGGER immutable_fact;
 ALTER TABLE compensation.raise_line DISABLE TRIGGER immutable_fact;
 UPDATE compensation.raise_line SET basis=basis||jsonb_build_object('baseAwardId',gen_random_uuid(),'baseRevision',gen_random_uuid());
 ALTER TABLE compensation.raise_line ENABLE TRIGGER immutable_fact`)
	must(t, err)
	err = bootstrap.Migrate(ctx, pool, migrations.Files)
	if err == nil || !strings.Contains(err.Error(), "compensation.raise_receipt.fact=1") || !strings.Contains(err.Error(), "compensation.raise_line.basis=1") {
		t.Fatalf("两个原引用均无目标，应分别报告各列影响的一行，实际为 %v", err)
	}
	must(t, pool.QueryRow(ctx, `SELECT to_regclass('compensation.raise_increment') IS NULL
 AND NOT EXISTS(SELECT FROM goose_db_version WHERE version_id=90)
 AND (SELECT basis ? 'baseAwardId' FROM compensation.raise_line)
 AND (SELECT fact->>'cycleId' <> c.id::text FROM compensation.raise_receipt r JOIN compensation.raise_cycle c USING(instance_id))`).Scan(&intact))
	if !intact {
		t.Fatal("无对应原件的旧行或账本在迁移失败后有变")
	}
	_, err = pool.Exec(ctx, `ALTER TABLE compensation.raise_receipt DISABLE TRIGGER immutable_fact;
 UPDATE compensation.raise_receipt r SET fact=jsonb_set(fact,'{cycleId}',to_jsonb(c.id)) FROM compensation.raise_cycle c WHERE c.instance_id=r.instance_id;
 ALTER TABLE compensation.raise_receipt ENABLE TRIGGER immutable_fact;
 ALTER TABLE compensation.raise_line DISABLE TRIGGER immutable_fact;
 UPDATE compensation.raise_line SET basis=basis-'baseAwardId'-'baseRevision';
 ALTER TABLE compensation.raise_line ENABLE TRIGGER immutable_fact`)
	must(t, err)
	for range 2 {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		must(t, bootstrap.CheckCurrentStorage(ctx, pool))
		must(t, pool.QueryRow(ctx, `SELECT
 (SELECT name='试算' AND fiscal_from=DATE '2027-01-01' AND effective_date=DATE '2027-04-01' FROM compensation.raise_cycle)
 AND (SELECT monthly_cents=0 AND base_revision IS NULL AND issue='待补生效日的原基本月薪' FROM compensation.raise_line)
 AND (SELECT array_agg(reason ORDER BY ordinal)=ARRAY['绩效','普调']
      AND array_agg(monthly_cents ORDER BY ordinal)=ARRAY[30000,20000]::bigint[] FROM compensation.raise_increment)
 AND (SELECT sum(cents)=450000 AND count(*)=2 AND min(cents)=0 FROM compensation.raise_pool_charge)
 AND (SELECT r.cycle_id=c.id AND r.line_id IS NULL AND r.allocation_version IS NULL FROM compensation.raise_receipt r JOIN compensation.raise_cycle c USING(instance_id))
 AND NOT EXISTS(TABLE public.raise_prior_ledger EXCEPT ALL TABLE goose_db_version)`).Scan(&intact))
		if !intact {
			t.Fatal("升库或重跑后原版顺序、金额、空引用或账本有变")
		}
	}
	_, err = pool.Exec(ctx, `INSERT INTO compensation.raise_increment
 SELECT instance_id,line_id,version,3,'补入','拨付甲',1 FROM compensation.raise_allocation`)
	if err == nil || !strings.Contains(err.Error(), "sealed raise allocation") {
		t.Fatalf("给已经保存的分配追加第三个成员，应被拒绝，实际为 %v", err)
	}
}
