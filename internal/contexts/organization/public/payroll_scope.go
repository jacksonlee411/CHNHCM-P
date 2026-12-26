package public

import "context"

// PayrollQualifications scopes locked legal-purpose facts to the group
// payroll transaction. Guard validation and comparison with any existing
// adoption still run at each use. No organization writes in this scope.
type PayrollQualifications interface {
	PayrollQualificationReads(context.Context) context.Context
}
