//go:build !windows

package main

import (
	"errors"
	"net"
	"net/http"
	"os"
)

func launchScript(automation) (func() error, error) { return nil, errors.New("Windows only") }
func injectStroke(stroke, bool) error               { return errors.New("desktop input supported only on Windows") }
func probeStroke(stroke) (uint32, bool)             { return 0, false }
func (t *inputTracker) syncWatch()                  {}
func executeDesktop(c Command) error {
	return errors.New("desktop input supported only on Windows")
}
func openDashboard() {}

func runApplicationLoop(a *app, ui *http.Server, ln net.Listener) error { return ui.Serve(ln) }
func requestAppExit()                                                   { os.Exit(0) }
