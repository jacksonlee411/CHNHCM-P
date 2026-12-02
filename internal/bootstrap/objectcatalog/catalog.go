// Package objectcatalog projects the release's project-maintained type register.
package objectcatalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed register.json
var source []byte

// Object contains only fields intended for customer administrators.
type Object struct {
	Key      string `json:"key"`
	Module   string `json:"module"`
	Name     string `json:"name"`
	Model    string `json:"model"`
	Menu     string `json:"menu"`
	Unit     string `json:"unit"`
	Identity string `json:"identity"`
	Dates    string `json:"dates"`
	Parent   string `json:"parent,omitempty"`
}

type registration struct {
	Object
	State string `json:"state"`
	Entry string `json:"entry"`
}

var register struct {
	Entries map[string]string
	Objects []registration
}

func init() {
	if err := json.Unmarshal(source, &register); err != nil {
		panic(err)
	}
}

func Published() []Object {
	objects := []Object{}
	for _, row := range register.Objects {
		if row.State == "delivered" {
			objects = append(objects, row.Object)
		}
	}
	return objects
}

func Lookup(key string) (object Object, entry, path string, found bool) {
	for _, row := range register.Objects {
		if row.Key == key && row.State == "delivered" {
			return row.Object, row.Entry, register.Entries[row.Entry], true
		}
	}
	return
}
