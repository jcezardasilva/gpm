//go:build windows

package core

import (
	"testing"
	"time"
)

func TestTurningOff(t *testing.T) {
	const limit = 15 * time.Minute
	for idle, want := range map[time.Duration]bool{
		0: false, 13*time.Minute + 59*time.Second: false,
		14 * time.Minute: true, 15 * time.Minute: true, 15*time.Minute + 59*time.Second: true,
		16 * time.Minute: false, 3 * time.Hour: false, // it did not turn off: the estimate was wrong
	} {
		if got := turningOff(idle, limit); got != want {
			t.Errorf("idle %v: %v", idle, got)
		}
	}
}
