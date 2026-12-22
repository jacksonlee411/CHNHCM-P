package bootstrap

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

func regularCommandKey(r *http.Request) (string, error) {
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		return "", badLocation()
	}
	return regularRequestKey(r)
}

func regularRequestKey(r *http.Request) (string, error) {
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !f.ValidID(keys[0]) {
		return "", badLocation()
	}
	return keys[0], nil
}

func invalidRegularCommand() error {
	return f.Fail(400, "REGULAR_COMMAND", "请核对办理动作、原号和完整输入")
}

// Keep the shared decoder's media, size, UTF-8 and duplicate-key checks.
// Validate presence on the wire, before Go can merge omitted and zero values.
func regularInput(r *http.Request, required, optional string) (map[string]any, []byte, error) {
	if _, err := regularCommandKey(r); err != nil {
		return nil, nil, err
	}
	var input map[string]any
	raw, err := decode(r, &input)
	if err != nil {
		return nil, nil, err
	}
	action, _ := input["action"].(string)
	switch action {
	case "create":
	case "correct":
		required += " id expectedRevision"
	case "delete":
		required, optional = "id expectedRevision", ""
	default:
		return nil, nil, invalidRegularCommand()
	}
	required = "action " + required
	if err = commandShape(raw, strings.Fields(required+" "+optional), strings.Fields(required)); err != nil {
		return nil, nil, err
	}
	if !completeInput(input) {
		return nil, nil, invalidRegularCommand()
	}
	return input, raw, nil
}

func completeInput(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(v) != "" && !strings.ContainsRune(v, 0)
	case []any:
		for _, item := range v {
			if !completeInput(item) {
				return false
			}
		}
	case map[string]any:
		for key, item := range v {
			value, _ := item.(string)
			switch key {
			case "id", "expectedRevision", "authorityId", "scopeId", "personId", "purposeVersion",
				"registrationRevision", "assignmentId", "revision", "employerPurposeVersion", "employerId",
				"accountId", "accountVersion", "assignmentSource", "enrollmentId", "enrollmentVersion":
				if !f.ValidID(value) {
					return false
				}
			case "from", "until", "published", "businessDay":
				if !f.ValidDate(value) {
					return false
				}
			case "month", "throughMonth":
				if !f.ValidDate(value + "-01") {
					return false
				}
			}
			if !completeInput(item) {
				return false
			}
		}
	}
	return true
}

// All required fields in the selected category are mandatory, including
// numeric and boolean pointers. Disallow case-folding at every level.
func categoryShape(value any, typ reflect.Type) bool {
	switch typ.Kind() {
	case reflect.Pointer:
		return categoryShape(value, typ.Elem())
	case reflect.Slice:
		items, ok := value.([]any)
		if !ok {
			return false
		}
		for _, item := range items {
			if !categoryShape(item, typ.Elem()) {
				return false
			}
		}
	case reflect.Struct:
		obj, ok := value.(map[string]any)
		if !ok {
			return false
		}
		count := 0
		for _, field := range protocolFields(typ) {
			parts := strings.Split(field.Tag.Get("json"), ",")
			name := parts[0]
			if name == "-" || name == "" {
				continue
			}
			item, present := obj[name]
			if !present {
				if !slices.Contains(parts, "omitempty") {
					return false
				}
				continue
			}
			if !categoryShape(item, field.Type) {
				return false
			}
			count++
		}
		return count == len(obj)
	}
	return true
}

type contributionSourceInput struct {
	Action         string             `json:"action"`
	ID             string             `json:"id,omitempty"`
	Expected       string             `json:"expectedRevision,omitempty"`
	Authority      string             `json:"authorityId,omitempty"`
	PurposeVersion string             `json:"purposeVersion,omitempty"`
	From           string             `json:"from,omitempty"`
	Until          string             `json:"until,omitempty"`
	Policy         *c.PolicyInput     `json:"policy,omitempty"`
	Account        *c.AccountInput    `json:"account,omitempty"`
	Enrollment     *c.EnrollmentInput `json:"enrollment,omitempty"`
	Proof          *c.ProofInput      `json:"proof,omitempty"`
}

func decodeContributionSource(r *http.Request, kind string) (c.SourceCommand, error) {
	var zero c.SourceCommand
	required, optional := "authorityId from "+kind, "until"
	switch kind {
	case "policy", "account":
		required += " purposeVersion"
	case "enrollment", "proof":
		required += " until"
		optional = ""
	default:
		return zero, badLocation()
	}
	input, raw, err := regularInput(r, required, optional)
	if err != nil {
		return zero, err
	}
	var v contributionSourceInput
	if json.Unmarshal(raw, &v) != nil {
		return zero, invalidRegularCommand()
	}
	if v.Action != "delete" {
		if !categoryShape(input[kind], reflect.TypeOf(map[string]any{"policy": v.Policy, "account": v.Account, "enrollment": v.Enrollment, "proof": v.Proof}[kind])) {
			return zero, invalidRegularCommand()
		}
		if v.Enrollment != nil && v.Enrollment.IncomeSource != "" && (v.Action == "create" || !f.ValidID(v.Enrollment.IncomeSource)) {
			return zero, invalidRegularCommand()
		}
	}
	return c.SourceCommand{RequestID: r.Header.Get("Idempotency-Key"), Action: v.Action, ID: v.ID, Expected: v.Expected, SourceValue: c.SourceValue{
		Authority: v.Authority, PurposeVersion: v.PurposeVersion, Period: f.Period{From: v.From, Until: v.Until},
		Policy: v.Policy, Account: v.Account, Enrollment: v.Enrollment, Proof: v.Proof,
	}}, nil
}

func decodeTaxSource(r *http.Request, kind string) (t.SourceCommand, error) {
	var zero t.SourceCommand
	required, optional := "from "+kind, "until"
	switch kind {
	case "registration", "policy":
		required += " authorityId purposeVersion"
		optional += " scopeId"
	case "identity", "deduction", "opening":
		required += " scopeId personId"
		optional += " authorityId"
	default:
		return zero, badLocation()
	}
	input, raw, err := regularInput(r, required, optional)
	if err != nil {
		return zero, err
	}
	var v t.SourceCommand
	if json.Unmarshal(raw, &v) != nil {
		return zero, invalidRegularCommand()
	}
	if v.Action != "delete" {
		selected := map[string]any{"policy": v.Policy, "registration": v.Registration, "identity": v.Identity, "deduction": v.Deduction, "opening": v.Opening}
		if !categoryShape(input[kind], reflect.TypeOf(selected[kind])) {
			return zero, invalidRegularCommand()
		}
		if o := v.Opening; o != nil && (o.NoPrior && (o.Through != "" || len(o.Months) != 0) || !o.NoPrior && (o.Through == "" || len(o.Months) == 0)) {
			return zero, invalidRegularCommand()
		}
	}
	return v, nil
}

func decodeBalanceDefinition(r *http.Request) (p.BalanceDefinitionCommand, error) {
	var zero p.BalanceDefinitionCommand
	input, raw, err := regularInput(r, "from code name dimension currency stage members", "until")
	if err != nil {
		return zero, err
	}
	var v p.BalanceDefinitionCommand
	if json.Unmarshal(raw, &v) != nil || v.Action != "delete" && (len(v.Members) == 0 || !categoryShape(input["members"], reflect.TypeOf(v.Members))) {
		return zero, invalidRegularCommand()
	}
	return v, nil
}

func badLocation() error {
	return f.Fail(400, "STATUTORY_LOCATION", "请核对办理原件和所选期间")
}
