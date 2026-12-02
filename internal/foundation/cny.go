package foundation

import (
	"errors"
	"math/big"
	"regexp"
)

// CNYCents accepts a nonnegative decimal amount without rounding.
var cnyAmount = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)

func CNYCents(text string) (int64, error) {
	if !cnyAmount.MatchString(text) {
		return 0, errors.New("金额须为最多两位小数的非负人民币金额")
	}
	r, _ := new(big.Rat).SetString(text)
	r.Mul(r, big.NewRat(100, 1))
	return r.Num().Int64(), nil
}
