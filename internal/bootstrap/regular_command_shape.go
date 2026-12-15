package bootstrap

import (
	"encoding/json"
	"reflect"

	c "chnhcm.local/chnhcm/internal/contexts/contribution/public"
	p "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	t "chnhcm.local/chnhcm/internal/contexts/tax/public"
)

// A deletion identifies an exact revision. It must not accept a new value,
// even if that value would decode to the Go zero value.
type regularDeletion struct {
	Action   string `json:"action"`
	ID       string `json:"id"`
	Expected string `json:"expectedRevision"`
}

func regularCommandShape(raw []byte, typ reflect.Type) reflect.Type {
	switch typ {
	case reflect.TypeFor[p.BalanceDefinitionCommand](), reflect.TypeFor[t.SourceCommand](), reflect.TypeFor[c.SourceCommand]():
		var cmd struct {
			Action string `json:"action"`
		}
		if json.Unmarshal(raw, &cmd) == nil && cmd.Action == "delete" {
			return reflect.TypeFor[regularDeletion]()
		}
	}
	return typ
}
