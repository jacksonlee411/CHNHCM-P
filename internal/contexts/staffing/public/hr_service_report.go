package public

import "context"

// HRServiceReportTerm identifies one real term effective on the report day.
// BU is the assignment's own adoption. The founding action and its revision
// locate that adoption, including when BU is blank. Source locates the dated
// placement publication used to establish that the term was active.
type HRServiceReportTerm struct {
	Person, Employer, Employment, Assignment string
	Department, Grade                        string
	BU, Source, Action, Revision             string
}

// HRServiceReportPopulation is internal to an authorized X06 report. The
// caller applies the report action, scope and field permissions before counting
// or disclosing any row. All pages and HRServiceAt calls share one snapshot.
type HRServiceReportPopulation interface {
	// afterAssignment is the last returned assignment ID, or empty on page one.
	// limit is 1..200. A page shorter than limit is the final page.
	HRServiceReportTerms(ctx context.Context, businessAt, afterAssignment string, limit int) ([]HRServiceReportTerm, error)
}

// HRServiceReportLookup resolves the same real term on a second date, for
// example today's ordinary scope before inspecting an older report. A past or
// future term outside its effective interval is explicitly absent. Storage
// failures are returned separately. Department and grade are dated facts.
type HRServiceReportLookup interface {
	HRServiceReportTermAt(ctx context.Context, assignment, businessAt string) (term HRServiceReportTerm, active bool, err error)
}
