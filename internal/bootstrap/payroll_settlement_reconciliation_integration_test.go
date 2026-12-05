//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestPayrollStatutoryChanges226(t *testing.T) {
	x := newPayrollNamed(t, "MONTH", "责任主体更正")
	const month = "2027-04"
	x.award("FIRST", month+"-01", "10000", nil)
	x.mapping(1, "")
	period := x.period(month, "CALENDAR")
	legal := &legal206{x.t, x.f, x.b, map[string]string{"CN": geoCountry203(t, x.f, "CN")}}
	a := x.sample.entity
	b := legal.create("CN-XFER-226", "CN", "legal_person")["id"].(string)
	for _, entity := range []string{a, b} {
		x.declare226(entity, "withholding")
		x.declare226(entity, "contribution")
	}
	assess := func(kind, authority, amount string) {
		t.Helper()
		url := "/api/v1/" + kind + "/assignments/" + x.id + "/assessment?month=" + month
		in := planBody{"authorityId": authority, "amount": amount, "region": "合成地区", "basisKind": "SYNTHETIC", "evidence": "责任更正复验"}
		if kind == "tax" {
			in["gross"] = "10000"
		} else {
			in["employerAmount"] = "200"
		}
		if old, ok := x.b.call("GET", url, nil, "", 200)["record"].(planBody); ok {
			in["expectedRevision"] = old["revision"]
		}
		x.b.call("POST", url, in, f.NewID(), 200)
	}
	path := x.term + "/settlement"
	view := func() planBody { return x.b.call("GET", path+"?periodId="+period, nil, "", 200) }
	seal := func() planBody {
		candidate := x.b.call("POST", path+"/prepare", planBody{"periodId": period}, f.NewID(), 200)
		out := x.b.call("POST", path+"/confirm", planBody{"periodId": period, "candidateId": candidate["id"]}, f.NewID(), 200)
		if view()["needsReview"] != false {
			t.Fatal("已采用本次修订，仍提示重核")
		}
		return out
	}
	assess("tax", a, "100")
	assess("contribution", a, "1000")
	first := seal()
	if first["netCents"] != 890000.0 {
		t.Fatal(first["netCents"])
	}
	for _, change := range []struct {
		kind, table, amount string
		want                int
	}{
		{"tax", "tax.commitment", "100", 10000}, {"contribution", "contribution.deduction", "1000", 100000},
	} {
		assess(change.kind, b, change.amount)
		if view()["needsReview"] != true {
			t.Fatalf("仅变更 %s 后遗漏待复核提示", change.kind)
		}
		result := seal()
		if result["netDeltaCents"] != 0.0 {
			t.Fatal("同额换主体错误改变净薪")
		}
		sum := "SELECT coalesce(sum(delta_cents),0) FROM " + change.table + " WHERE authority_id=$1"
		if x.f.scalar(sum, a) != 0 || x.f.scalar(sum, b) != change.want {
			t.Fatal("责任主体差额未转移", change.table)
		}
	}
	assess("tax", a, "80")
	latest := seal()
	if latest["netCents"] != 892000.0 || latest["netDeltaCents"] != 2000.0 || x.f.scalar("SELECT sum(delta_cents) FROM tax.commitment WHERE authority_id=$1", b) != 0 || x.f.scalar("SELECT sum(delta_cents) FROM tax.commitment WHERE authority_id=$1", a) != 8000 {
		t.Fatal("更正回原责任主体及金额后账实不符")
	}
	x.restart()
	records := view()["results"].([]any)
	old := records[len(records)-1].(planBody)
	if old["id"] != first["id"] || old["netCents"] != 890000.0 || old["tax"].(planBody)["authorityId"] != a {
		t.Fatal("旧封存原号或原归属改变")
	}
}

func TestPayrollSettlementUpgrade226(t *testing.T) {
	ctx := t.Context()
	pool := newStaffingMigrationPool(t)
	must(t, bootstrap.Migrate(ctx, pool, hireMigrationSet(t, func(v string) bool { return v < "00077" })))
	instance, person, previous, result := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	a, b, r1, r2 := f.NewID(), f.NewID(), f.NewID(), f.NewID()
	// Recreate the two immutable entries written by 00075 for an accepted
	// authority change. Both the original deltas and source identifiers survive.
	for _, d := range []struct{ schema, ledger, basis string }{{"tax", "commitment", "assessment"}, {"contribution", "deduction", "obligation"}} {
		assignment, purpose, declaration := f.NewID(), f.NewID(), f.NewID()
		refs := []string{purpose, declaration}
		insertLegacyStatutory(t, pool, d.schema+"."+d.basis, instance, legacyStatutory(d.schema, person, assignment, r1, "", a, refs, 10000))
		insertLegacyStatutory(t, pool, d.schema+"."+d.basis, instance, legacyStatutory(d.schema, person, assignment, r2, r1, b, refs, 8000))
		_, err := pool.Exec(ctx, "INSERT INTO "+d.schema+"."+d.ledger+"(instance_id,person_id,month,result_id,previous_result,authority_id,source_revision,amount_cents,delta_cents) VALUES ($1,$2,'2027-04-01',$3,NULL,$5,$7,10000,10000),($1,$2,'2027-04-01',$4,$3,$6,$8,8000,-2000)", instance, person, previous, result, a, b, r1, r2)
		must(t, err)
	}
	for i := 0; i < 2; i++ {
		must(t, bootstrap.Migrate(ctx, pool, migrations.Files))
		for _, table := range []string{"tax.commitment", "contribution.deduction"} {
			var oldSum, newSum, originals, offsets int
			must(t, pool.QueryRow(ctx, "SELECT sum(delta_cents) FILTER(WHERE authority_id=$1),sum(delta_cents) FILTER(WHERE authority_id=$2),count(*) FILTER(WHERE entry_kind='adopted' AND ((source_revision=$3 AND delta_cents=10000) OR (source_revision=$4 AND delta_cents=-2000))),count(*) FILTER(WHERE entry_kind='transfer') FROM "+table, a, b, r1, r2).Scan(&oldSum, &newSum, &originals, &offsets))
			if oldSum != 0 || newSum != 8000 || originals != 2 || offsets != 2 {
				t.Fatal(table, oldSum, newSum, originals, offsets)
			}
		}
	}
}
