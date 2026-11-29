package api_test

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"testing"

	"chnhcm.local/chnhcm/internal/foundation"
	"go.yaml.in/yaml/v3"
)

func TestAwardSubmissionKeyContract(t *testing.T) {
	type reference struct {
		Ref string `yaml:"$ref"`
	}
	type parameter struct {
		In, Name string
		Required bool
		Schema   reference
	}
	type operation struct{ Parameters []parameter }
	var spec struct {
		Paths      map[string]struct{ Get, Post operation }
		Components struct{ Schemas map[string]yaml.Node }
	}
	raw, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	const schemaName = "AwardSubmissionId"
	const schemaRef = "#/components/schemas/" + schemaName
	const receiptPath = "/api/v1/compensation/award-receipts/{submissionId}"
	for _, route := range []struct {
		op       operation
		in, name string
	}{
		{spec.Paths["/api/v1/compensation/assignments/{assignmentId}/base-pay"].Post, "header", "Idempotency-Key"},
		{spec.Paths[receiptPath].Get, "path", "submissionId"},
		{spec.Paths[receiptPath+"/resolve"].Post, "path", "submissionId"},
	} {
		if !slices.ContainsFunc(route.op.Parameters, func(p parameter) bool {
			return p.In == route.in && p.Name == route.name && p.Required && p.Schema.Ref == schemaRef
		}) {
			t.Fatalf("%s %s must require %s", route.in, route.name, schemaName)
		}
	}
	for _, result := range []string{"AwardReceipt", "AwardResolution"} {
		var body struct {
			Properties map[string]reference
			Required   []string
		}
		node := spec.Components.Schemas[result]
		if err := node.Decode(&body); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(body.Required, "submissionId") || body.Properties["submissionId"].Ref != schemaRef {
			t.Fatalf("%s must return submissionId as %s", result, schemaName)
		}
	}
	schema := spec.Components.Schemas[schemaName]
	var key struct {
		Type, Format, Pattern string
		MaxLength             int `yaml:"maxLength"`
	}
	if err := schema.Decode(&key); err != nil {
		t.Fatal(err)
	}
	if key.Type != "string" || key.Format != "uuid" || key.Pattern == "" || key.MaxLength != 36 {
		t.Fatal("confirmAward must declare a required canonical UUID submission key")
	}
	pattern := regexp.MustCompile(key.Pattern)
	check := func(id string, want bool) {
		t.Helper()
		declared := len(id) <= key.MaxLength && pattern.MatchString(id)
		if actual := foundation.ValidID(id); declared != want || actual != want {
			t.Errorf("key %q: OpenAPI %t, Go %t, want %t", id, declared, actual, want)
		}
	}
	for _, version := range "12345" {
		for _, variant := range "89ab" {
			check(fmt.Sprintf("12345678-abcd-%c123-%c123-123456789abc", version, variant), true)
		}
	}
	for _, id := range []string{
		"pay-001", "", "00000000-0000-0000-0000-000000000000",
		"12345678abcd41238123123456789abc",
		"12345678-ABCD-4123-8123-123456789abc",
		"12345678-abcd-7123-8123-123456789abc",
		"12345678-abcd-4123-c123-123456789abc",
		"12345678-abcd-4123-8123-123456789abc\n",
	} {
		check(id, false)
	}
}
