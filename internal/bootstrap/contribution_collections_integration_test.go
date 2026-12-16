//go:build integration

package bootstrap_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type collectionGuard135 struct {
	*contributionGuard
	denied    string
	onEvent   *bool
	afterRead *bool
	late      error
}

func (g collectionGuard135) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	if in.Statutory != nil && in.Statutory.Revision == g.denied && (g.onEvent == nil || *g.onEvent) {
		if g.afterRead != nil {
			*g.afterRead = true
		}
		return a.Decision{}, nil
	}
	return g.contributionGuard.Decide(ctx, in)
}
func (g collectionGuard135) ValidateUse() error {
	if g.onEvent != nil && *g.onEvent {
		return g.late
	}
	return nil
}

type collectionProbe135 struct {
	pgx.Tx
	hit     bool
	queries [3]int // orphan check, event links, adopted population
	fault   string
	wrong   string
	applied bool
	cause   error
}

type collectionRow135 struct {
	pgx.Row
	tx     *collectionProbe135
	column int
}

func (r collectionRow135) Scan(v ...any) error {
	e := r.Row.Scan(v...)
	if e != nil || r.tx.applied {
		return e
	}
	r.tx.applied = true
	if r.tx.cause != nil {
		return r.tx.cause
	}
	*v[r.column].(*string) = r.tx.wrong
	return nil
}
func (tx *collectionProbe135) QueryRow(ctx context.Context, q string, args ...any) pgx.Row {
	if strings.Contains(q, "SELECT EXISTS(SELECT FROM contribution.deduction d") {
		tx.hit = true
		tx.queries[0]++
	}
	if strings.Contains(q, "SELECT count(*)=cardinality($5::uuid[])") && strings.Contains(q, "FROM contribution.deduction WHERE") {
		tx.queries[2]++
	}
	row := tx.Tx.QueryRow(ctx, q, args...)
	switch {
	case tx.fault == "person" && strings.Contains(q, "FROM contribution.obligation b WHERE") && strings.Contains(q, "AND revision=$4"):
		return collectionRow135{row, tx, 2}
	case tx.fault == "allocation" && strings.Contains(q, "coalesce(c.id::text,'')"):
		return collectionRow135{row, tx, 4}
	case tx.fault == "version" && strings.Contains(q, "SELECT b.revision::text,l.enrollment_version::text"):
		return collectionRow135{row, tx, 0}
	case tx.fault == "mixed" && strings.Contains(q, "SELECT b.person_id::text,b.revision::text"):
		return collectionRow135{row, tx, 0}
	}
	return row
}

func (tx *collectionProbe135) Query(ctx context.Context, q string, args ...any) (pgx.Rows, error) {
	if tx.fault == "swap" && strings.Contains(q, "ORDER BY b.ordinal,a.kind") {
		tx.applied = true
		q = strings.Replace(q, "a.kind,a.account_id::text", "CASE a.kind WHEN 'medical' THEN 'housing' WHEN 'housing' THEN 'medical' ELSE a.kind END,a.account_id::text", 1)
		q = strings.Replace(q, "ORDER BY b.ordinal,a.kind", "ORDER BY b.ordinal,3", 1)
	}
	if tx.fault == "duplicate" && strings.Contains(q, "ORDER BY b.ordinal,a.kind") {
		tx.applied = true
		q = strings.Replace(q, "a.kind,a.account_id::text", "CASE WHEN a.kind='medical' THEN 'housing' ELSE a.kind END,a.account_id::text", 1)
		q = strings.Replace(q, "ORDER BY b.ordinal,a.kind", "AND a.kind<>'housing' UNION ALL "+strings.Replace(strings.Split(q, "ORDER BY b.ordinal,a.kind")[0], "CASE WHEN a.kind='medical' THEN 'housing' ELSE a.kind END", "a.kind", 1)+" AND a.kind='medical' ORDER BY 3", 1)
	}
	if tx.fault == "snapshot" && strings.Contains(q, "FROM contribution.obligation_line l JOIN contribution.obligation_account") {
		tx.applied = true
		q = strings.Replace(q, "l.payroll_cents", "CASE WHEN a.kind='pension' THEN 80000 ELSE l.payroll_cents END", 1)
	}
	if tx.fault == "account" && strings.Contains(q, "ORDER BY b.ordinal,a.kind") {
		tx.applied = true
		q = strings.Replace(q, "a.account_id::text", "$5::text", 1)
		args = append(args, tx.wrong)
	}
	if strings.Contains(q, "WITH included AS") {
		tx.hit = true
		tx.queries[1]++
		switch tx.fault {
		case "lost":
			tx.applied = true
			q += " WHERE false"
		case "other-event":
			tx.applied = true
			q = strings.Replace(q, "o.event_id::text", "gen_random_uuid()::text", 1)
		case "event":
			q = strings.Replace(q, "o.event_id::text", "NULL::text", 1)
		case "orphan":
			q = strings.Replace(q, "FROM refs r LEFT JOIN", "FROM (SELECT result_id FROM refs UNION SELECT gen_random_uuid()) r LEFT JOIN", 1)
		case "cycle":
			q = strings.Replace(q, "coalesce(d.previous_result::text,'')", "d.result_id::text", 1)
		}
	}
	return tx.Tx.Query(ctx, q, args...)
}

// The two reversal paths are independent synthetic M12 months. They do not
// simulate payroll fulfillment, tax confirmation or their exclusion rules.
func TestContributionCollections135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	for _, month := range []string{"2025-07", "2025-08"} {
		full := month == "2025-08"
		assessed := c.determine(v, month, "")
		var target p.ContributionItem
		for _, item := range assessed.Items {
			if item.Kind == "pension" {
				target = item
			}
		}
		in := p.AssessmentQuery{Person: v.person, Month: month, Account: target.Account, ID: target.ID, Revision: target.Revision, IncludePayrollCollections: true}
		call := func(g a.Guard, req p.AssessmentQuery, probe *collectionProbe135) (p.ContributionView, error) {
			aux := func() [3]int {
				scalar := c.h.f.scalar
				return [3]int{scalar("SELECT count(*) FROM contribution.deduction"), scalar("SELECT count(*) FROM contribution.regular_adoption"), scalar("SELECT count(*) FROM contribution.adoption_line")}
			}
			extras := aux()
			before := c.counts()
			firstQuery := probe.queries
			var out p.ContributionView
			e := c.tx(func(ctx context.Context) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				probe.Tx = tx
				out, e = c.s.Assessment(dbtx.With(ctx, probe), g, req)
				return e
			})
			if before != c.counts() || extras != aux() {
				t.Fatal("read touched ledger")
			}
			if e == nil {
				want := firstQuery
				if out.PayrollCollections != nil {
					for i := range want {
						want[i]++
					}
				}
				if probe.queries != want {
					t.Fatal("unexpected event queries", firstQuery, probe.queries, want)
				}
			}
			return out, e
		}
		visible := func(count int) []p.PayrollCollection {
			t.Helper()
			probe := new(collectionProbe135)
			out, e := call(c.g, in, probe)
			must(t, e)
			if !probe.hit || out.PayrollCollections == nil || *out.PayrollCollections == nil || len(*out.PayrollCollections) != count || len(out.Items) != 1 || out.Items[0].Assignment != v.main || out.Items[0].Revision != target.Revision || out.Items[0].PayrollCents != 0 {
				t.Fatal("wrong exact view", out)
			}
			return *out.PayrollCollections
		}
		restricted := func() {
			t.Helper()
			for _, d := range []string{"ordinary", "housing", "registration", "target", "person", "revision"} {
				req := in
				guard := collectionGuard135{contributionGuard: c.g}
				switch d {
				case "ordinary":
					req.IncludePayrollCollections = false
				case "housing":
					guard.hidden = c.accounts["housing"].ID
				case "registration":
					guard.denied = v.regs[4].Revision
				case "target":
					guard.hidden = target.Account
				case "person":
					req.Person = c.people[1].person
				case "revision":
					req.Revision = f.NewID()
				}
				probe := new(collectionProbe135)
				got, e := call(guard, req, probe)
				guard.hidden = ""
				if probe.hit || got.PayrollCollections != nil {
					t.Fatal("probed events", d)
				}
				if d == "person" || d == "target" || d == "revision" {
					var fault *f.Fault
					if !errors.As(e, &fault) || fault.Status != 404 || !reflect.ValueOf(got).IsZero() {
						t.Fatal("wrong target", d, got, e)
					}
				} else if e != nil || len(got.Items) != 1 || got.Items[0].ID != target.ID {
					t.Fatal("lost authorized line", d, e)
				}
			}
		}
		badMatrix := func() {
			for _, fault := range []string{"swap", "duplicate", "snapshot"} {
				c.g.hidden = c.accounts["housing"].ID
				probe := &collectionProbe135{fault: fault}
				view, e := call(c.g, in, probe)
				c.g.hidden = ""
				var f0 *f.Fault
				if !probe.applied || probe.hit || !errors.As(e, &f0) || f0.Code != "CONTRIBUTION_VERIFICATION" || !reflect.ValueOf(view).IsZero() {
					t.Fatal("matrix or snapshot", fault, e)
				}
				var pg *pgconn.PgError
				if errors.As(e, &pg) {
					t.Fatal(pg)
				}
			}
		}
		badMatrix()
		restricted()
		visible(0)
		if !full {
			other := c.determine(c.people[1], month, "")
			// Today's registration may start after the original period.
			// Historical entitlement does not require today's five registrations.
			var otherLine p.ContributionItem
			for _, l := range other.Items {
				if l.Kind == "pension" {
					otherLine = l
				}
			}
			originalQuery := p.AssessmentQuery{Person: c.people[1].person, Month: month, Account: otherLine.Account, ID: otherLine.ID, Revision: otherLine.Revision, IncludePayrollCollections: true}
			var shortened p.Source
			for _, r := range c.people[1].regs {
				if r.Enrollment.Kind != "housing" {
					continue
				}
				shorter := r.SourceValue
				shorter.From = "2025-08-01"
				short := c.save("enrollment", shorter, r)
				shortened = short
				t.Logf("shortened declaration=%s -> %s", r.Revision, short.Revision)
			}
			for _, deny := range []bool{true, false} {
				if deny {
					c.g.hidden = c.accounts["housing"].ID
				}
				probe := new(collectionProbe135)
				got, err := call(c.g, originalQuery, probe)
				c.g.hidden = ""
				if err != nil || len(got.Items) != 1 || got.Items[0].ID != otherLine.ID || deny && (probe.hit || got.PayrollCollections != nil) || !deny && (!probe.hit || got.PayrollCollections == nil || len(*got.PayrollCollections) != 0) {
					t.Fatal("shortened declaration", deny, err)
				}
			}
			// The revision starting in August is not a July dependency.
			unrelated := new(collectionProbe135)
			july, unrelatedErr := call(collectionGuard135{contributionGuard: c.g, denied: shortened.Revision}, originalQuery, unrelated)
			if unrelatedErr != nil || july.PayrollCollections == nil || len(*july.PayrollCollections) != 0 || len(july.Items) != 1 || july.Items[0].Revision != otherLine.Revision {
				t.Fatal("unrelated August revision blocked July", unrelatedErr)
			}
			partial := shortened.SourceValue
			partial.From = "2025-07-15"
			current := c.save("enrollment", partial, shortened)
			partialProbe := new(collectionProbe135)
			denied, partialErr := call(collectionGuard135{contributionGuard: c.g, denied: current.Revision}, originalQuery, partialProbe)
			if partialErr != nil || partialProbe.hit || denied.PayrollCollections != nil || len(denied.Items) != 1 {
				t.Fatal("partial July authority", partialErr)
			}
			restored, partialErr := call(c.g, originalQuery, partialProbe)
			if partialErr != nil || !partialProbe.hit || restored.PayrollCollections == nil || len(*restored.PayrollCollections) != 0 || len(restored.Items) != 1 || restored.Items[0].Revision != otherLine.Revision {
				t.Fatal("partial July restoration", partialErr)
			}
			// The first half is covered by a different stable registration.
			firstHalf := current.SourceValue
			firstHalf.From, firstHalf.Until = "2025-07-01", "2025-07-15"
			enrollment := *firstHalf.Enrollment
			enrollment.IncomeSource = ""
			firstHalf.Enrollment = &enrollment
			adjacent := c.save("enrollment", firstHalf, p.Source{})
			if adjacent.ID == current.ID {
				t.Fatal("expected a second registration")
			}
			for _, denied := range []string{adjacent.Revision, current.Revision, ""} {
				probe := new(collectionProbe135)
				shown, err := call(collectionGuard135{contributionGuard: c.g, denied: denied}, originalQuery, probe)
				if err != nil || len(shown.Items) != 1 || shown.Items[0].Revision != otherLine.Revision ||
					denied != "" && shown.PayrollCollections != nil || denied == "" && (shown.PayrollCollections == nil || len(*shown.PayrollCollections) != 0) {
					t.Fatal("two July registrations", denied, err)
				}
				t.Logf("July registrations=%s/%s denied=%q queries=%v", adjacent.ID, current.ID, denied, probe.queries)
			}
			stop := errors.New("rollback synthetic cross-person link")
			err := c.tx(func(ctx context.Context) error {
				tx, e := dbtx.Require(ctx)
				if e != nil {
					return e
				}
				_, e = tx.Exec(ctx, `INSERT INTO contribution.deduction(instance_id,person_id,month,result_id,authority_id,source_revision,amount_cents,delta_cents)
 VALUES($1,$2,$3,$4,$5,$6,114700,114700)`, c.s.Instance, v.person, month+"-01", f.NewID(), c.entity, other.Revision)
				if e != nil {
					return e
				}
				got, e := c.s.Assessment(ctx, c.g, in)
				var fault *f.Fault
				if !errors.As(e, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || !reflect.ValueOf(got).IsZero() {
					t.Fatal("orphan", got, e)
				}
				return stop
			})
			if err != stop {
				t.Fatal(err)
			}
			visible(0)
		}
		c.g.hidden = c.accounts["housing"].ID
		replaced := &collectionProbe135{fault: "account", wrong: target.Account}
		damaged, err := call(c.g, in, replaced)
		c.g.hidden = ""
		if !replaced.applied || err == nil || !reflect.ValueOf(damaged).IsZero() {
			t.Fatal("misdirected account", damaged, err)
		}
		var housingProof p.Source
		for _, l := range c.quote(v, month).Lines {
			if l.EmployeeCents > 0 {
				doc := c.evidence(v, month, l.Kind, l.EmployeeCents, p.Source{})
				if l.Kind == "housing" {
					housingProof = doc
				}
			}
		}
		first := c.collect(v, month, c.quote(v, month))
		badMatrix()
		start := visible(1)[0]
		if start.DeltaCents != 155000 || start.MonthCents != 155000 || start.Status != "valid" || start.PreviousEventID != "" || start.AssessmentRevision != assessed.Revision {
			t.Fatal(start)
		}
		restricted()
		for _, fault := range []string{"allocation", "other-event", "mixed", "lost", "person"} {
			probe := &collectionProbe135{fault: fault, wrong: f.NewID()}
			if fault == "mixed" {
				probe.cause = errors.Join(pgx.ErrNoRows, f.Fail(404, "OTHER", "private"), errors.New("late"))
			}
			got, err := call(c.g, in, probe)
			var safe *f.Fault
			if !probe.applied || !errors.As(err, &safe) || safe.Code != "CONTRIBUTION_VERIFICATION" || !reflect.ValueOf(got).IsZero() || probe.cause != nil && !errors.Is(err, probe.cause) {
				t.Fatal(fault, got, err)
			}
		}
		last := first
		carry := func() {
			in := apply135(c.quote(v, month))
			in.Previous, in.Prior, in.DeltaCents = last.Result, last.PriorIDs(), 0
			c.run(func(ctx context.Context) error { var e error; last, e = c.s.ReserveAndApply(ctx, in); return e })
		}
		if !full {
			carry()
		}
		undo := p.ReverseRequest{Person: v.person, Month: month, Original: last.Result, Result: f.NewID(), Revision: assessed.Revision, DeltaCents: -last.DeltaCents, Lines: last.Lines}
		c.run(func(ctx context.Context) error { var e error; last, e = c.s.Reverse(ctx, undo); return e })
		n := 2
		if !full {
			carry()
			n = 4
		}
		events := visible(n)
		for i, event := range events {
			status := "invalid"
			if !full && (i == 0 || i == 3) {
				status = "valid"
			}
			if event.Status != status || event.Reversal != (i == n-1 && full || !full && i == 2) || i > 0 && event.PreviousEventID != events[i-1].EventID || len(event.Lines) != 5 {
				t.Fatal(i, event)
			}
			for j, l := range event.Lines {
				amount := []int64{80000, 20000, 5000, 0, 50000}[j]
				if l.Kind != []string{"pension", "medical", "unemployment", "injury", "housing"}[j] || l.Assignment != v.main || l.Revision != start.Lines[j].Revision || l.ObligationID != start.Lines[j].ObligationID {
					t.Fatal(i, l)
				}
				initial := start.Lines[j].AllocationID
				if amount == 0 {
					if l.Carried || l.AllocationID != "" || l.OriginalAllocationID != "" || l.MonthCents != 0 || l.DeltaCents != 0 {
						t.Fatal("injury", l)
					}
				} else if full && i == 1 {
					if l.OriginalAllocationID != initial || !f.ValidID(l.AllocationID) || l.AllocationID == initial || l.Carried || l.MonthCents != 0 || l.DeltaCents != -amount {
						t.Fatal("refund", l)
					}
				} else if !f.ValidID(initial) || l.AllocationID != initial || l.Carried != (i > 0) || l.MonthCents != amount || i == 0 && l.DeltaCents != amount || i > 0 && l.DeltaCents != 0 {
					t.Fatal(i, l)
				}
			}
			t.Logf("month=%s event=%s previous=%s assessment=%s delta=%d total=%d status=%s pension=%s", month, event.EventID, event.PreviousEventID, event.AssessmentRevision, event.DeltaCents, event.MonthCents, event.Status, event.Lines[0].AllocationID)
		}
		for _, d := range []string{"event", "orphan", "cycle", "late"} {
			probe := &collectionProbe135{fault: d}
			g := collectionGuard135{contributionGuard: c.g}
			if d == "late" {
				g.onEvent = &probe.hit
				g.late = errors.Join(f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "test"), errors.New("late failure"))
			}
			got, e := call(g, in, probe)
			var fault *f.Fault
			if !probe.hit || !errors.As(e, &fault) || fault.Code != "CONTRIBUTION_VERIFICATION" || !reflect.ValueOf(got).IsZero() || d == "late" && !errors.Is(e, g.late) {
				t.Fatal("fault", d, e)
			}
		}
		login := new(collectionProbe135)
		cause401 := f.Fail(401, "AUTH_REQUIRED", "private")
		empty, loginErr := call(collectionGuard135{contributionGuard: c.g, onEvent: &login.hit, late: cause401}, in, login)
		var auth *f.Fault
		if !login.hit || !reflect.ValueOf(empty).IsZero() || !errors.Is(loginErr, cause401) || !errors.As(loginErr, &auth) || auth.Status != 401 || auth.Code != "AUTH_REQUIRED" || auth.Message == "private" {
			t.Fatal("login", loginErr)
		}
		expired := new(collectionProbe135)
		hidden, e := call(collectionGuard135{contributionGuard: c.g, onEvent: &expired.hit, late: f.Fail(403, "ACCESS_DENIED", "expired")}, in, expired)
		var unavailable *f.Fault
		if !expired.hit || !errors.As(e, &unavailable) || unavailable.Status != 404 || !reflect.ValueOf(hidden).IsZero() {
			t.Fatal("late expiry", hidden, e)
		}
		if !reflect.DeepEqual(visible(n), events) {
			t.Fatal("event history changed")
		}
		if full {
			old := c.policies["pension"]
			proposed := old.SourceValue
			rule := *old.Policy
			rule.Reference = "原政策发布勘误"
			proposed.Policy = &rule
			c.policies["pension"] = c.save("policy", proposed, old)
			revised := c.determine(v, month, assessed.Revision)
			replacement := c.collect(v, month, c.quote(v, month), last.Result)
			oldHistory := visible(2)
			if oldHistory[1].EventID != events[1].EventID {
				t.Fatal("newer event on old line")
			}
			bad := &collectionProbe135{fault: "version", wrong: revised.Revision}
			wrong, e := call(c.g, in, bad)
			if e == nil || !bad.applied || !reflect.ValueOf(wrong).IsZero() {
				t.Fatal("wrong selected revision")
			}
			for _, l := range revised.Items {
				if l.Kind == "pension" {
					target = l
					in.Revision = l.Revision
				}
			}
			latest := visible(3)[2]
			if latest.PreviousEventID != events[1].EventID || latest.AssessmentRevision != revised.Revision || latest.DeltaCents != 155000 || latest.MonthCents != 155000 || latest.Status != "valid" {
				t.Fatal(latest)
			}
			for i, line := range latest.Lines {
				if line.Kind != "injury" && line.AllocationID == start.Lines[i].AllocationID {
					t.Fatal("reused allocation")
				}
			}
			t.Logf("replacement=%s event=%s", replacement.Result, latest.EventID)
			for _, prior := range v.regs {
				if prior.Enrollment.Kind != "housing" {
					continue
				}
				proposed := prior.SourceValue
				reg := *proposed.Enrollment
				reg.Declared = new(int64(1100000))
				proposed.Enrollment = &reg
				update := c.save("enrollment", proposed, prior)
				probe := new(collectionProbe135)
				hidden, err := call(collectionGuard135{contributionGuard: c.g, denied: update.Revision}, in, probe)
				if err != nil || probe.hit || hidden.PayrollCollections != nil || len(hidden.Items) != 1 {
					t.Fatal("current registration disclosed", err)
				}
				after := visible(3)
				if after[2].EventID != latest.EventID || after[2].Status != "invalid" {
					t.Fatal("restored registration", after)
				}
				t.Logf("unassessed registration=%s old=%s", update.Revision, prior.Revision)
				changed := housingProof.SourceValue
				proof := *housingProof.Proof
				proof.EnrollmentVersion = update.Revision
				proof.Version = f.NewID()
				changed.Proof = &proof
				changedProof := c.save("proof", changed, housingProof)
				value := update.SourceValue
				reg3 := *update.Enrollment
				reg3.Declared = new(int64(1200000))
				value.Enrollment = &reg3
				third := c.save("enrollment", value, update)
				probe = new(collectionProbe135)
				hidden, err = call(collectionGuard135{contributionGuard: c.g, denied: update.Revision}, in, probe)
				if err != nil || probe.hit || hidden.PayrollCollections != nil || len(hidden.Items) != 1 {
					t.Fatal("intermediate registration disclosed", err)
				}
				lateProbe := new(collectionProbe135)
				lateDenied := false
				valueLate, lateErr := call(collectionGuard135{contributionGuard: c.g, denied: update.Revision, onEvent: &lateProbe.hit, afterRead: &lateDenied}, in, lateProbe)
				var lateFault *f.Fault
				if lateProbe.queries != [3]int{1, 1, 1} || !lateDenied || !reflect.ValueOf(valueLate).IsZero() || !errors.As(lateErr, &lateFault) || lateFault.Status != 404 {
					t.Fatal("late intermediate registration", lateErr)
				}
				restored := visible(3)
				if restored[2].EventID != latest.EventID || restored[2].Status != "invalid" {
					t.Fatal("lost history after restoring intermediate grant")
				}
				t.Logf("proof=%s intermediate=%s head=%s", changedProof.Revision, update.Revision, third.Revision)
			}

		}
	}
}
