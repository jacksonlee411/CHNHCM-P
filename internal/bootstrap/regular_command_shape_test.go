package bootstrap

import (
	"net/http/httptest"
	"strings"
	"testing"

	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
)

func TestRegularSourceCommandShape(test *testing.T) {
	for _, tc := range []struct {
		name, body string
		value      any
	}{
		{"tax", `{"action":"create","from":"2027-01-01","until":"2028-01-01","authorityId":"T","purposeVersion":"A","registration":{"region":"SH","registrationNo":"T1"}}`, &t.SourceCommand{}},
		{"balance", `{"action":"create","from":"1900-01-01","name":"工资累计","code":"net","currency":"CNY","stage":"net","dimension":"person","members":[{"member":"GROSS","sign":1}]}`, &p.BalanceDefinitionCommand{}},
	} {
		test.Run(tc.name, func(test *testing.T) {
			check := func(body string, ok bool) {
				test.Helper()
				r := httptest.NewRequest("POST", "/", strings.NewReader(body))
				r.Header.Set("Content-Type", "application/json")
				if _, err := decode(r, tc.value); (err == nil) != ok {
					test.Fatalf("decode %s: %v", body, err)
				}
			}
			check(tc.body, true)
			for _, bad := range []string{
				strings.Replace(tc.body, `"from"`, `"From"`, 1),
				strings.Replace(tc.body, `"from"`, `"recordedAt"`, 1),
				strings.Replace(tc.body, `"action"`, `"revision":"x","action"`, 1),
				strings.Replace(tc.body, `"action":"create",`, "", 1),
				strings.Replace(tc.body, `"from"`, `"from":"2027-01-01","from"`, 1),
			} {
				check(bad, false)
			}
		})
	}
}
