//go:build integration

package bootstrap_test

import (
	"encoding/json"
	"slices"
	"testing"

	a "chnhcm.local/chnhcm/internal/contexts/access/public"
	f "chnhcm.local/chnhcm/internal/foundation"
)

// X03 must resolve the actual M02 declarations before M11 and M12 have
// anything to offer. Never replace the runtime target resolver in this test.
func TestStatutoryPrincipal327(t *testing.T) {
	const day = "2025-07-01"
	const path = "/api/v1/access/scope-candidates"
	h := legalSetup206(t)
	m := newQueryManager(h.f, h.f.instance)
	type decl struct{ entity, path, role, id string }
	save := func(d decl, until string) {
		t.Helper()
		current := h.b.call("GET", d.path, nil, "", 200)
		r := planBody{"id": d.id, "role": d.role, "kind": "declaration", "basis": "合成主体用途", "from": day}
		if until != "" {
			r["until"] = until
		}
		h.b.call("POST", d.path, planBody{"expectedVersion": current["version"], "row": r}, f.NewID(), 200)
	}
	create := func(code string, roles ...string) decl {
		id := h.create(code, "CN", "legal_person")["id"].(string)
		d := decl{entity: id, path: legal206Path + "/" + id + "/purposes"}
		for _, role := range roles {
			d.role, d.id = role, f.NewID()
			save(d, "")
		}
		return d
	}
	employer := create("DIR327E", "employer")
	withholding := create("DIR327T", "withholding")
	sponsor := create("DIR327S", "contribution")
	both := create("DIR327B", "withholding", "contribution")
	empty := func() {
		t.Helper()
		if m.scalar("SELECT count(*) FROM tax.withholding_scope") != 0 || m.scalar("SELECT count(*) FROM contribution.agency_account") != 0 {
			t.Fatal("主体首授不应创建扣缴或参缴账户")
		}
	}
	empty()
	for _, tc := range []struct {
		kind, action, field string
		valid, other        decl
	}{
		{"tax_principal", "tax.setup.read", "taxSetup", withholding, sponsor},
		{"contribution_principal", "contribution.setup.read", "contributionSetup", sponsor, withholding},
	} {
		query := func(at string, want ...string) {
			t.Helper()
			q := a.ScopeSearch{Dimension: tc.kind, StatutoryAt: a.OptionalText(at), Search: "DIR327", Page: 1}
			m.clerk.call("POST", path, q, "", 403)
			v := m.root.call("POST", path, q, "", 200)
			var page a.ScopePage
			b, err := json.Marshal(v)
			must(t, err)
			must(t, json.Unmarshal(b, &page))
			var got []string
			for _, r := range page.Rows {
				if r.Name != "合成法律实体 "+r.Code {
					t.Fatal("主体名称不符", r)
				}
				got = append(got, r.ID)
			}
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || page.Total != len(got) {
				t.Fatal(tc.kind, at, got, page.Total, want)
			}
		}
		query("2025-06-30")
		query(day, tc.valid.entity, both.entity)
		role := func(id string) a.ManagementCommand {
			return firstRole(a.Definition{TargetKind: tc.kind, TargetID: id, StatutoryAt: day}, tc.action, tc.field, "")
		}
		m.cmd(m.root, role(employer.entity), 403)
		m.cmd(m.root, role(tc.other.entity), 403)
		m.cmd(m.clerk, role(tc.valid.entity), 403)
		actual := m.cmd(m.root, role(tc.valid.entity), 200)["target"].(string)
		var scope, fields string
		for _, d := range viewMgmt(t, m.root, "roles?object="+actual).Versions {
			if d.ID == actual {
				scope, fields = d.Scope, d.Fields
			}
		}
		if scope == "" || fields == "" {
			t.Fatal("未返回首授所选职责范围")
		}
		reuse := func() a.ManagementCommand {
			return a.ManagementCommand{Operation: "role.add", Version: &a.Definition{Kind: "role", Name: "引用现有主体" + tc.kind, Scope: scope, Fields: fields, EffectiveOn: "1900-01-01", Actions: []string{tc.action}}}
		}
		m.cmd(m.root, reuse(), 200)
		issue := a.ManagementCommand{Operation: "grant.issue", Request: f.NewID(), Subject: m.account, Role: actual, ConfigID: actual, Source: "duty"}
		m.cmd(m.clerk, issue, 403)
		grant := m.cmd(m.root, issue, 200)["target"].(string)
		if m.root.call("GET", "/api/v1/access/submissions/"+issue.Request, nil, "", 200)["target"] != grant {
			t.Fatal("原授权查回不符")
		}
		m.revoke(grant)
		if m.cmd(m.root, issue, 200)["target"] != grant || m.scalar("SELECT count(*) FROM access.grant_revision WHERE grant_id=$1", grant) != 2 {
			t.Fatal("重送原授权不能恢复已撤销的权利")
		}
		// The candidate was valid when selected. Backdate the declaration
		// boundary before an independent repeat grant and role publication.
		d := tc.valid
		current := h.b.call("GET", d.path, nil, "", 200)
		edit := planBody{"id": d.id, "role": d.role, "kind": "declaration", "basis": "修订适用日起点", "from": "2025-07-02"}
		body := planBody{"expectedVersion": current["version"], "row": edit}
		h.b.call("POST", d.path, body, f.NewID(), 409)
		for _, r := range current["rows"].([]any) {
			original := r.(planBody)
			if original["id"] == d.id {
				edit["revision"] = original["revision"]
			}
		}
		h.b.call("POST", d.path, body, f.NewID(), 200)
		query(day, both.entity)
		query("2025-07-02", tc.valid.entity, both.entity)
		before := []int{m.scalar("SELECT count(*) FROM access.grant_revision"), m.scalar("SELECT count(*) FROM access.policy_version")}
		m.cmd(m.root, role(tc.valid.entity), 403)
		m.cmd(m.root, reuse(), 403)
		issue.Request = f.NewID()
		m.cmd(m.root, issue, 403)
		if before[0] != m.scalar("SELECT count(*) FROM access.grant_revision") || before[1] != m.scalar("SELECT count(*) FROM access.policy_version") {
			t.Fatal("主体用途变更后创建了新授权或职责")
		}
		empty()
		t.Log(tc.kind, "无账户两项候选，同主体双用途，非根拒绝，首授撤权重送，改期拒绝新发布、引用和授予", grant)
	}
}
