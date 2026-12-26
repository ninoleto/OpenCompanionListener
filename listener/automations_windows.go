package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

func launchScript(s automation) (func() error, error) {
	path := filepath.Clean(s.Path)
	if !localScript.MatchString(path) {
		return nil, errors.New("invalid local path")
	}
	root, _ := syscall.UTF16PtrFromString(path[:3])
	drive, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(root)))
	if drive != 2 && drive != 3 && drive != 6 {
		return nil, errors.New("local drive required")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("file unavailable")
	}
	system := filepath.Join(os.Getenv("SystemRoot"), "System32")
	program := path
	args := s.Args
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ahk":
		return launchAssociated(path, args)
	case ".ps1":
		// Use the standard PowerShell 7 installation when available. Both
		// interpreters retain their own execution policy.
		program = filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe")
		if !filepath.IsAbs(program) {
			return nil, errors.New("missing ProgramFiles")
		}
		if _, err := os.Stat(program); os.IsNotExist(err) {
			program = filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
		}
		args = "-NoProfile -File " + syscall.EscapeArg(path) + " " + args
	case ".bat":
		program = filepath.Join(system, "cmd.exe")
		args = "/D /S /C \"\"" + path + "\" " + args + "\""
	}
	// The dashboard supplies a Windows command-line tail, including its quoting.
	cmd := exec.Command(program)
	cmd.Dir = filepath.Dir(path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: syscall.EscapeArg(program) + " " + args}
	if program != path {
		cmd.SysProcAttr.CreationFlags = 0x08000000 // CREATE_NO_WINDOW for console interpreters
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return cmd.Wait, nil
}

// Use the installed AHK association (including its version selector).
// Request a process handle so overlap protection lasts until that process exits.
func launchAssociated(path, args string) (func() error, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := syscall.NewLazyDLL("ole32.dll")
	hr, _, _ := ole.NewProc("CoInitializeEx").Call(0, 6)
	if int32(hr) < 0 {
		return nil, errors.New("COM initialization failed")
	}
	defer ole.NewProc("CoUninitialize").Call()
	var info struct {
		Size, Mask                        uint32
		Owner                             uintptr
		Verb, File, Params, Dir           *uint16
		Show                              int32
		Instance, IDList, Class, ClassKey uintptr
		HotKey                            uint32
		Icon                              uintptr
		Process                           syscall.Handle
	}
	info.Size = uint32(unsafe.Sizeof(info))
	info.Mask = 0x40 | 0x100 | 0x400 // NOCLOSEPROCESS, NOASYNC, FLAG_NO_UI
	info.Verb, _ = syscall.UTF16PtrFromString("open")
	info.File, _ = syscall.UTF16PtrFromString(path)
	info.Params, _ = syscall.UTF16PtrFromString(args)
	info.Dir, _ = syscall.UTF16PtrFromString(filepath.Dir(path))
	info.Show = 1
	ok, _, _ := shell32.NewProc("ShellExecuteExW").Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return nil, errors.New("association failed")
	}
	if info.Process == 0 {
		return nil, errUntracked
	}
	return func() error {
		defer syscall.CloseHandle(info.Process)
		if _, err := syscall.WaitForSingleObject(info.Process, syscall.INFINITE); err != nil {
			return err
		}
		var code uint32
		if syscall.GetExitCodeProcess(info.Process, &code) != nil || code != 0 {
			return errors.New("process failed")
		}
		return nil
	}, nil
}
