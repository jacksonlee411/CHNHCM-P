package bootstrap

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	tax "chnhcm.local/chnhcm/internal/contexts/tax/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// The wire representation is independent of the command structs. The
// decoded value must still have exactly the domain's original digest input.
func TestRegularSourceCommandShape(t *testing.T) {
	const id = "0e89b04a-5ee7-41d9-84c0-a5fe327d9364"
	const dates = `"from":"2025-01-01","until":"2025-08-01"`
	const authority = `"authorityId":"@"`
	const setup = authority + `,"purposeVersion":"@"`
	const personal = `"scopeId":"@","personId":"@"`
	const origin = `"id":"@","expectedRevision":"@"`
	cases := []struct{ domain, kind, header, details string }{
		{"payroll", "members", `"code":"net","name":"累计","dimension":"person","currency":"CNY","stage":"net"`, `[{"member":"NET","sign":1}]`},
		{"tax", "registration", setup, `{"region":"SH","registrationNo":"T1"}`},
		{"tax", "identity", personal, `{"assignmentId":"@","registrationRevision":"@","residence":"resident","expenseMethod":"monthly","evidence":"合成身份"}`},
		{"tax", "policy", setup + `,"scopeId":"@"`, `{"region":"SH","reference":"合成","published":"2025-01-01","monthlyExpenseCents":500000,"brackets":[{"upperCents":0,"rateBps":300,"quickCents":0}]}`},
		{"tax", "deduction", personal + `,` + authority, `{"category":"none","item":"none","beneficiary":"@","proofId":"NONE","proofRevision":"1","shareBps":10000,"monthlyCents":0}`},
		{"tax", "opening", personal, `{"origin":"FIRST","noPrior":true,"months":[]}`},
		{"tax", "opening", personal, `{"origin":"TAX01","noPrior":false,"throughMonth":"2025-01","months":[{"month":"2025-01","sourceLine":"1","employed":false,"incomeCents":0,"exemptCents":0,"expensesCents":0,"specialCents":0,"additionalCents":0,"otherCents":0,"reliefCents":0,"withheldCents":0}]}`},
		{"contribution", "policy", setup, `{"region":"SH","kind":"injury","published":"2025-07-01","reference":"合成","lowerCents":738400,"upperCents":3692100,"employeeBps":0,"employerBps":20}`},
		{"contribution", "account", setup, `{"employerId":"@","employerPurposeVersion":"@","region":"SH","scheme":"housing","code":"A","name":"公积金","unitBps":500}`},
		{"contribution", "enrollment", authority, `{"accountId":"@","accountVersion":"@","personId":"@","assignmentId":"@","assignmentSource":"@","kind":"pension","eligibility":"enrolled","incomeYear":2024,"declaredCents":1000000}`},
		{"contribution", "proof", authority, `{"enrollmentId":"@","enrollmentVersion":"@","origin":"synthetic","eventId":"@","lineId":"line","sourceVersion":"V1","status":"unpaid","businessDay":"2025-07-23","amountCents":0}`},
	}
	for _, tc := range cases {
		for _, action := range []string{"create", "correct", "delete"} {
			t.Run(tc.domain+"/"+tc.kind+"/"+action, func(t *testing.T) {
				key := f.NewID()
				check := func(body string, pass bool, headers ...string) {
					t.Helper()
					body = strings.ReplaceAll(body, "@", id)
					path := "/"
					if strings.HasPrefix(body, "?") {
						path += "?requestId=" + key
						body = body[1:]
					}
					r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
					r.Header.Set("Content-Type", "application/json")
					if headers == nil {
						headers = []string{key}
					}
					for _, value := range headers {
						r.Header.Add("Idempotency-Key", value)
					}
					var value, expected any
					var err error
					switch tc.domain {
					case "tax":
						value, err = decodeTaxSource(r, tc.kind)
						expected = &tax.SourceCommand{}
					case "payroll":
						value, err = decodeBalanceDefinition(r)
						expected = &p.BalanceDefinitionCommand{}
					default:
						value, err = decodeContributionSource(r, tc.kind)
						expected = &c.SourceCommand{RequestID: key}
					}
					if (err == nil) != pass {
						t.Fatalf("decode %s: expected success=%t, got %v", body, pass, err)
					}
					if pass {
						if err = json.Unmarshal([]byte(body), expected); err != nil || !reflect.DeepEqual(value, reflect.ValueOf(expected).Elem().Interface()) {
							t.Fatal("command mapping", err)
						}
					}
				}
				body := `{"action":"` + action + `"`
				if action != "create" {
					body += "," + origin
				}
				if action != "delete" {
					body += "," + dates + "," + tc.header + `,"` + tc.kind + `":` + tc.details
				}
				body += "}"
				check(body, true)
				check("?"+body, false)
				check(body, false, key, key)
				check(body, false, key+", "+key)
				check(body, false, key, f.NewID())
				check(body, false, "")
				for _, extra := range []string{`"requestId":"@"`, `"unknown":0`, `"Action":"create"`, `"action":"create"`, `"id":"@"`, `"expectedRevision":"@"`, `"from":"2025-07-01"`, `"personId":null`} {
					check(body[:len(body)-1]+","+extra+"}", false)
				}
				if action != "create" {
					check(strings.Replace(body, `"id":"@",`, "", 1), false)
					check(strings.Replace(body, `,"expectedRevision":"@"`, "", 1), false)
				}
				if action == "delete" {
					check(body[:len(body)-1]+`,"`+tc.kind+`":`+tc.details+`}`, false)
					return
				}
				check(strings.Replace(body, `"from":"2025-01-01"`, `"from":"2025-02-30"`, 1), false)
				check(strings.Replace(body, `"until":"2025-08-01"`, `"until":"2025-1-1"`, 1), false)
				for _, field := range []string{"registrationRevision", "assignmentId", "accountVersion", "enrollmentVersion", "assignmentSource", "employerPurposeVersion", "businessDay", "published", "month", "throughMonth"} {
					prefix := `"` + field + `":"`
					if strings.Contains(body, prefix) {
						check(strings.Replace(body, prefix, prefix+"!", 1), false)
					}
				}
				for _, field := range []string{"name", "registrationNo", "reference", "lineId", "evidence", "origin", "beneficiary"} {
					prefix := `"` + field + `":"`
					if strings.Contains(body, prefix) {
						check(strings.Replace(body, prefix, prefix+`bad\u0000`, 1), false)
					}
				}
				check(strings.Replace(body, `"from"`, `"From"`, 1), false)
				check(strings.Replace(body, `"from":"2025-01-01",`, "", 1), false)
				check(strings.Replace(body, tc.details, `null`, 1), false)
				check(strings.Replace(body, tc.details, `{}`, 1), false)
				if strings.HasPrefix(tc.details, "{") {
					for _, field := range []string{`"extra":false`, `"region":null`, `"id":"@"`} {
						check(strings.Replace(body, tc.details, `{`+field+`,`+tc.details[1:], 1), false)
					}
				}
				if tc.kind == "enrollment" || tc.kind == "proof" {
					check(strings.Replace(body, `"until":"2025-08-01",`, "", 1), false)
					check(body[:len(body)-1]+`,"purposeVersion":"@"}`, false)
				}
				if tc.kind == "enrollment" {
					check(strings.Replace(body, `"incomeYear"`, `"incomeSource":"@","incomeYear"`, 1), action == "correct")
					check(strings.Replace(body, `"incomeYear"`, `"incomeSource":"","incomeYear"`, 1), false)
				}
				for _, part := range []string{`"amountCents":0`, `"monthlyCents":0`, `"employeeBps":0`, `"noPrior":false`, `"employed":false`, `"months":[]`, `"quickCents":0`, `"sign":1`} {
					if strings.Contains(body, part) {
						check(strings.Replace(body, ","+part, "", 1), false)
						check(strings.Replace(body, part, strings.Split(part, ":")[0]+":null", 1), false)
					}
				}
			})
		}
	}
}
