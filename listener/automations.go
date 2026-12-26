package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"
)

type automation struct {
	ID             string `json:"id"`
	Enabled        bool   `json:"enabled"`
	Path           string `json:"path"`
	Args           string `json:"args"`
	Startup        bool   `json:"startup"`
	First          bool   `json:"first"`
	Reconnect      bool   `json:"reconnect"`
	StartupDelay   int    `json:"startup_delay"`
	FirstDelay     int    `json:"first_delay"`
	ReconnectDelay int    `json:"reconnect_delay"`
	PreventOverlap bool   `json:"prevent_overlap"`
}

// Seed all three values from legacy settings. Explicit zeros override the old delay.
func (s *automation) UnmarshalJSON(data []byte) error {
	type fields automation
	var raw struct {
		fields
		Delay int `json:"delay"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if raw.Delay != 0 {
		raw.fields.StartupDelay, raw.fields.FirstDelay, raw.fields.ReconnectDelay = raw.Delay, raw.Delay, raw.Delay
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
	}
	*s = automation(raw.fields)
	return nil
}

var errUntracked = errors.New("no process handle")
var localScript = regexp.MustCompile(`(?i)^[a-z]:[\\/][^:"<>|?*\x00-\x1f]+\.(ahk|bat|ps1|exe)$`)
var scriptID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func validateScripts(list []automation) error {
	seen := map[string]bool{}
	for _, s := range list {
		if !scriptID.MatchString(s.ID) || seen[s.ID] {
			return errors.New("invalid or duplicate script ID")
		}
		seen[s.ID] = true
		for _, delay := range []int{s.StartupDelay, s.FirstDelay, s.ReconnectDelay} {
			if delay < 0 || delay > 300 {
				return errors.New("delay must be 0–300 seconds")
			}
		}
		if !localScript.MatchString(s.Path) || len(s.Path) > 4096 {
			return errors.New("use a local drive path to an AHK, BAT, PS1 or EXE file")
		}
		if len(s.Args) > 4096 || strings.ContainsAny(s.Args, "\r\n\x00") {
			return errors.New("invalid script arguments")
		}
	}
	return nil
}

// Companion already sends signed status requests every 6.5 seconds.
// Expire after three missed checks, even if a timer callback was delayed.
const healthTimeout = 20 * time.Second

type pendingScript struct {
	script  automation
	startup bool
	timer   *time.Timer
}

// Protected by app.settingsMu. A timer must still own its slot when it fires.
type automationState struct {
	// Keep the latest accepted session and sequence across timeout, even
	// when falling back to an older module with empty health checks.
	latest       healthCheck
	identified   bool
	seen         bool
	deadline     time.Time
	expiry       *time.Timer
	pending      map[string]*pendingScript
	startupUntil map[string]time.Time
	running      map[string]int
	launch       func(automation) (func() error, error)
}

func (a *app) disconnectLocked() {
	a.releaseLocked(false)
	st := &a.automationState
	if st.expiry != nil {
		st.expiry.Stop()
		st.expiry = nil
	}
	st.deadline = time.Time{}
	for id, p := range st.pending {
		if !p.startup {
			p.timer.Stop()
			delete(st.pending, id)
		}
	}
}

type healthCheck struct {
	InputSessions bool   `json:"input_sessions,omitempty"`
	SessionID     string `json:"session_id"`
	StartedMS     int64  `json:"started_ms"`
	Sequence      uint64 `json:"sequence"`
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func parseHealthCheck(body []byte, signedSecond int64) (healthCheck, bool) {
	var check healthCheck
	if len(body) == 0 {
		return check, true
	}
	if json.Unmarshal(body, &check) != nil || !sessionID.MatchString(check.SessionID) ||
		check.StartedMS <= 0 || check.StartedMS/1000 > signedSecond || check.Sequence == 0 {
		return healthCheck{}, false
	}
	return check, true
}

func (a *app) heartbeat(c Config, check healthCheck, server *http.Server) {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	// Ignore requests authenticated against superseded settings.
	if a.inputs.stopped || server != a.server || c.Secret != a.config.Secret || c.TrustedIP != a.config.TrustedIP || addr(c) != addr(a.config) {
		return
	}
	st := &a.automationState
	now := time.Now()
	expired := !now.Before(st.deadline)
	changed := false
	if check.SessionID != "" {
		// The controller clock orders initializations, including an unseen
		// older session whose first request arrived after a newer session.
		if check.SessionID == st.latest.SessionID {
			if check.InputSessions != st.latest.InputSessions || check.StartedMS != st.latest.StartedMS || check.Sequence <= st.latest.Sequence {
				return
			}
		} else {
			if check.StartedMS <= st.latest.StartedMS {
				return
			}
			changed = true
		}
		st.latest = check
		st.identified = true
	} else {
		// A delayed legacy request must not extend an identified session.
		if st.identified && !expired {
			return
		}
		st.identified = false
	}
	if expired || changed {
		a.disconnectLocked()
		for _, s := range a.config.Automations {
			if (!st.seen && s.First) || (st.seen && s.Reconnect) {
				if !st.seen && now.Before(st.startupUntil[s.ID]) {
					continue
				}
				delay := s.FirstDelay
				if st.seen {
					delay = s.ReconnectDelay
				}
				a.scheduleLocked(s, false, delay)
			}
		}
		st.seen = true
	}
	st.deadline = now.Add(healthTimeout)
	if st.expiry != nil {
		st.expiry.Stop()
	}
	st.expiry = time.AfterFunc(healthTimeout, func() {
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		if !time.Now().Before(st.deadline) {
			a.disconnectLocked()
		}
	})
}

func (a *app) scheduleLocked(s automation, startup bool, delay int) {
	st := &a.automationState
	if !s.Enabled || st.pending[s.ID] != nil {
		return
	}
	if st.pending == nil {
		st.pending = make(map[string]*pendingScript)
	}
	p := &pendingScript{script: s, startup: startup}
	st.pending[s.ID] = p
	p.timer = time.AfterFunc(time.Duration(delay)*time.Second, func() {
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		if st.pending[s.ID] != p {
			return
		}
		delete(st.pending, s.ID)
		if !startup && !time.Now().Before(st.deadline) {
			return
		}
		if startup {
			if st.startupUntil == nil {
				st.startupUntil = make(map[string]time.Time)
			}
			st.startupUntil[s.ID] = time.Now().Add(healthTimeout)
		}
		a.runLocked(s)
	})
}

func (a *app) startupScripts() {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	for _, s := range a.config.Automations {
		if s.Startup {
			a.scheduleLocked(s, true, s.StartupDelay)
		}
	}
}

// Reserve synchronously, then launch and wait outside the settings lock.
// Never record arguments, directory paths, output or OS errors containing user input.
func (a *app) runLocked(s automation) bool {
	st := &a.automationState
	label := "Automation " + path.Base(strings.ReplaceAll(s.Path, "\\", "/"))
	if s.PreventOverlap && st.running[s.ID] > 0 {
		a.appendEvent("info", label+" skipped (already running)")
		return false
	}
	if st.running == nil {
		st.running = make(map[string]int)
	}
	st.running[s.ID]++
	launch := st.launch
	if launch == nil {
		launch = launchScript
	}
	go func() {
		defer func() {
			a.settingsMu.Lock()
			defer a.settingsMu.Unlock()
			st.running[s.ID]--
			if st.running[s.ID] == 0 {
				delete(st.running, s.ID)
			}
		}()
		wait, err := launch(s)
		if err == errUntracked {
			a.appendEvent("info", label+" accepted by Windows without a process handle. Overlap protection unavailable.")
			return
		}
		if err != nil {
			a.appendEvent("error", label+" failed to start. Check file, interpreter and permissions.")
			return
		}
		a.appendEvent("action", label+" process started")
		if err := wait(); err != nil {
			a.appendEvent("error", label+" process exited with an error")
		} else {
			a.appendEvent("info", label+" process exited successfully")
		}
	}()
	return true
}

func (a *app) automationUI(w http.ResponseWriter, r *http.Request) {
	var list []automation
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&list) != nil || list == nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid script list", 400)
		return
	}
	if err := validateScripts(list); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	if r.URL.Path == "/ui/automations/test" {
		if len(list) != 1 {
			http.Error(w, "test one script at a time", 400)
			return
		}
		if !a.runLocked(list[0]) {
			http.Error(w, "script already running", 409)
			return
		}
	} else {
		c := a.config
		c.Automations = list
		if err := saveConfig(a.configFile, c); err != nil {
			http.Error(w, "could not save automations", 500)
			return
		}
		a.mu.Lock()
		a.config = c
		a.mu.Unlock()
		st := &a.automationState
		updated := make(map[string]automation)
		for _, s := range list {
			updated[s.ID] = s
		}
		for _, old := range st.pending {
			if updated[old.script.ID] != old.script {
				old.timer.Stop()
				delete(st.pending, old.script.ID)
			}
		}
		a.appendEvent("ok", fmt.Sprintf("Saved %d automations", len(list)))
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"ok":true}`)
}
