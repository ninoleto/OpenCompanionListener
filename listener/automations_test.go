//go:build go1.25

package main

import (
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
			{ID: "both", Path: "C:/b.bat", Enabled: true, Startup: true, First: true, Delay: 4},
			{ID: "first", Path: "C:/c.exe", Enabled: true, First: true, Delay: 5},
			{ID: "again", Path: "C:/d.ps1", Enabled: true, Reconnect: true, Delay: 2},
			{ID: "disabled", Path: "C:/e.exe", Startup: true, First: true, Reconnect: true},
			{ID: "cancel", Path: "C:/f.exe", Enabled: true, First: true, Delay: 60},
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
		s := automation{ID: "one", Path: "C:/demo.ps1", Enabled: true, PreventOverlap: true, First: true, Delay: 15}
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
	s := automation{ID: "abc", Path: "C:/demo.ahk", Delay: 300}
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
		bad.Delay = n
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
