package application

import (
	"cmp"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	config "chnhcm.local/chnhcm/internal/contexts/configuration/public"
	"chnhcm.local/chnhcm/internal/foundation"
)

func Invalid(message string) error {
	return &foundation.Fault{Status: 422, Code: "X02_INVALID_SCOPE", Field: "scope", Message: message}
}

// Order the independent choices so reordering a selection retains its policy version.
func Normalize(scope config.Scope) (config.Scope, error) {
	scope.Choices = slices.Clone(scope.Choices)
	if scope.Mode == "ENTERPRISE" && len(scope.Choices) == 0 && len(scope.Groups) == 0 {
		return scope, nil
	}
	if scope.Mode != "SELECTED" || len(scope.Choices) == 0 {
		return scope, Invalid("请明确选择企业通用或指定适用对象")
	}
	seen := make(map[config.Choice]bool, len(scope.Choices))
	for i := range scope.Choices {
		c := &scope.Choices[i]
		c.Group = strings.TrimSpace(c.Group)
		if utf8.RuneCountInString(c.Group) > 80 || c.Exclude && c.Group != "" {
			return scope, Invalid("允许组名称最多 80 字，排除条件适用于全部组")
		}
		if !slices.Contains([]string{"legalEntity", "jobFamily", "grade", config.HRServiceArea, config.HRServiceSubarea}, c.Dimension) || !foundation.ValidID(c.ID) {
			return scope, Invalid("请选择有效的法律实体、职务系列、职级、HR管理范围或HR管理子范围")
		}
		if seen[*c] {
			return scope, Invalid("适用条件中包含重复选择")
		}
		seen[*c] = true
	}
	declared := map[string]bool{}
	for _, group := range scope.Groups {
		name := strings.TrimSpace(group)
		if declared[name] || !slices.ContainsFunc(scope.Choices, func(c config.Choice) bool { return !c.Exclude && c.Group == name }) {
			return scope, Invalid("同版允许组须具备独立名称且至少有一项适用条件")
		}
		declared[name] = true
	}
	scope.Groups = nil // The immutable members carry the canonical group names.
	slices.SortFunc(scope.Choices, func(a, b config.Choice) int {
		if n := cmp.Compare(a.Group, b.Group); n != 0 {
			return n
		}
		if n := cmp.Compare(a.Dimension, b.Dimension); n != 0 {
			return n
		}
		if n := cmp.Compare(a.ID, b.ID); n != 0 {
			return n
		}
		if a.Exclude == b.Exclude {
			return 0
		}
		if a.Exclude {
			return 1
		}
		return -1
	})
	return scope, nil
}

func Choices(p config.Policy) config.Scope {
	s := config.Scope{Mode: p.Mode}
	for _, m := range p.Members {
		s.Choices = append(s.Choices, m.Choice)
	}
	return s
}

// Project the policy onto one dimension when validating the plan's grade-rate links.
func WithinDimension(scope config.Scope, dimension, id string) bool {
	p := config.Policy{Mode: scope.Mode}
	for _, c := range scope.Choices {
		p.Members = append(p.Members, config.Member{Choice: c})
	}
	return Evaluate(p, map[string]string{dimension: id}).Status != "EXCLUDED"
}

func Matches(p config.Policy, subjects map[string]string) bool {
	return Evaluate(p, subjects).Status == "ELIGIBLE"
}

type scopeValue struct{ kind, id string }

func conditionDimension(kind string) string {
	if kind == config.HRServiceSubarea {
		return config.HRServiceArea
	}
	return kind
}

func actualValue(subjects map[string]string, dimension string) scopeValue {
	// For an assignment in a subarea, its parent is only hierarchy context.
	if dimension == config.HRServiceArea && subjects[config.HRServiceSubarea] != "" {
		return scopeValue{config.HRServiceSubarea, subjects[config.HRServiceSubarea]}
	}
	return scopeValue{dimension, subjects[dimension]}
}

// A missing fact matters only if resolving it could change the result.
func Evaluate(p config.Policy, subjects map[string]string) config.Decision {
	out := config.Decision{Status: "EXCLUDED"}
	if p.Mode == "ENTERPRISE" {
		out.Status = "ELIGIBLE"
		return out
	}
	if p.Mode != "SELECTED" || len(p.Members) == 0 {
		return out
	}
	groups := map[string]map[string][]scopeValue{}
	unknownExclusion := map[string]bool{}
	excluded := map[scopeValue]bool{}
	for _, m := range p.Members {
		dimension := conditionDimension(m.Dimension)
		value := scopeValue{m.Dimension, m.ID}
		if m.Exclude {
			excluded[value] = true
			actual := actualValue(subjects, dimension)
			switch {
			case actual == value:
				c := m.Choice
				out.Exclusion = &c
				return out
			case actual.id == "":
				unknownExclusion[dimension] = true
			}
			continue
		}
		if groups[m.Group] == nil {
			groups[m.Group] = map[string][]scopeValue{}
		}
		groups[m.Group][dimension] = append(groups[m.Group][dimension], value)
	}
	// Historic exclusion-only scopes allow all subjects except the excluded members.
	qualified := len(groups) == 0
	unresolved := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		mismatch := false
		var unknown []string
		for dimension, allowed := range groups[name] {
			value := actualValue(subjects, dimension)
			if value.id == "" {
				if !slices.ContainsFunc(allowed, func(candidate scopeValue) bool { return !excluded[candidate] }) {
					mismatch = true
					break
				}
				unknown = append(unknown, dimension)
			} else if !slices.Contains(allowed, value) {
				mismatch = true
				break
			}
		}
		if mismatch {
			continue
		}
		if len(unknown) == 0 {
			qualified = true
			out.MatchedGroups = append(out.MatchedGroups, name)
		} else {
			for _, dim := range unknown {
				unresolved[dim] = true
			}
		}
	}
	if qualified {
		unresolved = map[string]bool{}
	} else if len(unresolved) == 0 {
		return out
	}
	maps.Copy(unresolved, unknownExclusion)
	out.Missing = slices.Sorted(maps.Keys(unresolved))
	out.Status = "ELIGIBLE"
	if len(out.Missing) > 0 {
		out.Status = "NEEDS_INFO"
	}
	return out
}
