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
	action, omit, target, skip, wrong string
	hits                              int
	cause                             error
}

func (tx *receiptProjection135) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	if tx.action != "" && strings.Contains(sql, "FROM contribution.command_receipt ") {
		tx.hits++
		sql = strings.Replace(sql, "FROM contribution.command_receipt ", "FROM (SELECT instance_id,subject_id,request_id,object_id,revision,digest,$4::text AS action FROM contribution.command_receipt) receipt ", 1)
		args = append(args, tx.action)
	}
	row := tx.Tx.QueryRow(ctx, sql, args...)
	return receiptRow135{row, tx, sql}
}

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
		c.run(func(ctx context.Context) error { var e error; got, e = c.s.Determine(ctx, c.g, cmd); return e })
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
					good = errors.Is(err, tx.cause)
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
	reject("empty", 0, "contribution.determine", receiptProjection135{action: "assessment/"})
	reject("swapped", 2, "contribution.reassess", receiptProjection135{action: "assessment/determine"})
	reject("suffix", 2, "", receiptProjection135{action: "assessment/reassess/extra"})
	reject("missing-current", 2, "", receiptProjection135{omit: last.Revision})
	reject("missing-prior", 2, "", receiptProjection135{omit: middle.Revision})
	c.g.blockedRevision = middle.Items[0].Revision
	reject("skip", 2, "", receiptProjection135{target: last.Revision, skip: first.Revision})
	c.g.blockedRevision = ""
	failure := errors.Join(f.Fail(409, "CONTRIBUTION_CHANGED", "synthetic"), errors.New("source failure"))
	reject("mixed", 2, "", receiptProjection135{omit: middle.Revision, cause: failure})
	for i, in := range commands {
		c.run(func(ctx context.Context) error {
			r, err := c.s.CommandReceipt(ctx, c.g, in.RequestID)
			if err != nil {
				return err
			}
			view, err := c.s.Determine(ctx, c.g, in)
			if err == nil && (r.Original.Revision != versions[i].Revision || view.Revision != r.Original.Revision) {
				t.Fatal("wrong restored revision")
			}
			return err
		})
	}

	// A correction adopts the exact enrollment. Its operation cannot be
	// replaced with a deletion to get around a revoked enrollment grant.
	proof := c.evidence(v, "2025-07", "pension", 80000, p.Source{})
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
	test("other-actor", correction.RequestID, c.g, receiptProjection135{wrong: f.NewID(), target: current.Revision}, redo)
	c.g.blockedRevision = copyProof.EnrollmentVersion
	test("not-delete", correction.RequestID, c.g, receiptProjection135{action: "proof/delete"}, redo)
	c.g.blockedRevision = ""
	deletion := p.SourceCommand{RequestID: f.NewID(), Action: "delete", Expected: current.Revision, ID: current.ID}
	var deleted p.Source
	c.run(func(ctx context.Context) error {
		var e error
		deleted, e = c.s.Maintain(ctx, c.g, "proof", deletion)
		return e
	})
	c.g.blockedRevision = copyProof.EnrollmentVersion
	before := c.counts()
	c.run(func(ctx context.Context) error {
		r, err := c.s.CommandReceipt(ctx, c.g, deletion.RequestID)
		if err != nil {
			return err
		}
		again, err := c.s.Maintain(ctx, c.g, "proof", deletion)
		if err == nil && (r.Action != "delete" || r.Original.Revision != deleted.Revision || again.Revision != deleted.Revision) {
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
		if err == nil && (r.Original.Revision != current.Revision || got.Revision != current.Revision) {
			t.Fatal("lost original proof")
		}
		return err
	})
	if c.counts() != before {
		t.Fatal("proof history changed")
	}
	t.Logf("proof request=%s corrected=%s deleted=%s", correction.RequestID, current.Revision, deleted.Revision)
	t.Logf("instance=%s counts=%v", c.s.Instance, c.counts())
}
