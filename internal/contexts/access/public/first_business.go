package public

// DirectHire and DirectHireHistory are exclusively for the job-only direct
// first hire. The caller resolves the business source and binds its Guard.
// Capability checks may omit targets. A decision on a command or original
// always requires the same person, employer and department in one grant.
const (
	DirectHire        = "hire.direct"
	DirectHireHistory = "hire.direct.history"
	DirectHireScope   = "direct_hire"
	RegisterPerson    = "registration.register"
	CheckHireIdentity = "hire.check"
)
