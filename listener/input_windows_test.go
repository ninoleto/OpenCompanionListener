package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnicodeBatch(t *testing.T) {
	cmd := Command{Type: "send_text", Text: " ČćžŠđ9+🙂\r\n\n!", Enter: true}
	if err := validateCommand(cmd); err != nil {
		t.Fatal(err)
	}
	inputs := textInputs(cmd)
	want := []uint16{' ', 'Č', 'ć', 'ž', 'Š', 'đ', '9', '+', 0xd83d, 0xde42, 13, 13, '!', 13}
	if len(inputs) != 2*len(want) {
		t.Fatal(len(inputs))
	}
	for i, u := range want {
		a, flags := uint32(u)<<16, uint32(4)
		if u == 13 {
			a = 13
			flags = 0
		}
		if inputs[2*i] != (winInput{Type: 1, A: a, B: flags}) || inputs[2*i+1] != (winInput{Type: 1, A: a, B: flags | 2}) {
			t.Fatalf("unit %d", i)
		}
	}
	if len(textInputs(Command{Text: "x"})) != 2 {
		t.Fatal("extra Enter")
	}
}
func TestPhysicalPackets(t *testing.T) {
	for _, tc := range []struct {
		name     string
		scan     uint32
		extended bool
	}{
		{"CTRL", 29, false}, {"RCTRL", 29, true}, {"RALT", 56, true}, {"RSHIFT", 54, false}, {"WIN", 91, true},
		{"Y", 21, false}, {"Z", 44, false}, {"LBRACKET", 26, false}, {"RBRACKET", 27, false}, {"SEMICOLON", 39, false},
		{"NUMPAD_ENTER", 28, true}, {"ENTER", 28, false}, {"UP", 72, true}, {"NUMPAD8", 72, false},
		{"NUMPAD_DIVIDE", 53, true}, {"SLASH", 53, false}, {"F12", 88, false}, {"F23", 110, false}, {"F24", 118, false},
	} {
		k, ok := inputKey(tc.name, "physical")
		if !ok {
			t.Fatal(tc.name)
		}
		flags := uint32(8)
		if tc.extended {
			flags |= 1
		}
		down, up := keyInput(k, false), keyInput(k, true)
		if down.A != tc.scan<<16 || up.A != down.A || down.B != flags || up.B != flags|2 {
			t.Fatal(tc.name)
		}
	}
	k, _ := inputKey("Y", "")
	if keyInput(k, false).A != 'Y' || keyInput(k, false).B != 0 {
		t.Fatal("standard mode changed")
	}
}

// Opt in on Windows test machines where local scripts are allowed by policy.
func TestLocalPowerShell(t *testing.T) {
	if os.Getenv("OCL_TEST_POWERSHELL") != "1" {
		t.Skip("requires local PowerShell script permission")
	}
	file := filepath.Join(t.TempDir(), "temporary test.ps1")
	if err := os.WriteFile(file, []byte("if ($args[0] -ne 'hello world') { exit 1 }\r\nexit 0\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wait, err := launchScript(automation{Path: file, Args: "\"hello world\""})
	if err != nil {
		t.Fatal(err)
	}
	if err = wait(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalAutomationProcesses(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "test script.bat")
	if err := os.WriteFile(file, []byte("@echo %~1>result.txt\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	wait, err := launchScript(automation{Path: file, Args: "\"hello world\""})
	if err != nil {
		t.Fatal(err)
	}
	if err = wait(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "result.txt"))
	if err != nil || strings.TrimSpace(string(b)) != "hello world" {
		t.Fatal("quoted arguments or working directory")
	}
	wait, err = launchScript(automation{Path: filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"), Args: "/D /C exit 9"})
	if err != nil || wait() == nil {
		t.Fatal("expected nonzero child exit")
	}
}
