package public

// AdditionalJob and AdditionalJobTarget require one exact person, employer and
// department. The caller checks an existing primary term, the same employment
// and JobOnly throughout. Neither duty grants access to an existing assignment.
const (
	AdditionalJob       = "assignment.additional.job"
	AdditionalJobTarget = "assignment.additional.target"
	AdditionalJobScope  = "additional_job"
)
