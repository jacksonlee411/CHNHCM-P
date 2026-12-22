package bootstrap_test

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type moduleInventory struct {
	Contexts []struct {
		Modules []string
		Slices  []struct {
			Module, Capability, State string
		}
	}
	Infrastructure map[string]string
}

// A subtest is evidence for one exact action or capability. An arbitrary
// existing Test function, a comment or an empty subtest is insufficient.
func admissionCases(fn *ast.FuncDecl) map[string]bool {
	cases := map[string]bool{}
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
		return nil
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		method, ok := call.Fun.(*ast.SelectorExpr)
		label, lit := call.Args[0].(*ast.BasicLit)
		body, block := call.Args[1].(*ast.FuncLit)
		if !ok || method.Sel.Name != "Run" || !lit || !block {
			return true
		}
		key, err := strconv.Unquote(label.Value)
		if err != nil {
			return true
		}
		ast.Inspect(body.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if m, ok := c.Fun.(*ast.SelectorExpr); ok {
					switch m.Sel.Name {
					case "Fatal", "Fatalf", "Error", "Errorf", "call":
						cases[key] = true
					}
				}
			}
			return true
		})
		return true
	})
	return cases
}

type entryTests map[string]map[string]bool

func validateModules(v moduleInventory, table string, tests entryTests) error {
	frozen, err := os.ReadFile("testdata/access-modules-326.txt")
	if err != nil {
		return err
	}
	existing := strings.Split(string(frozen), "\n")
	registered := map[string][]string{}
	_, rows, ok := strings.Cut(table, "### 12.1 全模块覆盖矩阵")
	if !ok {
		return fmt.Errorf("missing access coverage")
	}
	modules := map[string][]string{}
	live := map[string]bool{}
	for k := range v.Infrastructure {
		modules[k] = nil
	}
	for _, c := range v.Contexts {
		for _, m := range c.Modules {
			modules[m] = nil
		}
		for _, s := range c.Slices {
			if !slices.Contains(c.Modules, s.Module) {
				return fmt.Errorf("wrong module %s", s.Module)
			}
			modules[s.Module] = append(modules[s.Module], s.Capability)
			if s.State != "planned" {
				live[s.Module] = true
				registered[s.Module] = append(registered[s.Module], s.Module+" "+s.State+" "+s.Capability)
			}
		}
	}
	for _, row := range strings.Split(rows, "\n") {
		if !strings.HasPrefix(row, "| M") && !strings.HasPrefix(row, "| X") {
			continue
		}
		cols := strings.Split(row, "|")
		if len(cols) != 8 {
			return fmt.Errorf("bad row %s", row)
		}
		for i := range cols {
			cols[i] = strings.TrimSpace(cols[i])
		}
		key := cols[1]
		want, known := modules[key]
		if !known || cols[2] == "" || cols[6] == "" {
			return fmt.Errorf("unregistered or repeated module %s", key)
		}
		delete(modules, key)
		if len(want) == 0 {
			want = []string{"无登记条目"}
		}
		if cols[4] != strings.Join(want, "、") {
			return fmt.Errorf("stale capability inventory for %s", key)
		}
		switch cols[3] {
		case "部分完成", "已完成":
			if tests[cols[5]] == nil || v.Infrastructure[key] != "" {
				return fmt.Errorf("missing integration evidence for %s", key)
			}
			for _, id := range registered[key] {
				if !slices.Contains(existing, id+" "+cols[5]) && !tests[cols[5]][id] {
					return fmt.Errorf("missing dedicated integration case for %s", id)
				}
			}
		case "尚未接入":
			if live[key] || v.Infrastructure[key] != "" {
				return fmt.Errorf("unreviewed implementation for %s", key)
			}
		case "不适用":
			if v.Infrastructure[key] == "" {
				return fmt.Errorf("business module excluded %s", key)
			}
		default:
			return fmt.Errorf("unknown coverage %s", key)
		}
	}
	if len(modules) > 0 {
		return fmt.Errorf("missing modules %v", modules)
	}
	return nil
}
func TestAccessModuleAdmission(t *testing.T) {
	read := func(name string) []byte {
		v, e := os.ReadFile("../../docs/" + name)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	var v moduleInventory
	if e := json.Unmarshal(read("architecture/contexts.json"), &v); e != nil {
		t.Fatal(e)
	}
	doc := string(read("specs/x03/032-cross-module-responsibility-scope-matrix.md"))
	files, err := filepath.Glob("*_integration_test.go")
	if err != nil {
		t.Fatal(err)
	}
	tests := entryTests{}
	for _, file := range files {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(b), "\n") {
			if !strings.HasPrefix(line, "func Test") {
				continue
			}
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "func "), "(")
			if !strings.Contains(doc, "| "+name+" |") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), file, b, 0)
			if err != nil {
				t.Fatal(err)
			}
			if obj := tree.Scope.Lookup(name); obj != nil {
				if fn, ok := obj.Decl.(*ast.FuncDecl); ok {
					tests[name] = admissionCases(fn)
				}
			}
		}
	}
	if e := validateModules(v, doc, tests); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(doc, "| M04 |", "| M22 |", 1), strings.Replace(doc, "| TestPayrollSelection326 |", "| TestNeverRegistered |", 1), strings.Replace(doc, "| 适用税务评估与承诺 |", "| 未映射 |", 1)} {
		if validateModules(v, bad, tests) == nil {
			t.Fatal("unregistered business access accepted")
		}
	}
	// Copying the old evidence into a correctly updated coverage row
	// must still fail when a new slice starts handling business data.
	var extra moduleInventory
	if err := json.Unmarshal([]byte(`{"contexts":[{"modules":["M01"],"slices":[{"module":"M01","capability":"new-approval","state":"verified_slice"}]}]}`), &extra); err != nil {
		t.Fatal(err)
	}
	added := v
	added.Contexts = slices.Clone(v.Contexts)
	added.Contexts[0].Slices = append(slices.Clone(v.Contexts[0].Slices), extra.Contexts[0].Slices...)
	updated := strings.Replace(doc, "person-address-types |", "person-address-types、new-approval |", 1)
	if err := validateModules(added, updated, tests); err == nil || !strings.Contains(err.Error(), "dedicated") {
		t.Fatal("unrelated evidence accepted", err)
	}
	tests["TestPersonnelDirectoryRetentionBoundary"]["M01 verified_slice new-approval"] = true
	if err := validateModules(added, updated, tests); err != nil {
		t.Fatal(err)
	}
	v.Contexts[0].Modules = append(v.Contexts[0].Modules, "M99")
	if validateModules(v, doc, tests) == nil {
		t.Fatal("unregistered module accepted")
	}
}
