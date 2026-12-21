package domain

import (
	"slices"
	"strings"
)

// FieldUnion only admits a grant after its action, purpose, scope and time
// match. Required changes to one target must fit one such grant.
type FieldUnion struct {
	matched     bool
	read, write map[string]bool
}

func (u *FieldUnion) Include(read, write, required []string) {
	if !ContainsAll(write, required) {
		return
	}
	if !u.matched {
		u.read, u.write = map[string]bool{}, map[string]bool{}
		u.matched = true
	}
	for _, f := range read {
		u.read[f] = true
	}
	for _, f := range write {
		u.write[f] = true
	}
}

// Preserve old grant identifiers for receipt checks but never advertise retired fields.
func (u *FieldUnion) Result(action string) (bool, []string, []string) {
	project := func(set map[string]bool) []string {
		fields := make([]string, 0, len(set))
		for f := range set {
			if f == "englishName" || (f == "nameEn" && !strings.HasPrefix(action, "country.")) {
				continue
			}
			fields = append(fields, f)
		}
		slices.Sort(fields)
		return fields
	}
	return u.matched, project(u.read), project(u.write)
}
