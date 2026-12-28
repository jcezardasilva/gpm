package tester

import (
	"math"
	"slices"
	"sync"
	"time"
)

// Sticks never rest at exactly the same value: smaller moves are not activity.
const axisNoise = 0.1

// activity measures for how long nobody touches a controller. Safe for
// concurrent use.
type activity struct {
	mu    sync.Mutex
	since time.Time // last input, or when it started being watched
	used  bool      // there was an input since then
	ref   *State    // inputs at that moment
}

func newActivity(now time.Time) *activity { return &activity{since: now} }

func (a *activity) push(s State, now time.Time) {
	if s.Source == "xinput" && len(s.Axes) == 0 { // the slot is empty
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ref == nil {
		a.ref = &s
		return
	}
	// A button being held is someone using the controller.
	if len(s.Buttons) > 0 || s.Hat >= 0 || !sameInputs(*a.ref, s) {
		a.ref, a.since, a.used = &s, now, true
	}
}

func sameInputs(a, b State) bool {
	if a.Hat != b.Hat || !slices.Equal(a.Buttons, b.Buttons) {
		return false
	}
	for name, v := range b.Axes {
		if math.Abs(v-a.Axes[name]) > axisNoise {
			return false
		}
	}
	return true
}

// idle returns for how long there is no input. If exact is false, no input has
// been seen yet, so the real time may be longer.
func (a *activity) idle(now time.Time) (d time.Duration, exact bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return max(now.Sub(a.since), 0), a.used
}
