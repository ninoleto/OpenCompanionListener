package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// All ownership, session transitions and retries are serialized by settingsMu.
// Preserve the down stroke verbatim. The physical slot lets modes and aliases
// share a modifier while the original stroke determines how to release it.
type stroke struct {
	key    keyDef
	button string
}
type pressed struct {
	stroke stroke
	slot   uint32
	owners int
}
type chord struct {
	keys []stroke
	held []*pressed
}
type inputTracker struct {
	groups      []chord
	down        []*pressed
	orphanTimer *time.Timer
	stopped     bool
	window      uintptr
	watching    bool
	// Replaceable for isolated tests. No desktop access in the tracker tests.
	inject func(stroke, bool) error
	probe  func(stroke) (uint32, bool)
}

func trackedAction(kind string) bool {
	switch kind {
	case "hotkey", "key_down", "key_up", "click", "mouse_down", "mouse_up", "release_all":
		return true
	}
	return false
}

func strokes(c Command) []stroke {
	switch c.Type {
	case "click", "mouse_down", "mouse_up":
		return []stroke{{button: c.Button}}
	}
	var keys []stroke
	for _, name := range strings.Split(c.Keys, "+") {
		k, _ := inputKey(name, c.KeyboardMode)
		keys = append(keys, stroke{key: k})
	}
	return keys
}

func (t *inputTracker) send(s stroke, up bool) error {
	if t.inject != nil {
		return t.inject(s, up)
	}
	return injectStroke(s, up)
}

func (t *inputTracker) acquire(s stroke) (*pressed, error) {
	probe := t.probe
	if probe == nil {
		probe = probeStroke
	}
	slot, alreadyDown := probe(s)
	for _, p := range t.down {
		if p.stroke == s || p.slot == slot {
			p.owners++
			return p, nil
		}
	}
	// Never take ownership of an input that was down before injection.
	if alreadyDown {
		return nil, nil
	}
	if err := t.send(s, false); err != nil {
		return nil, err
	}
	p := &pressed{stroke: s, slot: slot, owners: 1}
	t.down = append(t.down, p)
	return p, nil
}

// Relinquish on hardware activity during a hold. Never synthesize an up
// after the user takes over that key/button. No hardware events are logged.
func (t *inputTracker) relinquish(slot uint32) {
	for i, p := range t.down {
		if p.slot == slot {
			t.down = slices.Delete(t.down, i, i+1)
			for j := len(t.groups) - 1; j >= 0; j-- {
				g := &t.groups[j]
				g.held = slices.DeleteFunc(g.held, func(k *pressed) bool { return k == p })
				if len(g.held) == 0 {
					t.groups = slices.Delete(t.groups, j, j+1)
				}
			}
			t.syncWatch()
			return
		}
	}
}

// Release in reverse acquisition order. Keep failed strokes owned for the
// next explicit cleanup. Never queue a retry that can outlive a session.
func (t *inputTracker) flush() error {
	var failure error
	for i := len(t.down) - 1; i >= 0; i-- {
		p := t.down[i]
		if p.owners > 0 {
			continue
		}
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			if attempt > 0 {
				time.Sleep(5 * time.Millisecond)
			}
			err = t.send(p.stroke, true)
			if err == nil {
				break
			}
		}
		if err != nil {
			failure = err
			continue
		}
		t.down = slices.Delete(t.down, i, i+1)
	}
	t.syncWatch()
	return failure
}

func (t *inputTracker) apply(c Command) error {
	keys := strokes(c)
	up := c.Type == "key_up" || c.Type == "mouse_up"
	hold := c.Type == "key_down" || c.Type == "mouse_down"
	if up || hold {
		for i, g := range t.groups {
			if !slices.Equal(g.keys, keys) {
				continue
			}
			if hold {
				return nil
			}
			for _, p := range g.held {
				p.owners--
			}
			t.groups = slices.Delete(t.groups, i, i+1)
			return t.flush()
		}
		if up {
			return t.flush()
		}
	}
	g := chord{keys: keys}
	var err error
	for _, s := range keys {
		var p *pressed
		p, err = t.acquire(s)
		if err != nil {
			break
		}
		if p != nil {
			g.held = append(g.held, p)
		}
	}
	if err == nil && hold {
		if len(g.held) > 0 {
			t.groups = append(t.groups, g)
		}
		t.syncWatch()
		return nil
	}
	// A tap or partially injected chord must not drop another hold.
	for _, p := range g.held {
		p.owners--
	}
	return errors.Join(err, t.flush())
}

func (a *app) releaseLocked(manual bool) error {
	t := &a.inputs
	if t.orphanTimer != nil {
		t.orphanTimer.Stop()
		t.orphanTimer = nil
	}
	count := len(t.down)
	t.groups = nil
	for _, p := range t.down {
		p.owners = 0
	}
	err := t.flush()
	if count != 0 || manual {
		kind := "info"
		if err != nil {
			kind = "error"
		}
		a.appendEvent(kind, fmt.Sprintf("Held inputs released %d, remaining %d", count-len(t.down), len(t.down)))
	}
	return err
}

func (a *app) stopInputs() {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if a.inputs.stopped {
		return
	}
	a.inputs.stopped = true
	a.disconnectLocked()
	for id, p := range a.automationState.pending {
		p.timer.Stop()
		delete(a.automationState.pending, id)
	}
}

func (a *app) inputLocked(cmd Command) error {
	t, st := &a.inputs, &a.automationState
	if t.stopped {
		return errors.New("listener stopping")
	}
	if !st.deadline.IsZero() && !time.Now().Before(st.deadline) {
		a.disconnectLocked()
	}
	if cmd.SessionID != "" || (st.identified && st.latest.InputSessions) {
		if !st.identified || st.deadline.IsZero() || cmd.SessionID != st.latest.SessionID {
			return errors.New("inactive input session")
		}
	}
	if cmd.Type == "release_all" {
		return a.releaseLocked(true)
	}
	err := t.apply(cmd)
	// Older clients may send a hold before their first status check.
	if len(t.down) > 0 && st.deadline.IsZero() && t.orphanTimer == nil {
		var timer *time.Timer
		timer = time.AfterFunc(healthTimeout, func() {
			a.settingsMu.Lock()
			defer a.settingsMu.Unlock()
			if t.orphanTimer == timer && a.automationState.deadline.IsZero() {
				a.releaseLocked(false)
			}
		})
		t.orphanTimer = timer
	}
	return err
}
