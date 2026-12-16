//go:build integration

package bootstrap_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	p "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	f "chnhcm.local/chnhcm/internal/foundation"
	"chnhcm.local/chnhcm/internal/platform/dbtx"
	"github.com/jackc/pgx/v5"
)

// Change only the row projected by the test transaction. Never edit the
// immutable receipt, obligation or its items.
type receiptProjection135 struct {
	pgx.Tx
	capability                              string
	monthLookup                             bool
	headerField                             string
	scans                                   int
	action, omit, target, skip, wrong       string
	line, next, sourceRevision, sourcePrior string
	late                                    bool
	hits                                    int
	cause                                   error
}

func (tx *receiptProjection135) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if tx.action != "" && tx.hits == 0 && strings.Contains(sql, "FROM contribution.command_receipt ") {
		tx.hits++
		sql = strings.Replace(sql, "FROM contribution.command_receipt ", "FROM (SELECT instance_id,subject_id,request_id,object_id,revision,digest,$4::text AS action FROM contribution.command_receipt) receipt ", 1)
		args = append(args, tx.action)
	}
	if tx.capability != "" && strings.Contains(sql, "FROM contribution.source_record r WHERE") && args[3] == tx.capability {
		tx.scans++
		if tx.scans == 2 {
			tx.hits++
			return faultReceipt135{pgx.ErrNoRows}
		}
	}
	if tx.capability == "" && tx.late && strings.Contains(sql, "FROM contribution.source_record r WHERE") && args[3] == "" {
		tx.hits++
		return faultReceipt135{tx.cause}
	}
	row := tx.Tx.QueryRow(ctx, sql, args...)
	return receiptRow135{row, tx, sql}
}

type faultReceipt135 struct{ cause error }

func (r faultReceipt135) Scan(...any) error { return r.cause }

type receiptRow135 struct {
	pgx.Row
	owner *receiptProjection135
	sql   string
}

func (r receiptRow135) Scan(dst ...any) error {
	if err := r.Row.Scan(dst...); err != nil {
		return err
	}
	tx := r.owner
	if tx.monthLookup && strings.HasPrefix(r.sql, "SELECT b.person_id::text,to_char(b.month,'YYYY-MM')") {
		tx.hits++
		if tx.cause != nil {
			return tx.cause
		}
		*dst[1].(*string) = tx.next
	}
	if tx.headerField != "" && strings.Contains(r.sql, "FROM contribution.obligation b WHERE") && *dst[0].(*string) == tx.target {
		tx.hits++
		if tx.cause != nil {
			return tx.cause
		}
		column := map[string]int{"revision": 0, "person": 2, "assignment": 3, "month": 4, "authority": 5}[tx.headerField]
		*dst[column].(*string) = tx.next
	}
	if tx.sourceRevision != "" && strings.HasPrefix(r.sql, "SELECT action,object_id") {
		tx.hits++
		*dst[2].(*string) = tx.sourceRevision
	}
	if tx.sourcePrior != "" && strings.Contains(r.sql, "FROM contribution.source_record r WHERE") && *dst[1].(*string) == tx.target {
		tx.hits++
		*dst[2].(*string) = tx.sourcePrior
	}
	if tx.skip != "" && strings.Contains(r.sql, "FROM contribution.obligation b WHERE") && *dst[0].(*string) == tx.target {
		tx.hits++
		*dst[1].(*string) = tx.skip
	}
	if tx.wrong != "" && strings.Contains(r.sql, "FROM contribution.source_record r WHERE") && *dst[1].(*string) == tx.target {
		tx.hits++
		*dst[4].(*string) = tx.wrong
	}
	return nil
}
func (tx *receiptProjection135) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if tx.line != "" && strings.Contains(sql, "FROM contribution.obligation_line l JOIN contribution.obligation_account") && args[1] == tx.target {
		tx.hits++
		cast := "text"
		if tx.line == "l.delta_cents" {
			cast = "bigint"
		}
		sql = strings.Replace(sql, tx.line, "CASE WHEN a.kind='housing' THEN $6::"+cast+" ELSE "+tx.line+" END", 1)
		args = append(args, tx.next)
	}
	if tx.omit != "" && strings.Contains(sql, "FROM contribution.obligation_line l JOIN contribution.obligation_account") && args[1] == tx.omit {
		tx.hits++
		if tx.cause != nil {
			return nil, tx.cause
		}
		sql = strings.Replace(sql, "ORDER BY a.kind", "AND a.kind <> 'housing' ORDER BY a.kind", 1)
	}
	return tx.Tx.Query(ctx, sql, args...)
}

type receiptGuard135 struct {
	*contributionGuard
	denied string
}

func (g receiptGuard135) Decide(ctx context.Context, in a.Intent) (a.Decision, error) {
	if in.Action == g.denied {
		return a.Decision{}, nil
	}
	return g.contributionGuard.Decide(ctx, in)
}

type receiptCall135 func(context.Context, a.Guard) (any, error)

func TestContributionReceipt135(t *testing.T) {
	c := newContributionCase(t)
	c.setup(false)
	v := c.people[0]
	cmd := p.DetermineRequest{Assignment: v.main, Month: "2025-07"}
	for _, r := range v.regs {
		cmd.Enrollments = append(cmd.Enrollments, r.Revision)
	}
	second := *c.g
	second.user.ID, second.user.Login = f.NewID(), "other"
	outsider := *c.g
	outsider.user.InstanceID = f.NewID()
	operators := []a.Guard{c.g, &second, c.g}
	var commands []p.DetermineRequest
	var versions []p.ContributionView
	for i := 0; i < 3; i++ {
		if i > 0 {
			prev := c.policies["pension"]
			val := prev.SourceValue
			rule := *val.Policy
			rule.Reference = fmt.Sprintf("原件核定对照 %d", i)
			val.Policy = &rule
			c.policies["pension"] = c.save("policy", val, prev)
		}
		cmd.RequestID = f.NewID()
		var got p.ContributionView
		c.run(func(ctx context.Context) error { var e error; got, e = c.s.Determine(ctx, operators[i], cmd); return e })
		commands = append(commands, cmd)
		versions = append(versions, got)
		t.Logf("request=%s previous=%s original=%s", cmd.RequestID, cmd.Expected, got.Revision)
		cmd.Expected = got.Revision
	}
	first, middle, last := versions[0], versions[1], versions[2]
	test := func(label, key string, guard a.Guard, tx receiptProjection135, redo receiptCall135) {
		t.Helper()
		before := c.counts()
		for _, read := range []bool{true, false} {
			if read && tx.late {
				continue
			}
			t.Run(fmt.Sprintf("%s/read=%t", label, read), func(t *testing.T) {
				if label == "empty" || label == "swapped" || label == "skip" || label == "not-delete" {
					err := c.tx(func(ctx context.Context) error {
						var e error
						var out any
						if read {
							out, e = c.s.CommandReceipt(ctx, guard, key)
						} else {
							out, e = redo(ctx, guard)
						}
						if out == nil || !reflect.ValueOf(out).IsZero() {
							t.Fatal("control returned a value")
						}
						return e
					})
					var f0 *f.Fault
					if !errors.As(err, &f0) || f0.Status != 404 {
						t.Fatal("control: normal receipt must be hidden", err)
					}
				}
				stop := errors.New("rollback test projection")
				probe := tx
				var got any
				err := c.tx(func(ctx context.Context) error {
					real, e := dbtx.Require(ctx)
					if e != nil {
						return e
					}
					probe.Tx = real
					ctx = dbtx.With(ctx, &probe)
					if read {
						got, e = c.s.CommandReceipt(ctx, guard, key)
					} else {
						got, e = redo(ctx, guard)
					}
					if e == nil {
						return stop
					}
					return e
				})
				if err == stop {
					err = nil
				}
				var fault *f.Fault
				good := errors.As(err, &fault) && fault.Status == 404 && fault.Code == "CONTRIBUTION_UNAVAILABLE"
				if tx.cause != nil {
					var injected *f.Fault
					good = errors.Is(err, tx.cause)
					if errors.As(tx.cause, &injected) {
						good = good && fault != nil && fault.Code == "CONTRIBUTION_VERIFICATION" && fault.Message == "参缴依据暂时无法核实" && fault.Field == ""
					} else {
						good = good && fault == nil
					}
				}
				if tx.capability != "" {
					good = fault != nil && fault.Code == "CONTRIBUTION_VERIFICATION"
				}
				if probe.hits == 0 || !good || got == nil || !reflect.ValueOf(got).IsZero() {
					if r, ok := got.(p.Receipt); ok && r.RequestID != "" {
						data, e := json.Marshal(r)
						must(t, e)
						var opt struct{ Month string }
						must(t, json.Unmarshal(data, &opt))
						t.Logf("receipt=%s sameKey=%t revision=%s month=%q", r.RequestID, r.RequestID == key, r.Original.Revision, opt.Month)
					}
					t.Errorf("hits=%d error=%v zero=%t", probe.hits, err, got != nil && reflect.ValueOf(got).IsZero())
				}
			})
		}
		if before != c.counts() {
			t.Fatal("fault changed ledger", label)
		}
	}
	reject := func(label string, i int, denied string, probe receiptProjection135) {
		in := commands[i]
		test(label, in.RequestID, receiptGuard135{c.g, denied}, probe, func(ctx context.Context, g a.Guard) (any, error) { return c.s.Determine(ctx, g, in) })
	}
	reject("missing-capability-header", 0, "", receiptProjection135{late: true, capability: first.Items[0].EnrollmentVersion})
	reject("empty", 0, "contribution.determine", receiptProjection135{action: "assessment/"})
	reject("swapped", 2, "contribution.reassess", receiptProjection135{action: "assessment/determine"})
	reject("suffix", 2, "", receiptProjection135{action: "assessment/reassess/extra"})
	reject("missing-current", 2, "", receiptProjection135{omit: last.Revision})
	reject("missing-prior", 2, "", receiptProjection135{omit: middle.Revision})
	reject("month-lookup", 2, "", receiptProjection135{monthLookup: true})
	reject("month-other", 2, "", receiptProjection135{monthLookup: true, next: "2025-08"})
	for _, head := range []struct{ name, revision string }{{"current", last.Revision}, {"prior", middle.Revision}} {
		for _, value := range []struct{ field, next string }{
			{"month", ""}, {"month", "2025-08"}, {"person", c.people[1].person}, {"revision", first.Revision}, {"assignment", ""}, {"authority", ""},
		} {
			reject(head.name+"-"+value.field+"-"+value.next, 2, "", receiptProjection135{headerField: value.field, target: head.revision, next: value.next})
		}
	}
	monthFailure := errors.Join(pgx.ErrNoRows, errors.New("month scan failed"))
	reject("month-lookup-failure", 2, "", receiptProjection135{monthLookup: true, cause: monthFailure})
	reject("month-prior-failure", 2, "", receiptProjection135{headerField: "month", target: middle.Revision, cause: monthFailure})
	reject("month-current-mixed", 2, "", receiptProjection135{headerField: "month", target: last.Revision, cause: errors.Join(monthFailure, f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "private"))})
	c.g.blockedRevision = middle.Items[0].Revision
	reject("skip", 2, "", receiptProjection135{target: last.Revision, skip: first.Revision})
	c.g.blockedRevision = ""
	failure := errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", "synthetic"), errors.New("source failure"))
	reject("mixed", 2, "", receiptProjection135{omit: middle.Revision, cause: failure})
	reject("same-code", 2, "", receiptProjection135{omit: middle.Revision, cause: f.Fail(404, "CONTRIBUTION_UNAVAILABLE", "private")})
	reject("mixed-missing", 2, "", receiptProjection135{omit: last.Revision, cause: errors.Join(pgx.ErrNoRows, f.Fail(403, "ACCESS_DENIED", "private"))})
	c.g.blockedRevision = last.Items[0].Revision
	reject("one-revision", 2, "", receiptProjection135{line: "l.revision::text", target: last.Revision, next: first.Items[0].Revision})
	c.g.blockedRevision = ""
	reject("one-prior", 2, "", receiptProjection135{line: "coalesce(l.previous::text,'')", target: last.Revision, next: first.Items[0].Revision})
	reject("one-enrollment", 2, "", receiptProjection135{line: "e.revision::text", target: last.Revision, next: last.Items[1].EnrollmentVersion})
	reject("one-delta", 2, "", receiptProjection135{line: "l.delta_cents", target: last.Revision, next: "1"})
	c.g.injected = pgx.ErrNoRows
	for _, read := range []bool{true, false} {
		err := c.tx(func(ctx context.Context) error {
			var got any
			var err error
			if read {
				got, err = c.s.CommandReceipt(ctx, c.g, commands[2].RequestID)
			} else {
				got, err = c.s.Determine(ctx, c.g, commands[2])
			}
			if !reflect.ValueOf(got).IsZero() {
				t.Fatal("guard failure leaked a value")
			}
			return err
		})
		if !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal("lost guard cause", err)
		}
	}
	c.g.injected = nil

	for _, guard := range []a.Guard{&second, &outsider} {
		err := c.tx(func(ctx context.Context) error {
			value, err := c.s.CommandReceipt(ctx, guard, commands[0].RequestID)
			if value != (p.Receipt{}) {
				t.Fatal("foreign receipt disclosed")
			}
			return err
		})
		var fault *f.Fault
		if !errors.As(err, &fault) || fault.Status != 404 {
			t.Fatal("other subject", err)
		}
	}
	beforeRestore := c.counts()
	for i, in := range commands {
		c.run(func(ctx context.Context) error {
			r, err := c.s.CommandReceipt(ctx, operators[i], in.RequestID)
			if err != nil {
				return err
			}
			view, err := c.s.Determine(ctx, operators[i], in)
			action := "determine"
			if in.Expected != "" {
				action = "reassess"
			}
			if err == nil && (r.RequestID != in.RequestID || r.Action != action || r.Month != in.Month || r.Original.ID != in.Assignment ||
				r.Original.Revision != versions[i].Revision || view.Revision != r.Original.Revision) {
				t.Fatal("wrong restored revision")
			}
			return err
		})
	}
	if c.counts() != beforeRestore {
		t.Fatal("restoring receipt changed ledger")
	}

	// A correction adopts the exact enrollment. Its operation cannot be
	// replaced with a deletion to get around a revoked enrollment grant.
	proof := c.evidence(v, "2025-07", "pension", 80000, p.Source{})
	reject("wrong-proof", 2, "", receiptProjection135{line: "coalesce(l.proof_version::text,'')", target: last.Revision, next: proof.Revision})
	evidence := proof.SourceValue
	copyProof := *evidence.Proof
	copyProof.Version = f.NewID()
	evidence.Proof = &copyProof
	correction := p.SourceCommand{RequestID: f.NewID(), Action: "correct", ID: proof.ID, Expected: proof.Revision, SourceValue: evidence}
	var current p.Source
	redo := func(ctx context.Context, g a.Guard) (any, error) { return c.s.Maintain(ctx, g, "proof", correction) }
	c.run(func(ctx context.Context) error {
		var err error
		current, err = c.s.Maintain(ctx, c.g, "proof", correction)
		return err
	})
	test("late-mixed", correction.RequestID, c.g, receiptProjection135{late: true, cause: errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", "private"), errors.New("late"))}, redo)
	test("other-actor", correction.RequestID, c.g, receiptProjection135{wrong: f.NewID(), target: current.Revision}, redo)
	c.g.blockedRevision = copyProof.EnrollmentVersion
	test("not-delete", correction.RequestID, c.g, receiptProjection135{action: "proof/delete"}, redo)
	c.g.blockedRevision = ""
	later := c.evidence(v, "2025-07", "pension", 80000, current)
	test("same-operator", correction.RequestID, c.g, receiptProjection135{sourceRevision: later.Revision}, redo)
	deletion := p.SourceCommand{RequestID: f.NewID(), Action: "delete", Expected: later.Revision, ID: current.ID}
	var deleted p.Source
	c.run(func(ctx context.Context) error {
		var e error
		deleted, e = c.s.Maintain(ctx, c.g, "proof", deletion)
		return e
	})
	test("delete-earlier", deletion.RequestID, c.g, receiptProjection135{sourcePrior: current.Revision, target: deleted.Revision}, func(ctx context.Context, g a.Guard) (any, error) { return c.s.Maintain(ctx, g, "proof", deletion) })
	c.g.blockedRevision = copyProof.EnrollmentVersion
	before := c.counts()
	c.run(func(ctx context.Context) error {
		r, err := c.s.CommandReceipt(ctx, c.g, deletion.RequestID)
		if err != nil {
			return err
		}
		again, err := c.s.Maintain(ctx, c.g, "proof", deletion)
		if err == nil && (r.Month != "" || r.Action != "delete" || r.Original.Revision != deleted.Revision || again.Revision != deleted.Revision) {
			t.Fatal("legitimate deletion")
		}
		return err
	})
	c.g.blockedRevision = ""
	c.run(func(ctx context.Context) error {
		r, err := c.s.CommandReceipt(ctx, c.g, correction.RequestID)
		if err != nil {
			return err
		}
		got, err := c.s.Maintain(ctx, c.g, "proof", correction)
		if err == nil && (r.Month != "" || r.Original.Revision != current.Revision || got.Revision != current.Revision) {
			t.Fatal("lost original proof")
		}
		return err
	})
	if c.counts() != before {
		t.Fatal("proof history changed")
	}
	// The same UUID is available to another operator as a fresh request.
	independent := p.SourceCommand{RequestID: commands[0].RequestID, Action: "create", SourceValue: proof.SourceValue}
	fresh := *proof.Proof
	fresh.Event, fresh.Version = f.NewID(), f.NewID()
	independent.Proof = &fresh
	c.run(func(ctx context.Context) error {
		v, err := c.s.Maintain(ctx, &second, "proof", independent)
		if err != nil {
			return err
		}
		for _, guard := range []a.Guard{&second, c.g} {
			r, err := c.s.CommandReceipt(ctx, guard, independent.RequestID)
			if err != nil {
				return err
			}
			if guard == &second && (r.Month != "" || r.Original.Revision != v.Revision) || guard == c.g && (r.Month != commands[0].Month || r.Original.Revision != first.Revision) {
				t.Fatal("key collision")
			}
		}
		return nil
	})
	t.Logf("proof request=%s corrected=%s deleted=%s", correction.RequestID, current.Revision, deleted.Revision)
	t.Logf("instance=%s counts=%v", c.s.Instance, c.counts())
}
