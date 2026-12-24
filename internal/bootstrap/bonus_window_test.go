package bootstrap

import (
	pay "chnhcm.local/chnhcm/internal/contexts/payroll/public"
	"testing"
	"time"
)

func TestBonusEvidenceWindow327(t *testing.T) {
	at := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	sec := func(n int) string { return at.Add(time.Duration(n) * time.Second).Format(time.RFC3339) }
	whole := pay.BonusWindow{At: at, Through: at.Add(4 * time.Second)}
	key := officeKey("person", "period", "month", "withholding", nil)
	d := bonusDirectory{offices: map[string][]bonusAppointment{}, appointed: map[string]bonusAppointment{}, originals: map[string][]bonusSigned{}}
	var amount int64
	for _, role := range []string{"withholding", "contribution"} {
		a := bonusAppointment{From: sec(-2), Until: sec(6), Office: pay.BonusOffice{Appointment: role}}
		d.appointed[role] = a
		d.offices[officeKey("person", "period", "month", role, nil)] = []bonusAppointment{a}
		other := "withholding"
		if role == other {
			other = "contribution"
		}
		v := bonusDecision{Original: role, Appointment: role, Role: role, Other: other, Statement: "s", Pair: "p", IssuedAt: sec(0), ExpiresAt: sec(5), AmountCents: &amount}
		d.originals["s"] = append(d.originals["s"], bonusSigned{Decision: v})
	}
	check := func(name string, window pay.BonusWindow, office, original bool) {
		t.Helper()
		_, _, e := d.Offices("person", "period", "month", nil, window)
		_, _, err := d.Decisions("s", window)
		if (e == nil) != office || (err == nil) != original {
			t.Fatal(name, e, err)
		}
	}
	check("闭区间首签", whole, true, true)
	check("到期前一微秒", pay.BonusWindow{At: at, Through: at.Add(5*time.Second - time.Microsecond)}, true, true)
	check("恰到期", pay.BonusWindow{At: at, Through: at.Add(5 * time.Second)}, true, false)
	check("倒退", pay.BonusWindow{At: at, Through: at.Add(-time.Microsecond)}, false, false)
	check("签发晚于首查", pay.BonusWindow{At: at.Add(-time.Microsecond), Through: at}, true, false)
	extra := d.appointed["withholding"]
	extra.Office.Appointment = "other"
	extra.From, extra.Until = sec(1), sec(3)
	d.offices[key] = append(d.offices[key], extra)
	check("中途短暂兼任", whole, false, true)
	d.offices[key][1].RevokedAt = sec(1)
	check("从未生效", whole, true, true)
	d.offices[key][1].RevokedAt = ""
	d.offices[key][1].Until = sec(5)
	d.offices[key][0].Until = sec(1)
	check("中途同刻换人", whole, false, true)
	d.offices[key] = []bonusAppointment{d.appointed["withholding"]}
	duplicate := d.originals["s"][0]
	duplicate.Decision.IssuedAt = sec(1)
	duplicate.RevokedAt = sec(2)
	d.originals["other"] = []bonusSigned{duplicate}
	check("无关摘要", whole, true, true)
	d.originals["s"] = append(d.originals["s"], duplicate)
	check("短时重复签发", whole, true, false)
	d.originals["s"][2].RevokedAt = sec(0)
	check("签发前作废", whole, true, true)
	d.originals["s"][1].RevokedAt = sec(4)
	check("仅参缴撤回", whole, true, false)
	d.originals["s"][1].RevokedAt = ""
	old := d.appointed["withholding"]
	old.RevokedAt = sec(2)
	d.appointed["withholding"] = old
	d.offices[key][0] = old
	check("任命提前终止", whole, false, false)
}
