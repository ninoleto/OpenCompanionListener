package main

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

// Simulate physical slots without ever injecting into the tester's desktop.
func fakeInputs(a *app) *[]stroke {
	var released []stroke
	a.inputs.probe = func(s stroke) (uint32, bool) {
		if s.button != "" {
			return 1000 + uint32(s.button[0]), false
		}
		if s.key.VK == 0x11 || s.key.Scan == 29 {
			return 29, false
		}
		if s.key.VK == 0 {
			return 256 + uint32(s.key.Scan), false
		}
		return uint32(s.key.VK), s.key.VK == 0x10 // Shift is held by the user
	}
	a.inputs.inject = func(s stroke, up bool) error {
		if up {
			released = append(released, s)
		}
		return nil
	}
	return &released
}

func TestSharedModifiersAndHardwareOwnership(t *testing.T) {
	a := &app{}
	released := fakeInputs(a)
	tr := &a.inputs
	apply := func(kind, keys, mode string) {
		if err := tr.apply(Command{Type: kind, Keys: keys, KeyboardMode: mode}); err != nil {
			t.Fatal(err)
		}
	}
	apply("key_down", "CTRL+SHIFT+A", "standard")
	apply("key_down", "CTRL+SHIFT+A", "standard")
	apply("key_down", "CTRL+B", "physical")
	apply("hotkey", "CTRL+C", "")
	apply("key_up", "CTRL+SHIFT+A", "")
	apply("key_up", "CTRL+SHIFT+A", "")
	if len(*released) != 2 || (*released)[0].key.VK != 'C' || (*released)[1].key.VK != 'A' {
		t.Fatal("tap or duplicate release dropped a shared or physical modifier")
	}
	apply("key_up", "CTRL+B", "physical")
	if len(*released) != 4 || (*released)[2].key.Scan != 48 || (*released)[3].key.VK != 0x11 {
		t.Fatal("wrong release order or changed injection method")
	}
	apply("key_down", "CTRL+X", "")
	tr.relinquish(29)
	a.releaseLocked(true)
	a.releaseLocked(true)
	if len(*released) != 5 || (*released)[4].key.VK != 'X' {
		t.Fatal("released after hardware took ownership")
	}
}

func TestReleaseRetriesAndRollback(t *testing.T) {
	a := &app{}
	fakeInputs(a)
	tries := 0
	a.inputs.inject = func(s stroke, up bool) error {
		if up {
			tries++
			if tries <= 3 {
				return errors.New("blocked")
			}
		}
		if s.key.VK == 'X' {
			return errors.New("partial failure")
		}
		return nil
	}
	if a.inputs.apply(Command{Type: "key_down", Keys: "CTRL+X"}) == nil || tries != 3 || len(a.inputs.down) != 1 {
		t.Fatal("failed rollback lost ownership or retried indefinitely")
	}
	if a.releaseLocked(true) != nil || tries != 4 || len(a.inputs.down) != 0 {
		t.Fatal("retry failed")
	}
	a.releaseLocked(true)
	if tries != 4 {
		t.Fatal("duplicate up")
	}
}

func TestReleaseRoutesAndLifecycle(t *testing.T) {
	a := securityApp(t)
	released := fakeInputs(a)
	input := func(kind, id string, want int) {
		t.Helper()
		cmd := Command{Type: kind, SessionID: id, Button: "left"}
		data, _ := json.Marshal(cmd)
		w := httptest.NewRecorder()
		a.authHandler(w, signedRequest(t, a.config.Secret, "POST", "/v1/command", "127.0.0.1:6000", data))
		if w.Code != want {
			t.Fatalf("%s: %d", kind, w.Code)
		}
	}
	first := healthCheck{InputSessions: true, SessionID: strings.Repeat("a", 32), StartedMS: 1, Sequence: 1}
	second := healthCheck{InputSessions: true, SessionID: strings.Repeat("b", 32), StartedMS: 2, Sequence: 1}
	a.heartbeat(a.config, first, nil)
	input("mouse_down", first.SessionID, 200)
	a.heartbeat(a.config, second, nil)
	input("mouse_down", second.SessionID, 200)
	a.heartbeat(a.config, first, nil)
	input("release_all", first.SessionID, 500)
	input("mouse_up", "", 500)
	if len(*released) != 1 || (*released)[0].button != "left" {
		t.Fatal("stale session affected new hold")
	}
	input("release_all", second.SessionID, 200)
	input("release_all", second.SessionID, 200)
	input("mouse_down", second.SessionID, 200)
	if localPost(a, "/ui/release", nil).Code != 200 || len(*released) != 3 {
		t.Fatal("manual release")
	}
	input("mouse_down", second.SessionID, 200)
	if localPost(a, "/ui/rotate", nil).Code != 200 || len(*released) != 4 {
		t.Fatal("rotation")
	}
	a.heartbeat(a.config, healthCheck{}, nil)
	input("mouse_down", "", 200)
	a.stopInputs()
	if len(*released) != 5 {
		t.Fatal("exit")
	}
	input("mouse_down", "", 500)
}

func TestRestartReleasesInputs(t *testing.T) {
	a := securityApp(t)
	released := fakeInputs(a)
	a.config.Port = 0 // ephemeral loopback test port
	if err := a.inputLocked(Command{Type: "key_down", Keys: "RCTRL+UP", KeyboardMode: "physical"}); err != nil {
		t.Fatal(err)
	}
	if err := a.restart(); err != nil {
		t.Fatal(err)
	}
	if len(*released) != 2 || !(*released)[0].key.Extended || (*released)[0].key.Scan != 72 {
		t.Fatal("physical release on restart")
	}
	a.stopInputs()
}

func TestManualExamples(t *testing.T) {
	for _, s := range []string{"CTRL+C", "CTRL+SHIFT+S", "ALT+TAB"} {
		for _, kind := range []string{"hotkey", "key_down", "key_up"} {
			if err := validateCommand(Command{Type: kind, Keys: s}); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestTrustedPeerChangeAndLocalReleaseGuard(t *testing.T) {
	a := securityApp(t)
	released := fakeInputs(a)
	a.settingsMu.Lock()
	err := a.inputLocked(Command{Type: "mouse_down", Button: "right"})
	a.settingsMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.uiHandler(w, httptest.NewRequest("POST", "http://127.0.0.1:17993/ui/release", nil))
	if w.Code != 403 || len(*released) != 0 {
		t.Fatal("unguarded dashboard release")
	}
	c := a.config
	if localPost(a, "/ui/save", c).Code != 200 || len(*released) != 0 {
		t.Fatal("unchanged save released inputs")
	}
	c.TrustedIP = "192.0.2.42"
	if localPost(a, "/ui/save", c).Code != 200 || len(*released) != 1 {
		t.Fatal("peer change did not release inputs")
	}
}
