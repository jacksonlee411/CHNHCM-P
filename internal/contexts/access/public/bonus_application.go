package public

import "context"

const (
	BonusApplicationRead     = "bonus.application.read"
	BonusApplicationDraft    = "bonus.application.draft"
	BonusApplicationWithdraw = "bonus.application.withdraw"
	BonusApplicationAccept   = "bonus.application.accept"
)

func IsBonusApplicationAction(action string) bool {
	switch action {
	case BonusApplicationRead, BonusApplicationDraft, BonusApplicationWithdraw, BonusApplicationAccept:
		return true
	}
	return false
}

// BonusApplicationPlans contains the two original adoptions of the cycle's
// plan, resolved by M09 in the business transaction, never from request data.
type BonusApplicationPlans struct {
	Qualification, Target PaySourceFact
}

// BonusApplicationAccess checks the enterprise duties and adopted plan fields.
// M09 must still verify the originals, including actual dates, performance,
// assignment history, current eligibility where needed and business state.
// Receipt lookup uses Read; resubmission uses the original action.
func BonusApplicationAccess(ctx context.Context, guard Guard, action string, plans BonusApplicationPlans) (bool, error) {
	d, err := guard.Decide(ctx, Intent{Kind: "bonus-application", Action: action,
		EnterpriseID: plans.Qualification.EnterpriseID, BonusApplication: &plans, PermissionOnly: true})
	return err == nil && d.Allowed, err
}
