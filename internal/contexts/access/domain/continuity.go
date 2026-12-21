package domain

import (
	"slices"
	"time"
)

// RetainUse binds an already permitted use to its actual start. The caller
// supplies every possible change of a piecewise constant decision. There is
// one decision at a shared boundary, after all starts and ends take effect.
func RetainUse(start time.Time, changes []time.Time, allowed func(time.Time) bool) func(time.Time) bool {
	points := slices.Clone(changes)
	slices.SortFunc(points, time.Time.Compare)
	points = slices.CompactFunc(points, time.Time.Equal)
	return func(end time.Time) bool {
		if end.Before(start) {
			return false
		}
		for _, at := range points {
			if !at.Before(end) {
				break
			}
			if at.After(start) && !allowed(at) {
				return false
			}
		}
		return allowed(end)
	}
}
