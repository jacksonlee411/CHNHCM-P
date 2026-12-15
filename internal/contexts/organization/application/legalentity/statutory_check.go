package legalentity

import (
	org "chnhcm.local/chnhcm/internal/contexts/organization/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// A gap is provisional until the other periods and required targets have
// been checked. Non-statutory callers retain the first detailed gap error.
type statutoryAudit struct {
	active func(string, string, f.Period) (bool, error)
	gap    bool
}

func (a *statutoryAudit) recordGap() bool {
	if a == nil {
		return false
	}
	a.gap = true
	return true
}

func (a *statutoryAudit) check(kind, target string, period f.Period) error {
	if a.active == nil {
		return invalidEvidence()
	}
	active, err := a.active(kind, target, period)
	if err != nil {
		return err
	}
	a.gap = a.gap || !active
	return nil
}

func invalidEvidence() error {
	return f.Fail(409, "M02_PURPOSE_UNAVAILABLE", "当前安排不满足办理条件")
}

// CheckStatutoryQualification returns a proven gap separately from lookup
// failures. Bindings are checked on the exact required interval, even when
// another binding has already failed eligibility.
func CheckStatutoryQualification(in org.PurposeCheck, source, version string, records []ActiveRecord, rows []org.LegalPurpose, principalOnly bool, active func(string, string, f.Period) (bool, error)) ([]org.LegalAdoption, bool, error) {
	if principalOnly && (in.BU != "" || in.Location != "") || in.Role != "withholding" && in.Role != "contribution" && !(principalOnly && in.Role == "employer") {
		return nil, false, f.Fail(400, "M02_INVALID_INPUT", "主体配置参数无效")
	}
	if !f.ValidID(source) || version == "" && len(rows) > 0 || version != "" && !f.ValidID(version) {
		return nil, false, invalidEvidence()
	}
	if !completeTimeline(records) {
		return nil, false, invalidEvidence()
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if !r.Valid() || !ValidRole(r.Role) || !f.ValidID(r.ID) || !f.ValidID(r.Revision) || seen[r.Revision] {
			return nil, false, invalidEvidence()
		}
		seen[r.Revision] = true
		switch r.Kind {
		case "declaration":
			if r.Target != "" {
				return nil, false, invalidEvidence()
			}
		case "bu", "location":
			if !f.ValidID(r.Target) || r.RequireBU || r.RequireLocation {
				return nil, false, invalidEvidence()
			}
		default:
			return nil, false, invalidEvidence()
		}
	}
	audit := &statutoryAudit{active: active}
	out, err := resolveQualification(in, source, version, records, rows, principalOnly, audit)
	if err != nil {
		return nil, false, err
	}
	if audit.gap {
		return nil, true, nil
	}
	return out, false, nil
}

func completeTimeline(records []ActiveRecord) bool {
	if len(records) == 0 {
		return false
	}
	for i, r := range records {
		if !r.Valid() || !f.ValidID(r.Revision) || i > 0 && records[i-1].Until != r.From {
			return false
		}
	}
	return records[len(records)-1].Until == ""
}

// A missing or malformed target is not evidence of inactivity.
func StatutoryTargetActive(period f.Period, records []ActiveRecord) (bool, error) {
	if !period.Valid() || !completeTimeline(records) {
		return false, invalidEvidence()
	}
	return CoverActive(period, records, "绑定目标") == nil, nil
}
