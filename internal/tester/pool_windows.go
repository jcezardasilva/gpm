//go:build windows

package tester

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Target is a connected controller the pool should read.
type Target struct {
	ID     string
	XInput bool
}

// Status tells the GUI how the live reading of one controller is going.
type Status struct {
	DeviceID string `json:"deviceId"`
	Running  bool   `json:"running"`
	Slot     int    `json:"slot"` // XInput user index, -1 for HID or not assigned yet
	Error    string `json:"error,omitempty"`
}

const errNoSlot = "aguardando um slot XInput livre"

type entry struct {
	Target
	slot int
	sess *Session
	err  string
	fail atomic.Bool // set by the reader goroutine when it dies

	activity *activity
}

func (e *entry) halt() {
	if e.sess != nil {
		e.sess.Stop()
		e.sess = nil
	}
}

// Pool reads every connected controller at the same time while active. A single
// goroutine reconciles the running sessions with the connected devices, and
// retries once a second whatever could not be opened.
type Pool struct {
	list     func() []Target
	onState  func(State)
	onRaw    func(State)
	onStatus func([]Status)

	// Replaced in tests.
	startHID    func(id string, sink Sink) (*Session, error)
	startXInput func(id string, slot int, sink Sink) (*Session, error)
	slots       func() []bool

	active atomic.Bool
	kick   chan struct{}
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once

	mu      sync.Mutex
	started bool
	entries map[string]*entry
	last    []Status
}

// NewPool creates an inactive pool. list returns the connected controllers.
func NewPool(list func() []Target, onState, onRaw func(State), onStatus func([]Status)) *Pool {
	return &Pool{
		list: list, onState: onState, onRaw: onRaw, onStatus: onStatus,
		startHID: StartHID, startXInput: StartXInput, slots: XInputSlots,
		kick: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}),
		entries: map[string]*entry{},
	}
}

// Start launches the reconciling goroutine.
func (p *Pool) Start() {
	p.mu.Lock()
	p.started = true
	p.mu.Unlock()
	go func() {
		defer close(p.done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			p.sync()
			select {
			case <-p.stop:
				p.active.Store(false)
				p.sync()
				return
			case <-p.kick:
			case <-tick.C:
			}
		}
	}()
}

// Close stops every session and waits for the readers to exit.
func (p *Pool) Close() {
	p.once.Do(func() { close(p.stop) })
	p.mu.Lock()
	started := p.started
	p.mu.Unlock()
	if started {
		<-p.done
	}
}

// SetActive starts or stops reading all controllers, without blocking.
func (p *Pool) SetActive(on bool) {
	p.active.Store(on)
	p.Refresh()
}

// Refresh asks for a reconciliation, e.g. after a device change.
func (p *Pool) Refresh() {
	select {
	case p.kick <- struct{}{}:
	default:
	}
}

// Status returns the current status of every controller being read.
func (p *Pool) Status() []Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.last)
}

// SetSlot assigns an XInput slot to a controller. If another controller is
// using it, the two swap slots.
func (p *Pool) SetSlot(deviceID string, slot int) error {
	if slot < 0 || slot > 3 {
		return errors.New("slot XInput inválido")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	e := p.entries[deviceID]
	if e == nil || !e.XInput {
		return errors.New("dispositivo não está conectado")
	}
	if e.slot == slot {
		return nil
	}
	if !p.slots()[slot] {
		return errors.New("não há controle nesse slot XInput")
	}
	for _, other := range p.entries {
		if other.XInput && other.slot == slot {
			other.halt()
			other.slot = e.slot
			other.activity = newActivity(time.Now()) // it was measuring another controller
		}
	}
	e.halt()
	e.slot = slot
	e.activity = newActivity(time.Now())
	p.Refresh()
	return nil
}

func (p *Pool) sync() {
	p.mu.Lock()
	var targets []Target
	if p.active.Load() {
		targets = p.list()
	}

	keep := make(map[string]bool, len(targets))
	for _, t := range targets {
		keep[t.ID] = true
	}
	for id, e := range p.entries {
		if !keep[id] {
			e.halt()
			delete(p.entries, id)
		}
	}

	hasXInput := false
	for _, t := range targets {
		if p.entries[t.ID] == nil {
			p.entries[t.ID] = &entry{Target: t, slot: -1, activity: newActivity(time.Now())}
		}
		hasXInput = hasXInput || t.XInput
	}
	if hasXInput {
		p.assignSlots(targets)
	}

	status := make([]Status, 0, len(targets))
	for _, t := range targets {
		e := p.entries[t.ID]
		p.ensure(e)
		status = append(status, Status{DeviceID: t.ID, Running: e.sess != nil, Slot: e.slot, Error: e.err})
	}
	changed := !slices.Equal(status, p.last)
	p.last = status
	p.mu.Unlock()

	if changed && p.onStatus != nil {
		p.onStatus(status)
	}
}

// assignSlots pairs XInput controllers with slots. Windows does not tell which
// slot belongs to which device, but controllers already paired keep theirs, so
// a newly connected one gets the slot that has just been taken.
func (p *Pool) assignSlots(targets []Target) {
	free := p.slots()
	for _, t := range targets {
		e := p.entries[t.ID]
		if !e.XInput || e.slot < 0 {
			continue
		}
		if free[e.slot] {
			free[e.slot] = false
		} else {
			e.halt()
			e.slot = -1
		}
	}
	for _, t := range targets {
		e := p.entries[t.ID]
		if !e.XInput || e.slot >= 0 {
			continue
		}
		if i := slices.Index(free, true); i >= 0 {
			e.slot = i
			free[i] = false
		}
	}
}

// ensure (re)starts the session of an entry if it is not running.
func (p *Pool) ensure(e *entry) {
	if e.fail.Swap(false) {
		e.halt()
	}
	if e.sess != nil {
		return
	}
	activity := e.activity
	sink := Sink{
		OnState: p.onState,
		OnRaw: func(s State) {
			activity.push(s, time.Now())
			if p.onRaw != nil {
				p.onRaw(s)
			}
		},
		// Runs in the reader goroutine; the next sync picks it up.
		OnError: func(error) { e.fail.Store(true) },
	}
	var err error
	switch {
	case !e.XInput:
		e.sess, err = p.startHID(e.ID, sink)
	case e.slot < 0:
		err = errors.New(errNoSlot)
	default:
		e.sess, err = p.startXInput(e.ID, e.slot, sink)
	}
	e.err = ""
	if err != nil {
		e.sess, e.err = nil, err.Error()
	}
}
