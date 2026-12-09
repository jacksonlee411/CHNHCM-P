package domain

import (
	"cmp"
	"slices"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

type HRManagementRow struct {
	f.Period
	LastDay  string
	RecordID string
	Revision string
	Name     string
	Active   bool
}

type HRManagementChange struct {
	Action, RecordID, Revision, Name, Day string
}

func HRManagementConflict() error {
	return f.Fail(409, "HR_CATALOG_CONFLICT", "目录记录已变化，请刷新后重新办理")
}
func HRManagementInvalid(message string) error { return f.Fail(422, "HR_CATALOG_INVALID", message) }

func catalogName(value string) (string, error) {
	name, err := f.NormalizeName(value, true)
	if err != nil {
		return "", &f.Fault{Status: 400, Code: "M02_INVALID_INPUT", Field: "name", Message: err.Error()}
	}
	return name, nil
}

func HRManagementAt(rows []HRManagementRow, day string) (HRManagementRow, bool) {
	for _, row := range rows {
		if row.Includes(day) {
			return row, true
		}
	}
	return HRManagementRow{}, false
}

// ChangeHRManagement returns an independent next timeline and the exact changed
// revision. On deletion the latter identifies the row in the previous publication.
func ChangeHRManagement(old []HRManagementRow, cmd HRManagementChange) ([]HRManagementRow, HRManagementRow, error) {
	var changed HRManagementRow
	rows := slices.Clone(old)
	i := slices.IndexFunc(rows, func(r HRManagementRow) bool { return r.RecordID == cmd.RecordID })
	day := cmd.Day
	if cmd.Action != "delete" && !f.ValidDate(day) {
		return nil, changed, HRManagementInvalid("请填写有效的生效日期")
	}
	switch cmd.Action {
	case "create", "add", "deactivate", "reactivate":
		if cmd.RecordID != "" || cmd.Revision != "" {
			return nil, changed, HRManagementInvalid("新增记录不能沿用已有记录号")
		}
		if len(rows) == 0 && cmd.Action != "create" || len(rows) > 0 && cmd.Action == "create" {
			return nil, changed, HRManagementConflict()
		}
		current, ok := HRManagementAt(old, day)
		active := true
		name := cmd.Name
		if cmd.Action != "create" {
			if !ok {
				return nil, changed, HRManagementInvalid("所选日期尚无有效依据")
			}
			active = current.Active
			if cmd.Action == "deactivate" || cmd.Action == "reactivate" {
				if name != "" {
					return nil, changed, HRManagementInvalid("启停沿用所选日期的名称")
				}
				active = cmd.Action == "reactivate"
				if active == current.Active {
					return nil, changed, HRManagementInvalid("所选日期已是该状态")
				}
				name = current.Name
			}
		}
		normalized, err := catalogName(name)
		if err != nil {
			return nil, changed, err
		}
		if cmd.Action == "add" && sameName(normalized, current.Name) {
			return nil, changed, HRManagementInvalid("名称没有变化")
		}
		changed = HRManagementRow{Period: f.Period{From: day}, RecordID: f.NewID(), Revision: f.NewID(), Name: normalized, Active: active}
		rows = append(rows, changed)
	case "correct", "delete":
		if i < 0 || cmd.Revision != rows[i].Revision {
			return nil, changed, HRManagementConflict()
		}
		changed = rows[i]
		if cmd.Action == "delete" {
			if cmd.Day != "" || cmd.Name != "" {
				return nil, changed, HRManagementInvalid("删除记录只需选定原记录")
			}
			rows = slices.Delete(rows, i, i+1)
		} else {
			name, err := catalogName(cmd.Name)
			if err != nil {
				return nil, changed, err
			}
			if day == changed.From && sameName(name, changed.Name) {
				return nil, changed, HRManagementInvalid("请修改名称或生效日期")
			}
			changed.From = day
			changed.Name = name
			changed.Revision = f.NewID()
			rows[i] = changed
		}
	default:
		return nil, changed, HRManagementInvalid("不支持该目录动作")
	}
	slices.SortFunc(rows, func(a, b HRManagementRow) int { return cmp.Compare(a.From, b.From) })
	for i := range rows {
		rows[i].Until = ""
		rows[i].LastDay = ""
		if i+1 < len(rows) {
			next := rows[i+1].From
			if next == rows[i].From {
				return nil, changed, HRManagementInvalid("同一目录项在该日已有生效记录")
			}
			rows[i].Until = next
			t, _ := time.Parse(time.DateOnly, next)
			rows[i].LastDay = t.AddDate(0, 0, -1).Format(time.DateOnly)
		}
	}
	return rows, changed, nil
}

func HRManagementLost(old, next []HRManagementRow) []f.Period {
	var boundaries []string
	for _, r := range next {
		boundaries = append(boundaries, r.From)
	}
	var lost []f.Period
	for _, r := range old {
		if !r.Active {
			continue
		}
		for _, part := range r.Period.Split(boundaries) {
			now, ok := HRManagementAt(next, part.From)
			if !ok || !now.Active {
				lost = append(lost, part)
			}
		}
	}
	return lost
}
