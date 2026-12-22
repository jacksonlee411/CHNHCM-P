package dbtx

import (
	"crypto/sha256"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestRecordedCommandCompatibility(t *testing.T) {
	const owner = "00000000-0000-4000-8000-000000000002"
	const key = "00000000-0000-4000-8000-000000000003"
	for _, v := range []struct{ domain, relation, qualified, resource string }{
		{"compensation", "raise_receipt", `"compensation"."raise_receipt"`, "raise/α"},
		{"compensation", "bonus_receipt", `"compensation"."bonus_receipt"`, "bonus"},
		{"cost", "command_receipt", `"cost"."command_receipt"`, "cost"},
		{"payment", "command_receipt", `"payment"."command_receipt"`, "result"},
		{"payroll", "settlement_receipt", `"payroll"."settlement_receipt"`, "assignments/id/confirm"},
		{"delegate", `a"b`, `"delegate"."a""b"`, "raw / "},
	} {
		t.Run(v.domain+"/"+v.relation, func(t *testing.T) {
			if got := commandLockKey(pgx.Identifier{v.domain, v.relation}, "inst", owner, key); got != v.qualified+"/inst/"+owner+"/"+key {
				t.Fatalf("changed lock %q", got)
			}
			in := struct {
				Action    string `json:"action"`
				Reference string `json:"reference"`
				Omitted   string `json:"omitted,omitempty"`
			}{Action: "credit", Reference: " 甲& "}
			want := sha256.Sum256([]byte(v.resource + `/{"action":"credit","reference":" 甲\u0026 "}`))
			got, err := CommandDigest(v.resource, in)
			if err != nil || got != want {
				t.Fatal("digest mismatch", err)
			}
			in.Reference = "甲&"
			if changed, err := CommandDigest(v.resource, in); err != nil || changed == want {
				t.Fatal("normalized original reference", err)
			}
		})
	}
	if _, err := CommandDigest("resource", make(chan int)); err == nil {
		t.Fatal("missing marshal error")
	}
}
