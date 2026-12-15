//go:build integration

package bootstrap_test

import (
	"testing"

	"chnhcm.local/chnhcm/db/migrations"
	"chnhcm.local/chnhcm/internal/bootstrap"
)

func TestRegularKeysAdmission(t *testing.T) {
	h := freshWithSchema(t, "2020-01-01", true)
	must(t, bootstrap.CheckCurrentStorage(h.ctx, h.admin))
	for _, tc := range []struct{ name, table, original, changed, restore string }{
		{"payment_reference", "payment.local_credit_line", "local_credit_line_pkey", "PRIMARY KEY(instance_id,event_id,reference)", "PRIMARY KEY(instance_id,reference)"},
		{"payment_missing_key", "payment.reversal_observation", "reversal_observation_instance_id_observation_id_key", "", "UNIQUE(instance_id,observation_id)"},
		{"payment_foreign_target", "payment.local_credit", "local_credit_instance_id_attempt_id_fkey", "FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.observation", "FOREIGN KEY(instance_id,attempt_id) REFERENCES payment.attempt"},
		{"tax_wrong_subject", "tax.command_receipt", "command_receipt_pkey", "PRIMARY KEY(instance_id,original_id,request_id)", "PRIMARY KEY(instance_id,subject_id,request_id)"},
		{"tax_missing_payment", "tax.ledger_entry", "ledger_entry_instance_id_payment_event_key", "", "UNIQUE(instance_id,payment_event)"},
		{"tax_foreign_target", "tax.payment_use", "payment_use_instance_id_recognition_id_fkey", "FOREIGN KEY(instance_id,recognition_id) REFERENCES tax.promise(instance_id,id)", "FOREIGN KEY(instance_id,recognition_id) REFERENCES tax.ledger_entry(instance_id,id)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change := "ALTER TABLE " + tc.table + " DROP CONSTRAINT " + tc.original
			restore := "ALTER TABLE " + tc.table + " ADD CONSTRAINT " + tc.original + " " + tc.restore
			if tc.changed != "" {
				change += ", ADD CONSTRAINT test_wrong_key " + tc.changed
				restore = "ALTER TABLE " + tc.table + " DROP CONSTRAINT test_wrong_key; " + restore
			}
			h.exec(change)
			defer h.exec(restore)
			if bootstrap.CheckCurrentStorage(h.ctx, h.admin) == nil {
				t.Error("changed keys admitted")
			}
			if bootstrap.Migrate(h.ctx, h.admin, migrations.Files) == nil {
				t.Error("changed keys accepted on reentry")
			}
		})
		must(t, bootstrap.CheckCurrentStorage(h.ctx, h.admin))
	}
}
