package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	d "chnhcm.local/chnhcm/internal/contexts/staffing/domain"
	s "chnhcm.local/chnhcm/internal/contexts/staffing/public"
)

func restoreSelection(ctx context.Context, u Unit, kind d.Kind, q s.Query, draft Draft) (s.Selection, error) {
	ent, err := u.Enterprise(ctx, false)
	if err != nil {
		return s.Selection{}, err
	}
	read, err := directoryRead(ctx, u, kind, ent.ID)
	if err != nil {
		return s.Selection{}, err
	}
	if kind != d.Grade {
		if err := queryCheck(ctx, u, kind, ent.ID, q, read.ReadFields); err != nil {
			return s.Selection{}, err
		}
		return draft.Selection, fixedScopeAccess(ctx, u, q)
	}

	grades, _, err := gradeQueryRows(ctx, u, ent.ID, q, read)
	if err != nil {
		return s.Selection{}, err
	}
	visible := make(map[string]bool, len(grades))
	for _, grade := range grades {
		visible[grade.head.ID] = true
	}
	view := draft.Selection
	view.Members = []string{}
	view.ExcludedIDs = []string{}
	for _, id := range draft.Members {
		if visible[id] {
			view.Members = append(view.Members, id)
		}
	}
	for _, id := range draft.ExcludedIDs {
		if visible[id] {
			view.ExcludedIDs = append(view.ExcludedIDs, id)
		}
	}
	view.Revision = selectionViewRevision(draft, view.Members)
	return view, nil
}

// Replacing the exclusion list edits exactly the view the user saw.
// Full views retain the stored revision used by existing clients and drafts.
func selectionViewRevision(draft Draft, members []string) string {
	if len(members) == len(draft.Members) {
		return draft.Revision
	}
	digest := sha256.Sum256([]byte(strings.Join(members, ",")))
	return draft.Revision + "." + hex.EncodeToString(digest[:])
}

// CSV uses the original selected members and checks its own authorization.
// A change of visibility alone is not an edit to the stored selection.
func exportRevisionMatches(kind d.Kind, supplied, stored string) bool {
	if supplied == stored {
		return true
	}
	base, view, ok := strings.Cut(supplied, ".")
	if kind != d.Grade || !ok || base != stored || len(view) != sha256.Size*2 {
		return false
	}
	for _, c := range view {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
