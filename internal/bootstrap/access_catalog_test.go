package bootstrap_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	app "chnhcm.local/chnhcm/internal/contexts/access/application"
	access "chnhcm.local/chnhcm/internal/contexts/access/public"
)

// Check the published contract against the compiled (including dynamically
// generated) catalog. This inventory never participates in runtime decisions.
func TestAccessCatalogContract(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	contract := read("docs/specs/x03/032-cross-module-responsibility-scope-matrix.md")
	api := read("api/openapi.yaml")
	catalog := app.ManagementCatalog()
	if err := checkCatalogContract(contract, api, catalog); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ name, old, next string }{
		{"missing mapping", "`department.export`", ""},
		{"dangling rule", "#x03-br-034) | 企业内", "#x03-br-099) | 企业内"},
		{"missing test", "TestPayrollTwoCalendarTrial225", "TestMissingPayrollCase"},
		{"missing call", "`requireTerm`", "`missingCall`"},
		{"missing payroll authorization", "`requirePeriodRun`", "`assignmentRights`"},
		{"missing additional target", "| `assignment.additional.target` | `assignmentSecondaryOptions`", "| `assignment.additional.target` | `EmploymentMissing`"},
		{"missing additional call", "调用 `requireSecondaryTarget`", "调用 `additionalUnknown`"},
		{"missing rule", `id="x03-br-036"`, `id="removed"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := strings.Replace(contract, test.old, test.next, 1)
			if changed == contract || checkCatalogContract(changed, api, catalog) == nil {
				t.Fatal("missing contract coverage was not detected")
			}
		})
	}
	extra := access.CatalogAction{Key: "unregistered.read", Name: "新增", Menu: "新增", API: "readAssignmentInfo"}
	registered := strings.Replace(contract, "`department.export`", "`department.export` `unregistered.read`", 1)
	if err := checkCatalogContract(registered, api, append(slices.Clone(catalog), extra)); err == nil || !strings.Contains(err.Error(), "unregistered.read") {
		t.Fatal("registered action without a call and tests was accepted", err)
	}
	for _, line := range strings.Split(contract, "\n") {
		if strings.HasPrefix(line, "| `employment.read` | `readAssignmentInfo`") {
			copied := strings.Replace(registered, line, line+"\n"+strings.Replace(line, "`employment.read`", "`unregistered.read`", 1), 1)
			if err := checkCatalogContract(copied, api, append(slices.Clone(catalog), extra)); err == nil || !strings.Contains(err.Error(), "dedicated") {
				t.Fatal("copied call and test accepted", err)
			}
		}
	}
	if checkCatalogContract(contract, api, append(catalog, extra)) == nil {
		t.Fatal("new action missing from contract")
	}
}

var inlineCode = regexp.MustCompile("`([^`]+)`")

func checkCatalogContract(doc, api string, catalog []access.CatalogAction) error {
	for n := 25; n <= 36; n++ {
		if strings.Count(doc, fmt.Sprintf(`<a id="x03-br-%03d"></a>`, n)) != 1 {
			return fmt.Errorf("missing or repeated X03-BR-%03d", n)
		}
	}
	_, section, ok := strings.Cut(doc, `<a id="authorization-admission"></a>`)
	if !ok {
		return fmt.Errorf("no admission table")
	}
	rules, examples, ok := strings.Cut(section, "### 11.1 ")
	examples, _, _ = strings.Cut(examples, "\n## 12 ")
	if !ok {
		return fmt.Errorf("no acceptance table")
	}
	byKey := map[string]access.CatalogAction{}
	for _, entry := range catalog {
		if _, found := byKey[entry.Key]; found || entry.Menu == "" || entry.Name == "" || entry.API == "" {
			return fmt.Errorf("duplicate or incomplete %q", entry.Key)
		}
		byKey[entry.Key] = entry
	}
	registered := map[string]bool{}
	rule := regexp.MustCompile(`^\[X03-BR-(0[23][0-9])\]\(#x03-br-(0[23][0-9])\)$`)
	for _, line := range strings.Split(rules, "\n") {
		if !strings.HasPrefix(line, "| ") || !strings.Contains(line, "`") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) != 6 || strings.TrimSpace(cells[1]) == "" || strings.TrimSpace(cells[3]) == "" {
			return fmt.Errorf("missing purpose or scope: %s", line)
		}
		m := rule.FindStringSubmatch(strings.TrimSpace(cells[2]))
		if len(m) != 3 || m[1] != m[2] || m[1] < "025" || m[1] > "036" {
			return fmt.Errorf("invalid rule: %s", cells[2])
		}
		for _, key := range inlineCode.FindAllStringSubmatch(cells[4], -1) {
			if _, found := byKey[key[1]]; !found || registered[key[1]] {
				return fmt.Errorf("unrecognized or repeated action: %s", key[1])
			}
			registered[key[1]] = true
		}
	}
	for _, entry := range catalog {
		if !registered[entry.Key] {
			return fmt.Errorf("missing rule for %s", entry.Key)
		}
	}
	needed := map[string]string{"bu.reference.read": "referenceAuthorization", "employment.read": "requireTerm", "basepay.read": "BasePayRights", "payroll.run": "requirePeriodRun"}
	// Freeze the previous catalog by identity, never by a mutable count.
	old, err := os.ReadFile("testdata/access-catalog-213.txt")
	if err != nil {
		return err
	}
	prior := strings.Fields(string(old))
	for key := range byKey {
		if !slices.Contains(prior, key) {
			needed[key] = ""
		}
	}
	for _, line := range strings.Split(examples, "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		values := inlineCode.FindAllStringSubmatch(line, -1)
		if len(values) != 7 {
			return fmt.Errorf("incomplete acceptance row: %s", line)
		}
		call, expected := needed[values[0][1]]
		if !expected || call != "" && call != values[4][1] {
			return fmt.Errorf("unexpected acceptance row: %s", line)
		}
		key, op := values[0][1], values[1][1]
		delete(needed, key)
		additional := key == access.AdditionalJob || key == access.AdditionalJobTarget
		if additional {
			entry, method, guard := "addSecondaryAssignment", "AddSecondary", "secondaryAccess"
			if key == access.AdditionalJobTarget {
				entry, method, guard = "assignmentSecondaryOptions", "SecondaryOptions", "requireSecondaryTarget"
			}
			if op != entry || values[2][1] != "staffing/infra/postgres/secondary.go" || values[3][1] != method || values[4][1] != guard ||
				values[5][1] != "additional_job_integration_test.go" || values[6][1] != "TestAdditionalJobFromFirstHire" ||
				!hasAuthorizationCall("../contexts/access/infra/postgres/employment.go", "EmploymentAllowed", "additionalAllowed") ||
				!hasAuthorizationCall("additional_job_access_integration_test.go", "TestAdditionalJobAccess139", "") {
				return fmt.Errorf("missing staffing command, access decision or test for %s", key)
			}
		}
		if !slices.ContainsFunc(strings.Split(byKey[key].API, ","), func(s string) bool { return strings.TrimSpace(s) == op }) ||
			!strings.Contains(api, "operationId: "+op+"\n") {
			return fmt.Errorf("unregistered operation %s for %s", op, key)
		}
		if call == "" && !additional && (!usesCatalogKey(filepath.Join("../contexts", values[2][1]), values[3][1], values[4][1], key) || !hasActionTest(values[5][1], values[6][1], key)) {
			return fmt.Errorf("missing dedicated call and test for %s", key)
		}
		if !hasAuthorizationCall(filepath.Join("../contexts", values[2][1]), values[3][1], values[4][1]) ||
			!strings.HasSuffix(values[5][1], "_integration_test.go") || !strings.HasPrefix(values[6][1], "Test") ||
			!hasAuthorizationCall(values[5][1], values[6][1], "") {
			return fmt.Errorf("missing call or test for %s", key)
		}
	}
	if len(needed) > 0 {
		return fmt.Errorf("missing entry points %v", needed)
	}
	return nil
}

// Look at call expressions in the specified Go function, not comments or strings.
func hasAuthorizationCall(path, name, called string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Body == nil {
			continue
		}
		if called == "" {
			return fn.Recv == nil && len(fn.Body.List) > 0
		}
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if found {
				return false
			}
			if c, ok := n.(*ast.CallExpr); ok {
				switch target := c.Fun.(type) {
				case *ast.Ident:
					found = target.Name == called
				case *ast.SelectorExpr:
					found = target.Sel.Name == called
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}

// For new public entries the caller must pass the registered operation
// key to the guard. The catalog and an unrelated existing API can never
// establish the link on their own.
func usesCatalogKey(path, name, guard, key string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name || fn.Body == nil {
			continue
		}
		found := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var call string
			switch callee := c.Fun.(type) {
			case *ast.SelectorExpr:
				call = callee.Sel.Name
			case *ast.Ident:
				call = callee.Name
			}
			if call != guard {
				return true
			}
			for _, arg := range c.Args {
				if lit, ok := arg.(*ast.BasicLit); ok && lit.Value == strconv.Quote(key) {
					found = true
				}
			}
			return !found
		})
		if found {
			return true
		}
	}
	return false
}
func hasActionTest(path, name, key string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return admissionCases(fn)[key]
		}
	}
	return false
}
