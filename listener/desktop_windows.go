//go:build windows

package main

import (
	"errors"
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var u32 = syscall.NewLazyDLL("user32.dll")
var shell32 = syscall.NewLazyDLL("shell32.dll")
var sendInput = u32.NewProc("SendInput")
var shellExecute = shell32.NewProc("ShellExecuteW")
var getKeyState = u32.NewProc("GetKeyState")

// INPUT for 64-bit Windows: 8-byte type/padding followed by 32-byte union.
type winInput struct {
	Type  uint32
	Pad   uint32
	A     uint32
	B     uint32
	C     uint32
	D     uint32
	E     uint32
	Pad2  uint32
	Extra uintptr
}

const (
	mouseMove       = 0x0001
	mouseLeftDown   = 0x0002
	mouseLeftUp     = 0x0004
	mouseRightDown  = 0x0008
	mouseRightUp    = 0x0010
	mouseMiddleDown = 0x0020
	mouseMiddleUp   = 0x0040
	mouseWheel      = 0x0800
	mouseHWheel     = 0x1000
	keyExtended     = 0x0001
	keyUp           = 0x0002
	keyUnicode      = 4
	keyScanCode     = 8
)

func putInput(in winInput) error {
	return putInputs([]winInput{in})
}
func putInputs(inputs []winInput) error {
	if len(inputs) == 0 {
		return nil
	}
	if unsafe.Sizeof(inputs[0]) != 40 {
		return errors.New("unsupported architecture (expected amd64)")
	}
	r, _, err := sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if r != uintptr(len(inputs)) {
		return fmt.Errorf("SendInput failed: %v", err)
	}
	return nil
}
func sendKey(key keyDef, up bool) error {
	return putInput(keyInput(key, up))
}
func keyInput(key keyDef, up bool) winInput {

	var flags uint32
	if key.VK == 0 {
		flags |= keyScanCode
	}
	if key.Extended {
		flags |= keyExtended
	}
	if up {
		flags |= keyUp
	}
	return winInput{Type: 1, A: uint32(key.VK) | uint32(key.Scan)<<16, B: flags} // A low 16: wVk; B at offset 12: dwFlags
}

// Submit one ordered batch so other input cannot split surrogate pairs.
// Use real Return strokes for line boundaries and the optional final Enter.
func textInputs(c Command) []winInput {
	inputs := make([]winInput, 0, 2*len(c.Text)+2)
	enter := keyDef{VK: 0x0D}
	newline := func() { inputs = append(inputs, keyInput(enter, false), keyInput(enter, true)) }
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(c.Text, "\r\n", "\n"))) {
		if u == '\n' || u == '\r' {
			newline()
			continue
		}
		down := winInput{Type: 1, A: uint32(u) << 16, B: keyUnicode}
		up := down
		up.B |= keyUp
		inputs = append(inputs, down, up)
	}
	if c.Enter {
		newline()
	}
	return inputs
}
func sendMouse(flags uint32, dx, dy int32, data uint32) error {
	return putInput(winInput{A: uint32(dx), B: uint32(dy), C: data, D: flags})
}
func mouseFlags(button string) (uint32, uint32) {
	switch button {
	case "right":
		return mouseRightDown, mouseRightUp
	case "middle":
		return mouseMiddleDown, mouseMiddleUp
	default:
		return mouseLeftDown, mouseLeftUp
	}
}
func shellOpen(target, args string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	path, err := syscall.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var params *uint16
	if args != "" {
		params, err = syscall.UTF16PtrFromString(args)
		if err != nil {
			return err
		}
	}
	r, _, _ := shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(params)), 0, 1)
	if r <= 32 {
		return fmt.Errorf("Windows ShellExecuteW returned %d", r)
	}
	return nil
}
func executeDesktop(c Command) error {
	switch c.Type {
	case "send_text":
		return putInputs(textInputs(c))
	case "num_lock":
		state, _, _ := getKeyState.Call(uintptr(0x90))
		enabled := state&1 != 0
		if (c.Mode == "on" && enabled) || (c.Mode == "off" && !enabled) {
			return nil
		}
		k, _ := keySpec("NUMLOCK")
		if err := sendKey(k, false); err != nil {
			return err
		}
		return sendKey(k, true)
	case "open_url":
		return shellOpen(c.URL, "")
	case "open_file":
		return shellOpen(c.Path, c.Args)
	case "hotkey", "key_down", "key_up":
		ks := strings.Split(c.Keys, "+")
		var codes []keyDef
		for _, k := range ks {
			key, ok := inputKey(k, c.KeyboardMode)
			if !ok {
				return errors.New("unsupported key")
			}
			codes = append(codes, key)
		}
		if c.Type == "key_up" {
			for i := len(codes) - 1; i >= 0; i-- {
				if err := sendKey(codes[i], true); err != nil {
					return err
				}
			}
			return nil
		}
		for i, vk := range codes {
			if err := sendKey(vk, false); err != nil {
				for j := i - 1; j >= 0; j-- {
					_ = sendKey(codes[j], true)
				}
				return err
			}
		}
		if c.Type == "key_down" {
			return nil
		}
		for i := len(codes) - 1; i >= 0; i-- {
			if err := sendKey(codes[i], true); err != nil {
				return err
			}
		}
		return nil
	case "click", "mouse_down", "mouse_up":
		down, up := mouseFlags(c.Button)
		if c.Type != "mouse_up" {
			if err := sendMouse(down, 0, 0, 0); err != nil {
				return err
			}
		}
		if c.Type != "mouse_down" {
			if err := sendMouse(up, 0, 0, 0); err != nil {
				return err
			}
		}
		return nil
	case "move":
		return sendMouse(mouseMove, int32(c.DX), int32(c.DY), 0)
	case "scroll":
		flag := uint32(mouseWheel)
		if c.Axis == "horizontal" {
			flag = mouseHWheel
		}
		return sendMouse(flag, 0, 0, uint32(int32(c.Steps*120)))
	}
	return errors.New("unsupported desktop action")
}
func openDashboard() { _ = shellOpen("http://127.0.0.1:17993/", "") }
