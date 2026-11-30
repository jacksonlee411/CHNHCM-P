package api_test

import (
	"os"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestEnglishNameIsLimitedToCountry(t *testing.T) {
	var spec struct {
		Paths      yaml.Node
		Components struct{ Schemas map[string]yaml.Node }
	}
	raw, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	var owners []string
	var verify func(string, *yaml.Node)
	verify = func(owner string, node *yaml.Node) {
		if node.Kind == yaml.ScalarNode {
			switch node.Value {
			case "nameEn":
				owners = append(owners, owner)
			case "englishName", "-nameEn", "beforeNameEn", "afterNameEn":
				t.Errorf("%s still exposes %s", owner, node.Value)
			}
		}
		for _, child := range node.Content {
			verify(owner, child)
		}
	}
	verify("paths", &spec.Paths)
	for name, schema := range spec.Components.Schemas {
		verify(name, &schema)
	}
	slices.Sort(owners)
	if !slices.Equal(owners, []string{"CountryChangesInput", "CountryRecord", "CountrySummary"}) {
		t.Fatalf("schemas exposing an English name: %v", owners)
	}
}
