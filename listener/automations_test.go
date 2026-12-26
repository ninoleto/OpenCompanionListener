//go:build go1.25

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Run the actual timers in virtual time with a process double and signed HTTP.
func TestConnectionAutomations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := securityApp(t)
		scripts := []automation{
			{ID: "startup", Path: "C:/a.ahk", Enabled: true, Startup: true, First: true},
			{ID: "both", Path: "C:/b.bat", Enabled: true, Startup: true, First: true, StartupDelay: 4, FirstDelay: 1},
			{ID: "first", Path: "C:/c.exe", Enabled: true, First: true, FirstDelay: 5},
			{ID: "again", Path: "C:/d.ps1", Enabled: true, Reconnect: true, ReconnectDelay: 2},
			{ID: "disabled", Path: "C:/e.exe", Startup: true, First: true, Reconnect: true},
			{ID: "cancel", Path: "C:/f.exe", Enabled: true, First: true, FirstDelay: 60},
		}
		calls := make(chan string, 20)
		a.automationState.launch = func(s automation) (func() error, error) {
			calls <- s.ID
			return func() error { return nil }, nil
		}
		expect := func(ids ...string) {
			t.Helper()
			synctest.Wait()
			for _, id := range ids {
				if len(calls) == 0 || <-calls != id {
					t.Fatalf("expected %s", id)
				}
			}
			if len(calls) > 0 {
				t.Fatalf("unexpected %s", <-calls)
			}
		}
		if w := localPost(a, "/ui/automations", scripts); w.Code != 200 {
			t.Fatal(w.Body)
		}
		disk, err := loadConfig(a.configFile)
		if err != nil || !reflect.DeepEqual(disk.Automations, scripts) {
			t.Fatal("persistence")
		}
		a.startupScripts()
		expect("startup")
		if statusCode(t, a, strings.Repeat("0", 64)) != 401 || a.automationState.seen {
			t.Fatal("invalid signature triggered connection")
		}
		ping := func() {
			if statusCode(t, a, a.config.Secret) != 200 {
				t.Fatal("status")
			}
		}
		ping()
		time.Sleep(4 * time.Second)
		expect("both")
		time.Sleep(time.Second)
		expect("first")
		for i := 0; i < 4; i++ {
			ping()
			time.Sleep(6500 * time.Millisecond)
			expect()
		}
		time.Sleep(16 * time.Second)
		synctest.Wait()
		if len(a.automationState.pending) != 0 {
			t.Fatal("did not cancel at disconnect")
		}
		time.Sleep(24 * time.Second)
		expect()

		ping()
		ping()
		time.Sleep(2 * time.Second)
		expect("again")
		ping()
		time.Sleep(3 * time.Second)
		expect()
	})
}

func TestAutomationEditingAndTest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := securityApp(t)
		s := automation{ID: "one", Path: "C:/demo.ps1", Enabled: true, PreventOverlap: true, First: true, FirstDelay: 15}
		starts := 0
		done := make(chan struct{})
		a.automationState.launch = func(s automation) (func() error, error) {
			starts++
			return func() error { <-done; return nil }, nil
		}
		save := func() {
			if localPost(a, "/ui/automations", []automation{s}).Code != 200 {
				t.Fatal("save")
			}
		}
		save()
		statusCode(t, a, a.config.Secret)
		s.Enabled = false
		save()
		time.Sleep(16 * time.Second)
		synctest.Wait()
		if starts != 0 {
			t.Fatal("disabled script still ran")
		}
		test := func(want int) {
			if w := localPost(a, "/ui/automations/test", []automation{s}); w.Code != want {
				t.Fatalf("test %d", w.Code)
			}
			synctest.Wait()
		}
		test(200)
		test(409)
		close(done)
		synctest.Wait()
		test(200)
		if starts != 2 {
			t.Fatal(starts)
		}
	})
}

func TestAutomationBoundaries(t *testing.T) {
	a := securityApp(t)
	s := automation{ID: "abc", Path: "C:/demo.ahk", StartupDelay: 300}
	if err := validateScripts([]automation{s}); err != nil {
		t.Fatal(err)
	}
	if validateScripts([]automation{s, s}) == nil {
		t.Fatal("duplicate ID")
	}
	for _, p := range []string{"script.exe", "https://example.org/a.exe", "C:/demo.vbs", "\\\\host\\share\\demo.exe", "C:/a.exe:b.exe", "C:/a\nb.exe"} {
		bad := s
		bad.Path = p
		if localPost(a, "/ui/automations", []automation{bad}).Code != 400 {
			t.Fatal(p)
		}
	}
	for _, n := range []int{-1, 301} {
		bad := s
		bad.StartupDelay = n
		if validateScripts([]automation{bad}) == nil {
			t.Fatal(n)
		}
	}
	for _, route := range []string{"/ui/automations", "/ui/automations/test"} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:17993"+route, nil)
		w := httptest.NewRecorder()
		a.uiHandler(w, r)
		if w.Code != 403 {
			t.Fatal(route)
		}
	}
	if validateCommand(Command{Type: "automation"}) == nil {
		t.Fatal("remote command accepted")
	}
	if a.config.Automations != nil {
		t.Fatal("automations enabled by default")
	}
}

func TestSessionTransitions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := securityApp(t)
		a.config.Automations = []automation{
			{ID: "first", Enabled: true, First: true},
			{ID: "stale", Enabled: true, First: true, FirstDelay: 5},
			{ID: "again", Enabled: true, Reconnect: true, ReconnectDelay: 4},
		}
		runs := make(chan string, 10)
		a.automationState.launch = func(s automation) (func() error, error) {
			runs <- s.ID
			return func() error { return nil }, nil
		}
		expect := func(want string) {
			t.Helper()
			synctest.Wait()
			got := ""
			for len(runs) > 0 {
				got += <-runs
			}
			if got != want {
				t.Fatalf("expected %q, got %q", want, got)
			}
		}
		ping := func(check healthCheck) {
			t.Helper()
			body, _ := json.Marshal(check)
			w := httptest.NewRecorder()
			a.authHandler(w, signedRequest(t, a.config.Secret, "GET", "/v1/status", "127.0.0.1:6000", body))
			if w.Code != 200 {
				t.Fatal(w.Code)
			}
		}
		first := healthCheck{false, strings.Repeat("a", 32), time.Now().UnixMilli(), 1}
		ping(first)
		expect("first")
		time.Sleep(2 * time.Second)
		second := healthCheck{false, strings.Repeat("b", 32), time.Now().UnixMilli(), 1}
		ping(second)
		time.Sleep(2 * time.Second)
		second.Sequence = 3
		ping(second)
		readDeadline := func() time.Time {
			a.settingsMu.Lock()
			defer a.settingsMu.Unlock()
			return a.automationState.deadline
		}
		deadline := readDeadline()
		first.Sequence = 8
		time.Sleep(time.Second)
		ping(first)                                                               // retired session with a higher sequence
		ping(healthCheck{false, strings.Repeat("c", 32), first.StartedMS + 1, 1}) // late, previously unseen session
		ping(second)                                                              // duplicate with a fresh nonce
		second.Sequence = 2
		ping(second)                      // reordered
		statusCode(t, a, a.config.Secret) // old module arriving late
		if readDeadline() != deadline {
			t.Fatal("stale check renewed session")
		}
		expect("") // old first-connection delay was cancelled
		time.Sleep(time.Second)
		expect("again") // delay measured from original second-session check
		time.Sleep(healthTimeout)
		ping(first)
		ping(second)
		time.Sleep(5 * time.Second)
		expect("") // timeout did not erase ordering
		second.Sequence = 4
		ping(second)
		time.Sleep(time.Second)
		third := healthCheck{false, strings.Repeat("d", 32), time.Now().UnixMilli(), 1}
		ping(third)
		time.Sleep(3 * time.Second)
		expect("") // pending second-session reconnect cancelled
		time.Sleep(time.Second)
		expect("again")
		time.Sleep(healthTimeout)
		third.Sequence++
		ping(third)
		time.Sleep(4 * time.Second)
		expect("again") // same session after network loss
		time.Sleep(healthTimeout)
		statusCode(t, a, a.config.Secret)
		statusCode(t, a, a.config.Secret)
		time.Sleep(4 * time.Second)
		expect("again") // legacy fallback
	})
}

func TestSessionAuthentication(t *testing.T) {
	a := securityApp(t)
	check := healthCheck{false, strings.Repeat("1", 32), time.Now().UnixMilli(), 1}
	body, _ := json.Marshal(check)
	req := signedRequest(t, a.config.Secret, "GET", "/v1/status", "127.0.0.1:6000", body)
	req.Body = io.NopCloser(bytes.NewReader(bytes.Replace(body, []byte(check.SessionID), bytes.Repeat([]byte("2"), 32), 1)))
	w := httptest.NewRecorder()
	a.authHandler(w, req)
	if w.Code != 401 || a.automationState.seen {
		t.Fatal("unsigned session change accepted")
	}
	for _, bad := range []healthCheck{{}, {false, "bad", 1, 1}, {false, check.SessionID, check.StartedMS, 0}, {false, check.SessionID, check.StartedMS + 60000, 1}} {
		body, _ = json.Marshal(bad)
		w = httptest.NewRecorder()
		a.authHandler(w, signedRequest(t, a.config.Secret, "GET", "/v1/status", "127.0.0.1:6000", body))
		if w.Code != 400 || a.automationState.seen {
			t.Fatal("malformed status changed session")
		}
	}
}

func TestDelayMigrationAndBounds(t *testing.T) {
	var s automation
	if err := json.Unmarshal([]byte(`{"id":"test","path":"C:/test.exe","delay":17,"first_delay":0}`), &s); err != nil {
		t.Fatal(err)
	}
	if s.StartupDelay != 17 || s.FirstDelay != 0 || s.ReconnectDelay != 17 {
		t.Fatal(s)
	}
	s.ReconnectDelay = 300
	data, _ := json.Marshal(s)
	var round automation
	if json.Unmarshal(data, &round) != nil || s != round || validateScripts([]automation{round}) != nil || bytes.Contains(data, []byte("\"delay\"")) {
		t.Fatal("migration round trip")
	}
	for _, delay := range []*int{&s.StartupDelay, &s.FirstDelay, &s.ReconnectDelay} {
		for _, invalid := range []int{-1, 301} {
			*delay = invalid
			if validateScripts([]automation{s}) == nil {
				t.Fatal("bad delay accepted")
			}
		}
		*delay = 0
	}
}

func TestIndependentTriggerDelays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := securityApp(t)
		a.config.Automations = []automation{{ID: "multi", Enabled: true, Startup: true, First: true, Reconnect: true, StartupDelay: 6, FirstDelay: 1, ReconnectDelay: 3}}
		runs := make(chan string, 4)
		a.automationState.launch = func(s automation) (func() error, error) { runs <- s.ID; return func() error { return nil }, nil }
		check := func(seconds, count int) {
			t.Helper()
			time.Sleep(time.Duration(seconds) * time.Second)
			synctest.Wait()
			if len(runs) != count {
				t.Fatalf("expected %d runs, got %d", count, len(runs))
			}
		}
		a.startupScripts()
		statusCode(t, a, a.config.Secret)
		check(2, 0)
		check(4, 1)
		check(20, 1)
		statusCode(t, a, a.config.Secret)
		check(2, 1)
		check(1, 2)
	})
}

func TestHeldTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := securityApp(t)
		released := fakeInputs(a)
		statusCode(t, a, a.config.Secret)
		a.settingsMu.Lock()
		if err := a.inputLocked(Command{Type: "key_down", Keys: "CTRL+X"}); err != nil {
			t.Fatal(err)
		}
		a.settingsMu.Unlock()
		time.Sleep(19 * time.Second)
		statusCode(t, a, a.config.Secret)
		time.Sleep(2 * time.Second)
		synctest.Wait()
		a.settingsMu.Lock()
		count := len(*released)
		a.settingsMu.Unlock()
		if count != 0 {
			t.Fatal("old expiry released live hold")
		}
		time.Sleep(19 * time.Second)
		synctest.Wait()
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		if len(*released) != 2 {
			t.Fatal("missing disconnect cleanup")
		}
	})
}
