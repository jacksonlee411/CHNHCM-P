// Package domain evaluates employee and employer obligations independently
// of payroll, agency payments and the tax ledger. Money is in CNY cents.
package domain

import (
	"math"
	"time"

	f "chnhcm.local/chnhcm/internal/foundation"
)

const (
	Pension      = "pension"
	Medical      = "medical"
	Unemployment = "unemployment"
	Injury       = "injury"
	Housing      = "housing"
)

func Kinds() [5]string { return [...]string{Pension, Medical, Unemployment, Injury, Housing} }

type Policy struct {
	Kind, Region, Published string
	f.Period
	Lower, Upper             int64
	EmployeeBPS, EmployerBPS int
}

type Amounts struct{ Base, Employee, Employer int64 }

func invalid() error {
	return f.Fail(409, "CONTRIBUTION_POLICY", "请核对适用期、参缴政策和单位选值")
}

// Validate limits admission to the verified Shanghai policy options. A new
// city, rate, rounding rule or transitional interval requires its own evidence.
func (p Policy) Validate() error {
	if !p.Period.Valid() || !f.ValidDate(p.Published) || p.Region != "SH" || p.Lower <= 0 || p.Upper < p.Lower {
		return invalid()
	}
	var employee, employer int
	switch p.Kind {
	case Pension:
		employee, employer = 800, 1600
	case Medical:
		employee, employer = 200, 900
	case Unemployment:
		employee, employer = 50, 50
	case Injury:
		employee, employer = 0, 20
	case Housing:
		employee, employer = 500, 500
	default:
		return invalid()
	}
	if p.EmployeeBPS != employee || p.EmployerBPS != employer {
		return invalid()
	}
	lower, upper := int64(738400), int64(3692100)
	if p.Published >= "2025-09-18" {
		lower, upper = 746000, 3730200
	}
	if p.Kind == Housing {
		lower = 269000
	}
	if p.Lower != lower || p.Upper != upper {
		return invalid()
	}
	return nil
}

func (p Policy) Evaluate(month string, declared int64, eligibility string) (Amounts, error) {
	if err := p.Validate(); err != nil {
		return Amounts{}, err
	}
	start, err := time.Parse("2006-01", month)
	if err != nil || month < "2025-07" || month > "2025-08" || !p.Includes(month+"-01") || !p.Includes(start.AddDate(0, 1, -1).Format(time.DateOnly)) {
		return Amounts{}, invalid()
	}
	if eligibility == "exempt" {
		return Amounts{}, nil
	}
	if eligibility != "enrolled" || declared <= 0 {
		return Amounts{}, f.Fail(409, "CONTRIBUTION_ENROLLMENT", "参保资格或申报基数待核")
	}
	base := min(p.Upper, max(p.Lower, declared))
	divisor := int64(10000)
	if p.Kind == Housing {
		divisor *= 100
	}
	a, b := base*int64(p.EmployeeBPS), base*int64(p.EmployerBPS)
	if a%divisor != 0 || b%divisor != 0 {
		return Amounts{}, f.Fail(409, "CONTRIBUTION_PRECISION", "缴费额的取整规则待核")
	}
	return Amounts{base, a / 10000, b / 10000}, nil
}

type Account struct {
	Due, Payroll, Collected, Reserved int64
}
type Balance struct {
	Outstanding, Available, Excess int64
	Review                         bool
}

func (a Account) Balance() (Balance, error) {
	if min(a.Due, a.Payroll, a.Collected, a.Reserved) < 0 || a.Payroll > math.MaxInt64-a.Collected {
		return Balance{}, f.Fail(409, "CONTRIBUTION_BALANCE", "个人扣收余额待核")
	}
	net := a.Due - (a.Payroll + a.Collected)
	b := Balance{Outstanding: max(net, 0), Excess: max(-net, 0)}
	b.Review = a.Reserved > b.Outstanding
	b.Available = max(b.Outstanding-a.Reserved, 0)
	return b, nil
}

// SameSchedule checks a social insurance release as a whole; housing has
// its own release and must never be used to fill a missing social policy.
func (p Policy) SameSchedule(other Policy) bool {
	return p.Kind != Housing && other.Kind != Housing && p.Region == other.Region && p.Published == other.Published &&
		p.Lower == other.Lower && p.Upper == other.Upper && p.Period == other.Period
}
