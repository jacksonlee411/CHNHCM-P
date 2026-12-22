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
	"unicode"
	"unicode/utf8"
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
func testReceiver(fn *ast.FuncType) string {
	if fn.Params.NumFields() != 1 || fn.Results != nil || fn.TypeParams != nil || len(fn.Params.List[0].Names) != 1 {
		return ""
	}
	param := fn.Params.List[0]
	ptr, ok := param.Type.(*ast.StarExpr)
	if !ok {
		return ""
	}
	kind, ok := ptr.X.(*ast.SelectorExpr)
	if !ok || kind.Sel.Name != "T" {
		return ""
	}
	pkg, ok := kind.X.(*ast.Ident)
	if !ok || pkg.Name != "testing" {
		return ""
	}
	return param.Names[0].Name
}

func testCall(stmt ast.Stmt, receiver string) (string, *ast.CallExpr) {
	line, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return "", nil
	}
	call, ok := line.X.(*ast.CallExpr)
	if !ok {
		return "", nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", nil
	}
	if receiver != "" {
		base, ok := sel.X.(*ast.Ident)
		if !ok || base.Name != receiver {
			return "", nil
		}
	}
	return sel.Sel.Name, call
}

// The HTTP fixture checks its expected status. For a direct guard check the
// condition must itself exercise the permission and fail on a discrepancy.
func checksAdmission(body *ast.FuncLit) bool {
	receiver := testReceiver(body.Type)
	if receiver == "" {
		return false
	}
	checked, skip := false, false
	ast.Inspect(body.Body, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.FuncLit:
			return false
		case *ast.SelectorExpr:
			if strings.HasPrefix(x.Sel.Name, "Skip") {
				skip = true
			}
		}
		return !skip
	})
	if skip {
		return false
	}
	for _, stmt := range body.Body.List {
		if _, exit := stmt.(*ast.ReturnStmt); exit {
			break
		}
		name, call := testCall(stmt, receiver)
		if name == "Fatal" || name == "Fatalf" || name == "FailNow" {
			return false
		}
		name, call = testCall(stmt, "")
		if name == "call" && len(call.Args) == 5 {
			code, ok := call.Args[4].(*ast.BasicLit)
			if ok && code.Kind == token.INT {
				n, e := strconv.Atoi(code.Value)
				checked = checked || e == nil && n >= 200 && n < 600
			}
		}
		cond, ok := stmt.(*ast.IfStmt)
		if !ok || len(cond.Body.List) == 0 {
			continue
		}
		expr := cond.Cond
		if neg, ok := expr.(*ast.UnaryExpr); ok && neg.Op == token.NOT {
			expr = neg.X
		}
		probe, ok := expr.(*ast.CallExpr)
		if !ok || len(probe.Args) == 0 {
			continue
		}
		var target string
		switch fun := probe.Fun.(type) {
		case *ast.SelectorExpr:
			target = fun.Sel.Name
		case *ast.Ident:
			target = fun.Name
		}
		if !slices.Contains([]string{"allowed", "Allowed", "Allows", "Authorize", "CanRead", "CanWrite"}, target) {
			continue
		}
		failure, _ := testCall(cond.Body.List[0], receiver)
		checked = checked || slices.Contains([]string{"Fatal", "Fatalf", "Error", "Errorf"}, failure)
	}
	return checked
}

func admissionRoot(body *ast.BlockStmt, receiver string) bool {
	ran, skipped := false, false
	ast.Inspect(body, func(n ast.Node) bool {
		if _, nested := n.(*ast.FuncLit); nested {
			return false
		}
		if sel, ok := n.(*ast.SelectorExpr); ok && strings.HasPrefix(sel.Sel.Name, "Skip") {
			if who, ok := sel.X.(*ast.Ident); ok && who.Name == receiver {
				skipped = true
			}
		}
		return !skipped
	})
	if skipped {
		return false
	}
	for _, stmt := range body.List {
		var call *ast.CallExpr
		switch s := stmt.(type) {
		case *ast.ReturnStmt:
			return ran
		case *ast.RangeStmt:
			if list, ok := s.X.(*ast.CompositeLit); ok && len(list.Elts) > 0 && admissionRoot(s.Body, receiver) {
				ran = true
			}
		case *ast.AssignStmt:
			if len(s.Rhs) == 1 {
				call, _ = s.Rhs[0].(*ast.CallExpr)
			}
		case *ast.ExprStmt:
			call, _ = s.X.(*ast.CallExpr)
		}
		if call == nil || len(call.Args) == 0 {
			continue
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if arg, ok := call.Args[0].(*ast.Ident); ok && arg.Name == receiver && fun.Name != "print" && fun.Name != "println" {
				ran = true
			}
		case *ast.SelectorExpr:
			if base, ok := fun.X.(*ast.Ident); ok && base.Name == receiver && fun.Sel.Name == "Run" && len(call.Args) == 2 {
				if nested, ok := call.Args[1].(*ast.FuncLit); ok {
					if arg := testReceiver(nested.Type); arg != "" && (checksAdmission(nested) || admissionRoot(nested.Body, arg)) {
						ran = true
					}
				}
			} else if fun.Sel.Name == "call" && len(call.Args) == 5 {
				ran = true
			}
		}
	}
	return ran
}

func admissionCases(fn *ast.FuncDecl) map[string]bool {
	if fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") || len(fn.Body.List) == 0 {
		return nil
	}
	receiver := testReceiver(fn.Type)
	if receiver == "" {
		return nil
	}
	suffix, _ := utf8.DecodeRuneInString(strings.TrimPrefix(fn.Name.Name, "Test"))
	if unicode.IsLower(suffix) {
		return nil
	}
	// The inherited roots may be parameterized wrappers. Require a
	// direct fixture/helper invocation with the test handle or an
	// assertion on a call. Do not count logging, declarations, skipped or
	// dead branches, or a Run call without an executable body.
	if !admissionRoot(fn.Body, receiver) {
		return nil
	}
	cases := map[string]bool{}
	for _, stmt := range fn.Body.List {
		if _, exit := stmt.(*ast.ReturnStmt); exit {
			break
		}
		method, call := testCall(stmt, receiver)
		if strings.HasPrefix(method, "Skip") || method == "Fatal" || method == "Fatalf" || method == "FailNow" {
			return nil
		}
		if method != "Run" || len(call.Args) != 2 {
			continue
		}
		label, lit := call.Args[0].(*ast.BasicLit)
		body, block := call.Args[1].(*ast.FuncLit)
		if !lit || !block || label.Kind != token.STRING {
			continue
		}
		key, err := strconv.Unquote(label.Value)
		if err == nil && checksAdmission(body) {
			cases[key] = true
		}
	}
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
	inventory := make(map[string]bool, len(modules))
	for key := range modules {
		inventory[key] = true
	}
	for _, row := range strings.Split(rows, "\n") {
		if !strings.HasPrefix(row, "| M") && !strings.HasPrefix(row, "| X") {
			continue
		}
		cols := strings.Split(row, "|")
		if len(cols) != 10 {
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
		if !slices.Contains([]string{"优先", "近期", "随业务建设", "持续维护"}, cols[8]) || (cols[8] == "持续维护") != (v.Infrastructure[key] != "") {
			return fmt.Errorf("missing or invalid priority for %s", key)
		}
		seen := map[string]bool{}
		for _, dep := range strings.Split(cols[7], "、") {
			if key == "X01" && cols[7] == "无" {
				break
			}
			if dep == key || !inventory[dep] || seen[dep] {
				return fmt.Errorf("invalid dependency for %s: %s", key, dep)
			}
			seen[dep] = true
		}
		if key != "X03" && v.Infrastructure[key] == "" && !seen["X03"] {
			return fmt.Errorf("no authorization dependency for %s", key)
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
			if tests[cols[5]] == nil || v.Infrastructure[key] != "" || !live[key] && !tests[cols[5]][key+" 部分入口"] {
				return fmt.Errorf("missing integration evidence for %s", key)
			}
			if cols[3] == "已完成" && (!live[key] || len(registered[key]) != len(want) || !tests[cols[5]][key+" 全部入口及授权变化"]) {
				return fmt.Errorf("missing complete module evidence for %s", key)
			}
			for _, id := range registered[key] {
				if (cols[3] == "已完成" || !slices.Contains(existing, id+" "+cols[5])) && !tests[cols[5]][id] {
					return fmt.Errorf("missing dedicated integration case for %s", id)
				}
			}
		case "尚未接入":
			if live[key] || v.Infrastructure[key] != "" || cols[5] != "-" {
				return fmt.Errorf("unreviewed implementation for %s", key)
			}
		case "不适用":
			if v.Infrastructure[key] == "" || cols[5] != "-" {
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
	for _, tc := range [][2]string{
		{"| M02、X03 | 优先 |", "| M01、X03 | 优先 |"},
		{"| M02、X03 | 优先 |", "| M02、X88 | 优先 |"},
		{"| M02、X03 | 优先 |", "| M02 | 优先 |"},
		{"| M02、X03 | 优先 |", "| M02、X03 | 待定 |"},
		{"| TestBenefitEnrollmentPersonAccess |", "| TestPayrollSelection326 |"},
		{"| M01 | 人员与名录 | 部分完成 |", "| M01 | 人员与名录 | 已完成 |"},
	} {
		changed := strings.Replace(doc, tc[0], tc[1], 1)
		if changed == doc || validateModules(v, changed, tests) == nil {
			t.Fatal("missing matrix safeguard", tc)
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

func TestAccessAdmissionEvidence326(t *testing.T) {
	for _, tc := range []struct {
		body   string
		accept bool
	}{
		{"", false},
		{"t.Skip()", false},
		{"t.Fatal(1)", false},
		{"fmt.Println(subject); if false { t.Fatal(1) }", false},
		{"_ = other(subject); if unrelated(subject) { t.Fatal(1) }", false},
		{"return; b.call(method,path,nil,key,403)", false},
		{"if false { b.call(method,path,nil,key,403) }", false},
		{"_ = func(){ b.call(method,path,nil,key,200) }", false},
		{"b.call(method,path,nil,key,200); t.Skip()", false},
		{"b.call(method,path,nil,key,403)", true},
		{"if allowed(subject) { t.Fatal(subject) }", true},
	} {
		src := "package p; func TestEntry(t *testing.T){ t.Run(\"x\", func(t *testing.T){ " + tc.body + " }) }"
		file, err := parser.ParseFile(token.NewFileSet(), "sample.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if admissionCases(file.Decls[0].(*ast.FuncDecl))["x"] != tc.accept {
			t.Fatal(tc.body)
		}
	}
}

func TestAccessAdmissionRoot326(t *testing.T) {
	const sub = `t.Run("x",func(t *testing.T){ b.call("GET",path,nil,"",403) })`
	for _, body := range []string{"", "return", "t.Log(1)", "fmt.Println(1)", "println(t)", `t.Run("x",func(t *testing.T){})`, "if true {t.Skip()};" + sub, "t.Skip();" + sub, "return;" + sub, "_ = func(){" + sub + "}", "if false {" + sub + "}", `other.Run("x",func(t *testing.T){ b.call(method,path,nil,key,403) })`} {
		file, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package p; func TestEntry(t *testing.T){"+body+"}", 0)
		if err != nil {
			t.Fatal(err)
		}
		got := admissionCases(file.Decls[0].(*ast.FuncDecl))
		if got != nil {
			t.Fatalf("unexecuted case accepted: %s", body)
		}
	}

	file, err := parser.ParseFile(token.NewFileSet(), "sample.go", "package p; func Testexample(t *testing.T){"+sub+"}", 0)
	if err != nil {
		t.Fatal(err)
	}
	if admissionCases(file.Decls[0].(*ast.FuncDecl)) != nil {
		t.Fatal("non-test helper accepted")
	}
}
