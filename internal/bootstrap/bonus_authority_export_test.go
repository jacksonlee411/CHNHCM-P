//go:build integration

package bootstrap

// Expose only the customer's file format to the test issuer, never a store,
// write function, trusted key or alternate validation path.
type BonusRegister327 = bonusRegister
type BonusAppointment327 = bonusAppointment
type BonusDecision327 = bonusDecision
type BonusSigned327 = bonusSigned

type BonusWithdrawal327 = bonusWithdrawal
