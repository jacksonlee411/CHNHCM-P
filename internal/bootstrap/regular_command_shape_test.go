package bootstrap

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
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

func TestRegularSourceDeleteShape(test *testing.T) {
	for _, value := range []any{p.BalanceDefinitionCommand{}, t.SourceCommand{}, c.SourceCommand{}} {
		const deletion = `{"action":"delete","id":"one","expectedRevision":"two"}`
		for _, body := range []string{deletion, deletion,
			`{"action":"delete","id":"one"}`,
			`{"action":"delete","expectedRevision":"two"}`,
			`{"action":"delete","id":"one","expectedRevision":"two","from":""}`,
			`{"action":"delete","id":"one","expectedRevision":"two","authorityId":""}`,
			`{"action":"delete","id":"one","expectedRevision":"two","members":[]}`,
			`{"action":"delete","id":"one","expectedRevision":"two","policy":null}`,
		} {
			r := httptest.NewRequest("POST", "/", strings.NewReader(body))
			r.Header.Set("Content-Type", "application/json")
			out := reflect.New(reflect.TypeOf(value)).Interface()
			if _, err := decode(r, out); (err == nil) != (body == deletion) {
				test.Fatalf("%T %s: %v", value, body, err)
			}
		}
	}
}
