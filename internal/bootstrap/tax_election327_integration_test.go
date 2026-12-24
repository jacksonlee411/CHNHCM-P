//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	taxdb "chnhcm.local/chnhcm/internal/contexts/tax/infra/postgres"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Exercise M11's opening contract. Employment, principal and entitlement
// documents are independent synthetic inputs, not a customer onboarding.
func TestRegularElection327(t *testing.T) {
	h := fresh(t)
	for _, tc := range []struct {
		label                   string
		transfer, reverse, late bool
	}{
		{"同时领薪甲先", false, false, false}, {"同时领薪乙先", false, true, false},
		{"甲已享乙再申报", false, false, true}, {"甲离任乙续享", true, false, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			runElection327(t, h, tc.transfer, tc.reverse, tc.late)
		})
	}
}

func runElection327(t *testing.T, h *fixture, transfer, reverse, late bool) {
	id := f.NewID
	person, subject := id(), id()
	year := f.Period{From: "2025-01-01", Until: "2026-01-01"}
	s := taxdb.RegularStore{Store: &taxdb.Store{Instance: h.instance}}
	type employer struct {
		refs                tax.SourceAuthority
		role                tax.SourceSlice
		month               f.Period
		reg, claim, opening tax.Source
		proof, key          string
		err                 error
	}
	var firms [2]employer
	var lookups atomic.Int64
	s.Employment = func(_ context.Context, who, owner string, window f.Period) ([]tax.SourceSlice, error) {
		if who != person || window != year {
			return nil, errors.New("核任职人年不符")
		}
		for j := range firms {
			b := &firms[j]
			if b.refs.Authority == owner {
				lookups.Add(1)
				return []tax.SourceSlice{b.role}, nil
			}
		}
		return nil, errors.New("未指定的主体")
	}
	save := func(b *employer, kind, key string, v tax.SourceValue) (row tax.Source, err error) {
		permit := func(_ context.Context, _ string, cmd tax.SourceCommand, prior *tax.Source) (tax.SourceAuthority, error) {
			a := b.refs
			a.Person = cmd.Person
			if prior != nil {
				a.Person = prior.Person
			}
			if a.Person != "" {
				a.Assignments = []tax.SourceSlice{b.role}
			}
			return a, nil
		}
		v.Authority = b.refs.Authority
		if kind == "registration" {
			v.PurposeVersion = b.refs.Purposes[0].PurposeVersion
		} else {
			v.Person = person
			v.Scope = b.reg.Scope
		}
		err = pgx.BeginFunc(h.ctx, h.runtime.Pool, func(tx pgx.Tx) error {
			var e error
			row, e = s.Maintain(dbtx.With(h.ctx, tx), permit, subject, key, kind, tax.SourceCommand{Action: "create", SourceValue: v})
			return e
		})
		return
	}
	declare := func(j int) {
		b := &firms[j]
		d := &tax.Deduction{Category: "additional", Item: "elderCare", Beneficiary: "PARENT", Proof: b.proof, Revision: "1", Share: 10000, Amount: taxValue(int64(300000))}
		b.claim, b.err = save(b, "deduction", id(), tax.SourceValue{Period: b.month, Deduction: d})
	}
	for j := range firms {
		b := &firms[j]
		owner := id()
		u := tax.PrincipalUse{Period: year, EntityVersion: id(), EntityRevision: id(), PurposeVersion: id(), Declaration: id()}
		b.refs = tax.SourceAuthority{Authority: owner, AssignmentSource: id(), Purposes: []tax.PrincipalUse{u}}
		b.month = f.Period{From: fmt.Sprintf("2025-0%d-01", j+1), Until: fmt.Sprintf("2025-0%d-01", j+2)}
		span := year
		if j == 1 {
			span.From = "2025-02-01"
		} else if transfer {
			span.Until = "2025-02-01"
		}
		b.role = tax.SourceSlice{Assignment: id(), Employer: owner, Source: b.refs.AssignmentSource, Period: span, EntityVersion: u.EntityVersion, EntityRevision: u.EntityRevision, PurposeVersion: u.PurposeVersion, Declaration: u.Declaration}
		b.key, b.proof = id(), id()
		b.reg, b.err = save(b, "registration", id(), tax.SourceValue{Period: year, Registration: &tax.Registration{Region: "SH", Number: "ELECTION-" + owner}})
		must(t, b.err)
		_, e := h.admin.Exec(h.ctx, `INSERT INTO tax.deduction_evidence(instance_id,proof_id,revision,person_id,category,item,beneficiary,period,share_bps,ceiling,enjoyed,verified,issued_at)
 VALUES($1,$2,'1',$3,'additional','elderCare','PARENT',daterange($4::date,$5::date,'[)'),10000,300000,0,true,'2025-01-01 09:00+08')`, h.instance, b.proof, person, b.month.From, b.month.Until)
		must(t, e)
		if !late || j == 0 {
			declare(j)
			must(t, b.err)
		}
	}
	count := func() [5]int {
		return [5]int{h.scalar("SELECT count(*) FROM tax.ledger"), h.scalar("SELECT count(*) FROM tax.deduction_use"), h.scalar("SELECT count(*) FROM tax.opening"), h.scalar("SELECT count(*) FROM tax.command_receipt"), h.scalar("SELECT count(*) FROM tax.source_record")}
	}
	start := count()
	open := func(j int) {
		b := &firms[j]
		m := &tax.Opening{Origin: "ELECTION-" + b.key, Through: b.month.From[:7]}
		for k := 0; k <= j; k++ {
			day := firms[k].month.From[:7]
			zero := taxValue(int64(0))
			row := tax.OpeningMonth{Month: day, Line: b.key + day, Employed: taxValue(j == k), Income: zero, Exempt: zero, Expenses: zero, Special: zero, Additional: zero, Other: zero, Relief: zero, Withheld: zero}
			if j == k {
				row.Income = taxValue(int64(800000))
				row.Expenses = taxValue(int64(500000))
				row.Additional = taxValue(int64(300000))
				row.Uses = []tax.DeductionUse{{Revision: b.claim.Revision, Share: 10000, Amount: 300000}}
			}
			m.Months = append(m.Months, row)
		}
		b.opening, b.err = save(b, "opening", b.key, tax.SourceValue{Period: year, Opening: m})
	}
	x := &payrollCase{f: h, t: t}
	lock := "tax/deductions/" + h.instance + "/" + person
	a, b := func() { open(0) }, func() { open(1) }
	if late {
		x.contend327("tax.command_receipt", a, func() { declare(1) }, lock)
		must(t, firms[0].err)
		must(t, firms[1].err)
		b()
	} else {
		if reverse {
			a, b = b, a
		}
		x.contend327("tax.opening", a, b, lock)
	}
	expected := start
	if late {
		expected[3]++
		expected[4]++
	}
	for j := range firms {
		b := &firms[j]
		if transfer || late && j == 0 {
			must(t, b.err)
			if b.opening.Ledger == "" || h.scalar("SELECT count(*) FROM tax.deduction_use WHERE opening_revision=$1 AND deduction_revision=$2 AND month=$3 AND cents=300000", b.opening.Revision, b.claim.Revision, b.month.From) != 1 {
				t.Fatal("已享扣除未准确入原账", j)
			}
			old := b.opening
			open(j)
			must(t, b.err)
			if b.opening.Revision != old.Revision || b.opening.Ledger != old.Ledger {
				t.Fatal("原请求号重复享受")
			}
			for n := range expected {
				expected[n]++
			}
		} else {
			var fault *f.Fault
			if !errors.As(b.err, &fault) || fault.Status != 409 || fault.Code != "M11_PENDING" || b.opening.Revision != "" || b.opening.Ledger != "" {
				t.Fatal("分月并行申报未拒绝", j, b.err)
			}
		}
	}
	if transfer && firms[0].opening.Ledger == firms[1].opening.Ledger {
		t.Fatal("两单位合为一本账")
	}
	wantLookups := int64(4)
	if late {
		wantLookups = 2
	}
	if count() != expected || lookups.Load() != wantLookups {
		t.Fatal("开账、采用、回执、任职复核不符", count(), expected, lookups.Load())
	}
	t.Log("两单位申报与扣除，账、采用、期初、回执、来源及任职核查", start, expected, wantLookups)
}
