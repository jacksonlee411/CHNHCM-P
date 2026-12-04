// Package objectcatalog projects the release's project-maintained type register.
package objectcatalog

import (
	_ "embed"
	"encoding/json"
)

//go:embed register.json
var source []byte

// TestCase identifies a reproducible check in this version of the project.
type TestCase struct {
	File string `json:"file"`
	Name string `json:"name"`
}

// Object contains the release metadata readable by customer administrators.
type Object struct {
	Key              string     `json:"key"`
	Module           string     `json:"module"`
	Name             string     `json:"name"`
	Aliases          []string   `json:"aliases,omitempty"`
	Model            string     `json:"model"`
	Roles            string     `json:"roles"`
	Menu             string     `json:"menu"`
	EntrySummary     string     `json:"entrySummary"`
	Unit             string     `json:"unit"`
	Identity         string     `json:"identity"`
	Dates            string     `json:"dates"`
	Lifecycle        string     `json:"lifecycle"`
	Parent           string     `json:"parent,omitempty"`
	Contract         string     `json:"contract"`
	PageSource       string     `json:"pageSource"`
	ServerSource     string     `json:"serverSource"`
	Selection        string     `json:"selection"`
	VerifiedScope    string     `json:"verifiedScope"`
	ReviewConditions string     `json:"reviewConditions"`
	Evidence         []string   `json:"evidence"`
	TestCases        []TestCase `json:"testCases"`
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
