package main

// Set 1 make codes for US positions. keySpec supplies aliases and E0 flags.
// Pause uses a multi-byte E1 sequence. Separator has no US position.
var usScans = map[uint16]uint16{
	0x1B: 1, '1': 2, '2': 3, '3': 4, '4': 5, '5': 6, '6': 7, '7': 8, '8': 9, '9': 10, '0': 11,
	0xBD: 12, 0xBB: 13, 0x08: 14, 0x09: 15,
	'Q': 16, 'W': 17, 'E': 18, 'R': 19, 'T': 20, 'Y': 21, 'U': 22, 'I': 23, 'O': 24, 'P': 25,
	0xDB: 26, 0xDD: 27, 0x0D: 28, 0x11: 29, 0xA2: 29, 0xA3: 29,
	'A': 30, 'S': 31, 'D': 32, 'F': 33, 'G': 34, 'H': 35, 'J': 36, 'K': 37, 'L': 38,
	0xBA: 39, 0xDE: 40, 0xC0: 41, 0x10: 42, 0xA0: 42, 0xDC: 43,
	'Z': 44, 'X': 45, 'C': 46, 'V': 47, 'B': 48, 'N': 49, 'M': 50,
	0xBC: 51, 0xBE: 52, 0xBF: 53, 0xA1: 54, 0x6A: 55, 0x12: 56, 0xA4: 56, 0xA5: 56, 0x20: 57, 0x14: 58,
	// Locks, keypad and navigation
	0x90: 69, 0x91: 70, 0x67: 71, 0x68: 72, 0x69: 73, 0x6D: 74, 0x64: 75, 0x65: 76, 0x66: 77,
	0x6B: 78, 0x61: 79, 0x62: 80, 0x63: 81, 0x60: 82, 0x6E: 83, 0x6F: 53,
	0x24: 71, 0x26: 72, 0x21: 73, 0x25: 75, 0x27: 77, 0x23: 79, 0x28: 80, 0x22: 81, 0x2D: 82, 0x2E: 83,
	0x2C: 55, 0x5B: 91, 0x5C: 92, 0x5D: 93,
	// Audio, transport and browser keys
	0xAF: 48, 0xAE: 46, 0xAD: 32, 0xB3: 34, 0xB0: 25, 0xB1: 16, 0xB2: 36,
	0xA6: 106, 0xA7: 105, 0xA8: 103, 0xAC: 50,
}

func inputKey(name, mode string) (keyDef, bool) {
	k, ok := keySpec(name)
	if !ok || mode != "physical" {
		return k, ok
	}
	if k.VK >= 0x70 && k.VK <= 0x87 {
		scans := [...]uint16{59, 60, 61, 62, 63, 64, 65, 66, 67, 68, 87, 88, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 118}
		k.Scan = scans[k.VK-0x70]
	} else {
		k.Scan = usScans[k.VK]
	}
	k.VK = 0
	return k, k.Scan != 0
}
