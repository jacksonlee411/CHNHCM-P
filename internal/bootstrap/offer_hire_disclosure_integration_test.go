//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

// Keys are the six operation receipts and the conversion from the hire handoff.
type offerEvidence map[string]string

func readOfferResponse(t *testing.T, b *browser, name, url string) map[string]any {
	t.Helper()
	status, body, err := b.response("GET", url, nil, "")
	if err != nil || status != 200 {
		t.Fatalf("%s 录用读取失败 HTTP %d", name, status)
	}
	return body
}

func offerAt(t *testing.T, body map[string]any, directory bool) map[string]any {
	t.Helper()
	if !directory {
		return body
	}
	rows, _ := body["offers"].([]any)
	if len(rows) != 1 {
		t.Fatal("列表应且仅应包含本人的一笔录用")
	}
	row, _ := rows[0].(map[string]any)
	return row
}

// Only the quote, its read flag and the basis text may change. Keep the
// decoded JSON so unknown fields and explicit nulls cannot disappear.
func (e offerEvidence) project(row map[string]any, detail bool) string {
	version, _ := row["version"].(string)
	quote := map[string]any{"amount": "4800.00", "currency": "CNY", "frequency": "MONTH"}
	if row["canReadQuote"] != true || !reflect.DeepEqual(row["quote"], quote) {
		return "quote 与原月薪报价不符"
	}
	if !f.ValidID(version) || e[version] == "" || row["basis"] != e[version] {
		return "basis 与所指修订不符"
	}
	delete(row, "quote")
	delete(row, "basis")
	row["canReadQuote"] = false
	if detail {
		return e.history(row, true)
	}
	return ""
}

func (e offerEvidence) history(row map[string]any, authorized bool) string {
	items, _ := row["revisions"].([]any)
	if len(items) != len(e) {
		return "revisions 数量不符"
	}
	seen := map[string]bool{}
	for _, item := range items {
		rev, _ := item.(map[string]any)
		id, _ := rev["version"].(string)
		if !f.ValidID(id) || e[id] == "" || seen[id] {
			return "revisions.version 缺失、重复或错版"
		}
		seen[id] = true
		if authorized {
			if rev["basis"] != e[id] {
				return "revisions.basis 与操作依据不符"
			}
			delete(rev, "basis")
		}
	}
	version := func(v any) string { return v.(map[string]any)["version"].(string) }
	slices.SortFunc(items, func(a, b any) int { return strings.Compare(version(a), version(b)) })
	return ""
}

// Only compare identifiers or microsecond instants on their real paths.
// DeepEqual below also requires the exact value from the authorized read.
func offerCollision(path, s string) bool {
	var ok bool
	path, ok = strings.CutPrefix(path, "offer.")
	if !ok {
		path, ok = strings.CutPrefix(path, "directory.offers[].")
		if !ok {
			return false
		}
	}
	switch path {
	case "recordedAt", "revisions[].recordedAt":
		const layout = "2006-01-02T15:04:05.000000Z"
		v, err := time.Parse(layout, s)
		return err == nil && v.Format(layout) == s
	case "id", "person", "employer", "department", "job", "position", "version", "revisions[].version",
		"employerAdoption[].entityVersion", "employerAdoption[].entityRevision", "employerAdoption[].purposeVersion",
		"employerAdoption[].declaration", "employerAdoption[].bindings[]",
		"segments[].successionSource", "segments[].handoverSource", "segments[].quotaSource", "segments[].quotaRevision",
		"segments[].recruitingCoverage", "segments[].departmentId", "segments[].jobId", "segments[].positionSource",
		"segments[].positionRevision", "segments[].replenishmentSource", "segments[].coverageSource", "segments[].policyVersion",
		"segments[].policy", "segments[].departmentSource", "segments[].departmentRevision", "segments[].jobSource",
		"segments[].jobRevision", "segments[].position":
		return f.ValidID(s)
	}
	return false
}

func (e offerEvidence) containsBasis(s string) bool {
	for _, basis := range e {
		if strings.Contains(s, basis) {
			return true
		}
	}
	return false
}

func (e offerEvidence) inspect(path string, value any) string {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if key == "quote" || key == "basis" {
				return key + " 禁止出现"
			}
			if e.containsBasis(key) || strings.Contains(key, "4800") {
				return "字段名含报价或依据"
			}
			// Only actual object fields and array steps can form an allowed path.
			if key == "" || strings.ContainsAny(key, ".[]") {
				return "录用字段路径异常"
			}
			if problem := e.inspect(path+"."+key, child); problem != "" {
				return problem
			}
		}
	case []any:
		for _, child := range v {
			if problem := e.inspect(path+"[]", child); problem != "" {
				return problem
			}
		}
	case string:
		if e.containsBasis(v) {
			return "其他字段含原依据"
		}
		if strings.Contains(v, "4800") && !offerCollision(path, v) {
			return "其他字段含报价金额"
		}
	case float64:
		if strings.Contains(strconv.FormatFloat(v, 'f', -1, 64), "4800") {
			return "数字字段含报价金额"
		}
	}
	return ""
}

func (e offerEvidence) check(got, want map[string]any, directory bool) string {
	root := "offer"
	if directory {
		root = "directory"
	} else if _, nested := got["offers"]; nested {
		return "详情误含 offers"
	}
	if problem := e.inspect(root, got); problem != "" {
		return problem
	}
	if !reflect.DeepEqual(got, want) {
		return "与获权原件按字段裁剪后的结果不符"
	}
	return ""
}

// A UUID or a fractional second can contain the amount's digits while
// the response has neither a quote nor a basis. Exercise each independently.
func TestOfferHireRestrictedQuote(t *testing.T) {
	type M = map[string]any
	const old = "01234567-89ab-4def-8000-000000000001"
	const head = "01234567-89ab-4def-8000-000000000002"
	const id = "01234567-89ab-4800-8000-000000000003"
	const stamp = "2026-12-16T04:28:46.480012Z"
	e := offerEvidence{old: "本人接受调整后的到岗日", head: "按已接受录用办理入职"}
	for _, sample := range []M{
		{"id": id}, {"recordedAt": stamp},
		{"employerAdoption": []any{M{"bindings": []any{id}}}},
		{"segments": []any{M{"positionSource": id}}},
	} {
		sample["canReadQuote"] = false
		body := M{"offers": []any{sample}}
		raw, err := json.Marshal(body)
		if err != nil || !strings.Contains(string(raw), "4800") || e.check(body, body, true) != "" {
			t.Fatal("合法原号或时刻应命中旧子串判断且通过字段核对")
		}
		if e.check(body, body, false) == "" {
			t.Fatal("详情不能借用列表字段路径")
		}
	}
	base := func() M {
		return M{"canReadQuote": false, "id": id, "version": head,
			"revisions": []any{M{"version": head, "recordedAt": stamp}, M{"version": old}}}
	}
	want := base()
	want["canReadQuote"] = true
	want["quote"] = M{"amount": "4800.00", "currency": "CNY", "frequency": "MONTH"}
	want["basis"] = e[head]
	for _, raw := range want["revisions"].([]any) {
		rev := raw.(M)
		rev["basis"] = e[rev["version"].(string)]
	}
	if problem := e.project(want, true); problem != "" {
		t.Fatal(problem)
	}
	accept := func(body M) bool {
		return e.history(body, false) == "" && e.check(body, want, false) == ""
	}
	if !accept(base()) {
		t.Fatal("合法历史对照未通过")
	}
	for i, alter := range []func(M){
		func(v M) { v["quote"] = nil },
		func(v M) { v["basis"] = "" },
		func(v M) { v["revisions"].([]any)[0].(M)["basis"] = nil },
		func(v M) { v["revisions"].([]any)[1].(M)["version"] = head },
		func(v M) { v["revisions"] = v["revisions"].([]any)[:1] },
		func(v M) { delete(v, "canReadQuote") },
		func(v M) { v["canReadQuote"] = "false" },
		func(v M) { v["canReadQuote"] = true },
		func(v M) { v["id"] = old },
		func(v M) { v["revisions"].([]any)[0].(M)["recordedAt"] = "2026-12-16T04:28:46.480013Z" },
	} {
		v := base()
		alter(v)
		if accept(v) {
			t.Fatalf("漏判受限录用反例 %d", i)
		}
	}
	// Even if the authorized response has the same misplaced value, reject it.
	for i, v := range []M{
		{"offers": []any{M{"quote": nil}}}, {"revisions": []any{M{"basis": nil}}},
		{"extra": M{"value": float64(4800)}}, {"personName": "月薪 4800.00"},
		{"personName": id}, {"recordedAt": "4800"}, {"id": "ID-4800"},
		{"actions": []any{e[old]}}, {e[head]: false}, {"4800": nil},
		{"segments[].positionSource": id}, {"": M{"id": id}},
	} {
		if e.check(v, v, false) == "" || e.check(v, v, true) == "" {
			t.Fatalf("漏判共同误投反例 %d", i)
		}
	}
	wrong := M{"offers": []any{M{}}, "id": id}
	if e.check(wrong, wrong, true) == "" {
		t.Fatal("列表外层不能借用录用原号路径")
	}
}
