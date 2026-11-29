package postgres

import (
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// The caller supplies the complete authorized matches in stable BU identity order.
func selectionVersion(in org.ListInput, ent org.Enterprise, p access.Principal, matches []buListEntry) (string, string) {
	key := hashJSON([]any{p.InstanceID, ent.ID, in.BusinessAt, in.Q, in.Status, in.Filter})
	// Preserve the published digest encoding, including an empty field array.
	rows := make([][3]any, 0, len(matches))
	for _, m := range matches {
		names := m.readFields
		if names == nil {
			names = []string{}
		}
		rows = append(rows, [3]any{m.summary.ID, m.source, names})
	}
	return key, hashJSON([]any{p.InstanceID, ent.ID, p.ID, p.SessionID, key, rows})
}
func hashJSON(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
