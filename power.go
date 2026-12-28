package main

import (
	"context"
	"errors"
	"time"

	"gpm/internal/core"
	"gpm/internal/tester"
)

var errDisconnected = errors.New("o controle não está conectado")

// PowerStatus tells the battery and the idle time of every connected
// controller. The idle time only counts while the controllers are being read.
func (s *GPMService) PowerStatus() []core.Power {
	out := []core.Power{}
	for _, d := range s.watcher.Devices() {
		r, ok := s.testers.Reading(d.ID)
		var reading *tester.Reading
		if ok {
			reading = &r
		}
		out = append(out, core.GetPower(d, r.Slot, reading))
	}
	return out
}

// Vibrate tests the motors of a controller, with intensities from 0 to 1. It
// returns when they stop.
func (s *GPMService) Vibrate(deviceID string, strong, weak float64, ms int) error {
	d, ok := s.watcher.Get(deviceID)
	if !ok {
		return errDisconnected
	}
	r, _ := s.testers.Reading(deviceID)
	return core.Vibrate(context.Background(), &s.vibrator, d, r.Slot, strong, weak, time.Duration(ms)*time.Millisecond)
}

// StopVibration ends the test of a controller.
func (s *GPMService) StopVibration(deviceID string) { s.vibrator.Stop(deviceID) }
