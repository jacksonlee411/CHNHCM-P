package postgres

import (
	"encoding/hex"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/compensation/public"
)

func TestLegacyAwardSubmissionDigest(t *testing.T) {
	amount, reason := "5000", " 月薪核定 "
	cmd := c.ConfirmAward{Action: "FIRST", EffectiveDate: "2027-02-15", Amount: &amount, Reason: &reason}
	digest, err := validateAward("10000000-0000-4000-8000-000000000001", &cmd)
	// This is the digest of the original payment command before offer adoption.
	if err != nil || hex.EncodeToString(digest) != "74c3077da934e188b33d0a01c09fc54b6ca6f821c260a3f051a62c9b503e9e9d" {
		t.Fatalf("旧定薪命令摘要发生变化：%x，%v", digest, err)
	}
}
