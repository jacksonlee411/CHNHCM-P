package postgres

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payment/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func TestCommandReceiptExactOriginal(t *testing.T) {
	key, result, req := f.NewID(), f.NewID(), f.NewID()
	first, second := f.NewID(), f.NewID()
	original := p.Attempt{ID: req, Result: result, Channel: "LOCAL_TEST", Status: "PREPARED"}
	for _, id := range []string{first, second} {
		original.Lines = append(original.Lines, p.Line{ID: id, Payee: p.Payee{Assignment: f.NewID(), Payer: f.NewID(), Cents: 100}})
	}
	obs := func(kind string) p.Observation {
		return p.Observation{ID: f.NewID(), Kind: kind, RecordedAt: "2025-08-25T01:02:03Z"}
	}
	// Independent pre-extraction encoding and resource binding.
	apply := func(v p.Attempt, replies []reply, resource string, in p.Command, status int) {
		t.Helper()
		body, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(append([]byte(resource+"/"), body...))
		got, err := matchReceipt(key, sum[:], v, replies)
		if status == 200 {
			want := p.CommandReceipt{Command: key, Result: result, Request: req, Line: in.Line}
			if got != want || err != nil {
				t.Fatalf("wrong %s receipt %+v: %v", in.Action, got, err)
			}
			return
		}
		var fault *f.Fault
		if got != (p.CommandReceipt{}) || !errors.As(err, &fault) || fault.Status != status {
			t.Fatalf("failed %s lookup %+v: %v", in.Action, got, err)
		}
	}
	apply(original, nil, result, p.Command{Action: "prepare"}, 200)
	apply(original, nil, result, p.Command{Action: "prepare", Request: req}, 404)
	apply(original, nil, f.NewID(), p.Command{Action: "prepare"}, 404)
	unknown := p.Command{Action: "unknown", Request: req}
	query := p.Command{Action: "query", Request: req}
	original.History = []p.Observation{obs("unknown")}
	original.Status = "UNKNOWN"
	apply(original, nil, result, unknown, 200)
	apply(original, nil, result, query, 503)
	r := reply{kind: "accepted", reference: " 银行 A "}
	accepted := p.Command{Action: "accepted", Request: req, Reference: r.reference}
	apply(original, []reply{r}, result, accepted, 200)
	accepted.Reference = "银行 A"
	apply(original, []reply{r}, result, accepted, 404)
	for _, amount := range []struct {
		text  string
		cents int64
	}{{"1", 100}, {"1.0", 100}, {"1.00", 100}, {"0.1", 10}, {"0.10", 10}} {
		cash := reply{"credit", second, " same ", amount.cents}
		replies := []reply{r, cash}
		credit := p.Command{Action: "credit", Request: req, Line: second, Reference: cash.reference, Amount: amount.text}
		apply(original, replies, result, credit, 200)
		credit.Line = first
		apply(original, replies, result, credit, 404)
		credit.Line = second
		after := original
		after.History = []p.Observation{obs("query")}
		apply(after, replies, result, credit, 503)
		apply(after, replies, result, unknown, 503)
		row := obs("credit")
		row.Line, row.Cents, row.Reference = second, cash.cents, cash.reference
		after.Lines = slices.Clone(original.Lines)
		after.Lines[1].Credited = cash.cents
		after.Status = "PARTIAL"
		after.History = append(after.History, row)
		apply(after, replies, result, credit, 200)
		apply(after, replies, result, query, 200)
		apply(after, nil, result, credit, 503)
		rev := obs("reversal")
		rev.Line, rev.Cents, rev.ReversalEvent, rev.Reference = second, 1, "cancel", row.Reference
		after.History = []p.Observation{row, rev}
		after.Status = "REVIEW"
		apply(after, replies, result, query, 503)
		after.History = append(after.History, obs("query"))
		apply(after, replies, result, query, 200)
		recovery := obs("return")
		recovery.Line, recovery.Cents, recovery.Result, recovery.Reference = second, 1, f.NewID(), "return"
		after.History = []p.Observation{row, recovery}
		after.Status = "PARTIAL"
		after.Lines[1].Returned = 1
		apply(after, replies, result, credit, 200)
		apply(after, replies, result, p.Command{Action: "prepare"}, 200)
		for _, path := range []string{result, recovery.Result} {
			apply(after, replies, path, p.Command{Action: "return", Request: req, Line: second, Reference: "return", Amount: "0.01"}, 404)
		}
	}
}

func TestCreditOriginalTextBounds(t *testing.T) {
	for n, want := range map[int64][]string{0: nil, -1: nil, 1: {"0.01"}, 10: {"0.10", "0.1"}, 100: {"1.00", "1.0", "1"}, 99999999999999: {"999999999999.99"}, 100000000000000: nil} {
		if got := amountTexts(n); !slices.Equal(got, want) {
			t.Fatal(n, got)
		}
	}
}
