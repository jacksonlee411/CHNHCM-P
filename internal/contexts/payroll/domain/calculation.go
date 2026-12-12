package domain

import (
	"math/big"
	"regexp"
	"slices"

	"chnhcm.local/chnhcm/internal/foundation"
)

type CalculationMethod string

const (
	FixedAmount       CalculationMethod = "FIXED"
	ConfirmedUnitRate CalculationMethod = "PER_UNIT"
	PercentageOfBasis CalculationMethod = "PERCENTAGE"
	BandedUnitRate    CalculationMethod = "BANDED"
	AdoptedAmount     CalculationMethod = "ADOPTED_AMOUNT"
)

type BasisScope string

const (
	FullPeriodBasis BasisScope = "FULL_PERIOD"
	CoveredBasis    BasisScope = "COVERED"
)

type RoundingStage string
type RoundingDirection string

const (
	RoundFullValue    RoundingStage = "FULL_VALUE"
	RoundCoveredValue RoundingStage = "COVERED_VALUE"

	HalfUp       RoundingDirection = "HALF_UP"
	TowardZero   RoundingDirection = "TOWARD_ZERO"
	AwayFromZero RoundingDirection = "AWAY_FROM_ZERO"
)

type Rounding struct {
	Stage     RoundingStage
	Direction RoundingDirection
	Places    int
}

type RateBand struct {
	From, Until, Rate *big.Rat
}

type BasisReference struct {
	Element string
	Scope   BasisScope
}

type CalculationRule struct {
	Element, Unit         string
	Method                CalculationMethod
	Amount, Rate, Percent *big.Rat
	Minimum, Maximum      *big.Rat
	Bands                 []RateBand
	Bases                 []BasisReference
	Months                []int
	Rounding              *Rounding
}

// CalculationBasis contains exact values for a rule instance and one of its
// attribution slices. A nil quantity represents missing confirmation.
type CalculationBasis struct {
	FullQuantity, Quantity *big.Rat
	FullAmount, PartAmount *big.Rat
	Coverage               *big.Rat
}

var calculationDecimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,8})?$`)

func ParseCalculationDecimal(value string) (*big.Rat, error) {
	if !calculationDecimal.MatchString(value) {
		return nil, calculationError("请输入有效的十进制数值")
	}
	ratio, _ := new(big.Rat).SetString(value)
	return ratio, nil
}

func calculationError(message string) error {
	return foundation.Fail(422, "M10_RULE_VALUE", message)
}

func nonnegative(value *big.Rat) bool { return value != nil && value.Sign() >= 0 }

func (rule CalculationRule) Validate() error {
	if rule.Element == "" {
		return calculationError("请选择实际工资项目")
	}
	if rule.Minimum != nil && !nonnegative(rule.Minimum) || rule.Maximum != nil && !nonnegative(rule.Maximum) ||
		rule.Minimum != nil && rule.Maximum != nil && rule.Minimum.Cmp(rule.Maximum) > 0 {
		return calculationError("工资规则的上下限无效")
	}
	var months [13]bool
	for _, month := range rule.Months {
		if month < 1 || month > 12 || months[month] {
			return calculationError("请选择不重复的有效计薪月份")
		}
		months[month] = true
	}
	if rule.Rounding != nil && !rule.Rounding.valid() {
		return calculationError("取整阶段或精度无效")
	}
	valid := false
	switch rule.Method {
	case FixedAmount:
		valid = nonnegative(rule.Amount) && rule.Rate == nil && rule.Percent == nil && len(rule.Bands) == 0 && len(rule.Bases) == 0
	case ConfirmedUnitRate:
		valid = rule.Unit != "" && nonnegative(rule.Rate) && rule.Amount == nil && rule.Percent == nil && len(rule.Bands) == 0 && len(rule.Bases) == 0
	case PercentageOfBasis:
		valid = len(rule.Bases) > 0 && nonnegative(rule.Percent) && rule.Amount == nil && rule.Rate == nil && len(rule.Bands) == 0
	case BandedUnitRate:
		valid = rule.Unit != "" && validBands(rule.Bands) && rule.Amount == nil && rule.Rate == nil && rule.Percent == nil && len(rule.Bases) == 0
	case AdoptedAmount:
		valid = rule.Amount == nil && rule.Rate == nil && rule.Percent == nil && len(rule.Bases) == 0 && len(rule.Bands) == 0 &&
			rule.Minimum == nil && rule.Maximum == nil && rule.Rounding == nil
	}
	if !valid {
		return calculationError("规则计价方式与金额、单位、基准或分档不匹配")
	}
	return nil
}

func validBands(bands []RateBand) bool {
	if len(bands) == 0 {
		return false
	}
	end := new(big.Rat)
	for i, band := range bands {
		if !nonnegative(band.From) || band.From.Cmp(end) != 0 || !nonnegative(band.Rate) {
			return false
		}
		if i == len(bands)-1 {
			return band.Until == nil
		}
		if !nonnegative(band.Until) || band.Until.Cmp(band.From) <= 0 {
			return false
		}
		end = band.Until
	}
	return false
}

func ValidateProcessingOrder(rules []CalculationRule) error {
	preceding := make(map[string]bool, len(rules))
	for _, rule := range rules {
		if err := rule.Validate(); err != nil {
			return err
		}
		if preceding[rule.Element] {
			return calculationError("同一处理列表中工资项目不能重复")
		}
		seen := make(map[string]bool, len(rule.Bases))
		for _, base := range rule.Bases {
			if !preceding[base.Element] || seen[base.Element] || base.Scope != FullPeriodBasis && base.Scope != CoveredBasis {
				return calculationError("工资基准须引用处理列表中已处理的项目")
			}
			seen[base.Element] = true
		}
		preceding[rule.Element] = true
	}
	return nil
}

func (rule CalculationRule) AppliesIn(month int) bool {
	return month >= 1 && month <= 12 && (len(rule.Months) == 0 || slices.Contains(rule.Months, month))
}

// Evaluate returns one exact slice. Covered-value rounding is applied by
// RoundCalculationSlices after the slices of this instance have been collected.
func (rule CalculationRule) Evaluate(basis CalculationBasis) (*big.Rat, error) {
	if err := rule.Validate(); err != nil {
		return nil, err
	}
	coverage := basis.Coverage
	if coverage == nil {
		coverage = big.NewRat(1, 1)
	}
	if !nonnegative(coverage) || coverage.Cmp(big.NewRat(1, 1)) > 0 {
		return nil, calculationError("期间覆盖比例无效")
	}
	var full *big.Rat
	switch rule.Method {
	case FixedAmount:
		full = new(big.Rat).Set(rule.Amount)
	case AdoptedAmount:
		if !nonnegative(basis.FullAmount) {
			return nil, calculationError("待核已采用的工资金额")
		}
		full = new(big.Rat).Set(basis.FullAmount)
	case ConfirmedUnitRate, BandedUnitRate:
		if !nonnegative(basis.FullQuantity) || !nonnegative(basis.Quantity) || basis.Quantity.Cmp(basis.FullQuantity) > 0 {
			return nil, calculationError("待核已确认的全期及分段数量")
		}
		if basis.FullQuantity.Sign() == 0 {
			return new(big.Rat), nil
		}
		coverage = new(big.Rat).Quo(basis.Quantity, basis.FullQuantity)
		rate := rule.Rate
		if rule.Method == BandedUnitRate {
			for _, band := range rule.Bands {
				if band.Until == nil || basis.FullQuantity.Cmp(band.Until) < 0 {
					rate = band.Rate
					break
				}
			}
		}
		full = new(big.Rat).Mul(rate, basis.FullQuantity)
	case PercentageOfBasis:
		factor := new(big.Rat).Quo(rule.Percent, big.NewRat(100, 1))
		if basis.PartAmount != nil {
			if !nonnegative(basis.PartAmount) {
				return nil, calculationError("分段基准金额无效")
			}
			if rule.Minimum == nil && rule.Maximum == nil && (rule.Rounding == nil || rule.Rounding.Stage == RoundCoveredValue) {
				return new(big.Rat).Mul(basis.PartAmount, factor), nil
			}
			if !nonnegative(basis.FullAmount) || basis.Coverage == nil || new(big.Rat).Mul(basis.FullAmount, coverage).Cmp(basis.PartAmount) != 0 {
				return nil, calculationError("待核可用于完整期计算的基准及覆盖")
			}
		}
		if !nonnegative(basis.FullAmount) {
			return nil, calculationError("待核实际工资基准")
		}
		// A proven zero basis is not an entitlement to a minimum.
		if basis.FullAmount.Sign() == 0 {
			return new(big.Rat), nil
		}
		full = new(big.Rat).Mul(basis.FullAmount, factor)
	}
	if rule.Minimum != nil && full.Cmp(rule.Minimum) < 0 {
		full.Set(rule.Minimum)
	}
	if rule.Maximum != nil && full.Cmp(rule.Maximum) > 0 {
		full.Set(rule.Maximum)
	}
	if rule.Rounding != nil && rule.Rounding.Stage == RoundFullValue {
		full = rule.Rounding.round(full)
	}
	return full.Mul(full, coverage), nil
}

// UnchangedPercentage returns the linear rule for allocating a proven
// whole-period value. Only use it after verifying the original basis. A
// binding limit or full-value rounding change requires the normal allocation.
func (rule CalculationRule) UnchangedPercentage(full *big.Rat) (CalculationRule, bool) {
	if rule.Method != PercentageOfBasis || !nonnegative(full) || rule.Validate() != nil {
		return rule, false
	}
	raw := new(big.Rat).Mul(full, rule.Percent)
	raw.Quo(raw, big.NewRat(100, 1))
	if rule.Minimum != nil && raw.Cmp(rule.Minimum) < 0 || rule.Maximum != nil && raw.Cmp(rule.Maximum) > 0 {
		return rule, false
	}
	if rule.Rounding != nil && rule.Rounding.Stage == RoundFullValue {
		if rule.Rounding.round(raw).Cmp(raw) != 0 {
			return rule, false
		}
		rule.Rounding = nil
	}
	rule.Minimum, rule.Maximum = nil, nil
	return rule, true
}

func (r Rounding) valid() bool {
	return (r.Stage == RoundFullValue || r.Stage == RoundCoveredValue) && r.Places >= 0 && r.Places <= 8 &&
		(r.Direction == HalfUp || r.Direction == TowardZero || r.Direction == AwayFromZero)
}

func (r Rounding) round(value *big.Rat) *big.Rat {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(r.Places)), nil)
	scaled := new(big.Int).Mul(value.Num(), scale)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(scaled, value.Denom(), remainder)
	if r.Direction == AwayFromZero && remainder.Sign() != 0 ||
		r.Direction == HalfUp && remainder.Abs(remainder).Lsh(remainder, 1).Cmp(value.Denom()) >= 0 {
		quotient.Add(quotient, big.NewInt(int64(value.Sign())))
	}
	return new(big.Rat).SetFrac(quotient, scale)
}

// RoundCalculationSlices assigns the rounded cumulative differences in the
// caller's stable original-line order for one business instance.
func RoundCalculationSlices(policy *Rounding, values []*big.Rat) ([]*big.Rat, error) {
	if policy != nil && !policy.valid() {
		return nil, calculationError("取整阶段或精度无效")
	}
	out := make([]*big.Rat, 0, len(values))
	cumulative, prior := new(big.Rat), new(big.Rat)
	for _, part := range values {
		if part == nil {
			return nil, calculationError("缺少计薪分段金额")
		}
		if policy == nil || policy.Stage != RoundCoveredValue {
			out = append(out, new(big.Rat).Set(part))
			continue
		}
		cumulative.Add(cumulative, part)
		rounded := policy.round(cumulative)
		out = append(out, new(big.Rat).Sub(rounded, prior))
		prior = rounded
	}
	return out, nil
}
