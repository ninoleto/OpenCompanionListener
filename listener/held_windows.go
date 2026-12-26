package main

import "unsafe"

var (
	asyncKeyState    = u32.NewProc("GetAsyncKeyState")
	mapKey           = u32.NewProc("MapVirtualKeyExW")
	foregroundWindow = u32.NewProc("GetForegroundWindow")
	windowThread     = u32.NewProc("GetWindowThreadProcessId")
	threadLayout     = u32.NewProc("GetKeyboardLayout")
	registerRaw      = u32.NewProc("RegisterRawInputDevices")
	rawData          = u32.NewProc("GetRawInputData")
)

func injectStroke(s stroke, up bool) error {
	if s.button == "" {
		return sendKey(s.key, up)
	}
	down, release := mouseFlags(s.button)
	if up {
		down = release
	}
	return sendMouse(down, 0, 0, 0)
}

const extendedSlot = 0x100
const mouseSlot = 0x200

// Resolve key positions in the foreground layout for ownership checks only.
// SendInput still uses exactly the requested virtual key or scan code.
func probeStroke(s stroke) (uint32, bool) {
	var slot uint32
	vk := uintptr(s.key.VK)
	if s.button != "" {
		vk = map[string]uintptr{"left": 1, "right": 2, "middle": 4}[s.button]
		slot = mouseSlot + uint32(vk)
	} else {
		hwnd, _, _ := foregroundWindow.Call()
		thread, _, _ := windowThread.Call(hwnd, 0)
		layout, _, _ := threadLayout.Call(thread)
		scan := uintptr(s.key.Scan)
		if scan == 0 {
			scan, _, _ = mapKey.Call(vk, 4, layout) // MAPVK_VK_TO_VSC_EX
		}
		slot = uint32(scan & 255)
		if s.key.Extended || scan>>8 == 0xe0 {
			slot |= extendedSlot
		}
		if slot == 0 {
			slot = 0x10000 + uint32(vk)
		}
		if vk == 0 {
			if s.key.Extended {
				scan |= 0xe000
			}
			vk, _, _ = mapKey.Call(scan, 3, layout) // MAPVK_VSC_TO_VK_EX
		}
	}
	state, _, _ := asyncKeyState.Call(vk)
	return slot, state&0x8000 != 0
}

// Subscribe on the existing tray window only during owned holds. Raw
// hardware transitions can supersede an injection even after its down.
func (t *inputTracker) syncWatch() {
	want := len(t.down) > 0
	if want == t.watching || t.window == 0 {
		return
	}
	type device struct {
		Page, Usage uint16
		Flags       uint32
		Window      uintptr
	}
	flags, hwnd := uint32(0x100), t.window // RIDEV_INPUTSINK
	if !want {
		flags, hwnd = 1, 0
	} // RIDEV_REMOVE
	devices := [2]device{{1, 6, flags, hwnd}, {1, 2, flags, hwnd}}
	ok, _, _ := registerRaw.Call(uintptr(unsafe.Pointer(&devices[0])), 2, unsafe.Sizeof(devices[0]))
	if ok != 0 {
		t.watching = want
	}
}

// RAWINPUTHEADER followed by RAWKEYBOARD or RAWMOUSE. Discard movement,
// unrelated devices and synthetic packets without a hardware handle.
func (a *app) hardwareTransition(handle uintptr) {
	type header struct {
		Kind, Size    uint32
		Device, Param uintptr
	}
	var packet struct {
		Header  header
		Payload [12]uint16
	}
	size := uint32(unsafe.Sizeof(packet))
	n, _, _ := rawData.Call(handle, 0x10000003, uintptr(unsafe.Pointer(&packet)), uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(packet.Header))
	if n < unsafe.Sizeof(packet.Header)+6 || n > unsafe.Sizeof(packet) || packet.Header.Device == 0 {
		return
	}
	switch packet.Header.Kind {
	case 1:
		slot := uint32(packet.Payload[0])
		if slot == 0 {
			return
		}
		if packet.Payload[1]&2 != 0 {
			slot |= extendedSlot
		}
		a.settingsMu.Lock()
		a.inputs.relinquish(slot)
		a.settingsMu.Unlock()
	case 0:
		buttons := packet.Payload[2]
		if buttons&63 == 0 {
			return
		}
		a.settingsMu.Lock()
		defer a.settingsMu.Unlock()
		for i, vk := range []uint32{1, 2, 4} {
			if buttons&(3<<(2*i)) != 0 {
				a.inputs.relinquish(mouseSlot + vk)
			}
		}
	}
}
