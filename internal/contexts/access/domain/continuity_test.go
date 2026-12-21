package domain

import (
	"testing"
	"time"
)

// On this small integer time axis the reference enumerates every instant.
// The implementation only sees the unsorted start/end points. No wall-clock
// sleeps, endpoint assumptions or shared scheduling code enter the oracle.
func FuzzRetainUse(f *testing.F) {
	f.Add([]byte{0, 5, 0, 6, 12, 0}, byte(1), byte(10))
	f.Add([]byte{0, 5, 0, 5, 12, 0, 5, 6, 1}, byte(1), byte(10))
	f.Add([]byte{0, 5, 0, 5, 12, 0}, byte(6), byte(9))
	f.Fuzz(func(t *testing.T, b []byte, begin, end byte) {
		start, finish := int(begin%32), int(end%32)
		instant := func(tick int) time.Time { return time.Unix(0, int64(tick)*1000) }
		type window struct {
			left, right int
			deny        bool
		}
		var rules []window
		var changes []time.Time
		for i := 0; i+2 < len(b) && i < 96; i += 3 {
			left := int(b[i] % 32)
			right := max(left+1, int(b[i+1]%33))
			rules = append(rules, window{left, right, b[i+2]&1 != 0})
			changes = append(changes, instant(right), instant(left))
		}
		allowed := func(at time.Time) bool {
			tick := int(at.UnixNano() / 1000)
			permit := false
			for _, r := range rules {
				if tick >= r.left && tick < r.right {
					if r.deny {
						return false
					}
					permit = true
				}
			}
			return permit
		}
		if !allowed(instant(start)) {
			return
		}
		want := finish >= start
		for i := start; i <= finish; i++ {
			want = want && allowed(instant(i))
		}
		check := RetainUse(instant(start), changes, allowed)
		clear(changes)
		if got := check(instant(finish)); got != want {
			t.Fatalf("range %d..%d, rules %v: %t want %t", start, finish, rules, got, want)
		}
	})
}
