// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package clipboard captures the current text selection on Wayland and X11.
package clipboard

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

var (
	// ErrEmptySelection is returned when no text is selected or copied.
	ErrEmptySelection = errors.New("no text available in selection or clipboard")
	// ErrUnsupportedSession is returned when neither Wayland nor X11 tools are available.
	ErrUnsupportedSession = errors.New("no supported clipboard tool found (need wl-paste or xclip)")
)

// Read returns the selected text (PRIMARY), falling back to the clipboard (CLIPBOARD).
func Read() (string, error) {
	if useWayland() {
		if text, err := run("wl-paste", "--primary"); err == nil && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), nil
		}
		if text, err := run("wl-paste"); err == nil && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), nil
		}
		// If wl-paste is unavailable, still try the X11 tools.
	}

	for _, cmd := range [][]string{
		{"xclip", "-selection", "primary", "-o"},
		{"xclip", "-selection", "clipboard", "-o"},
		{"xsel", "--primary", "--output"},
		{"xsel", "--clipboard", "--output"},
	} {
		if text, err := run(cmd[0], cmd[1:]...); err == nil && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text), nil
		}
	}
	return "", ErrEmptySelection
}

func useWayland() bool {
	if strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") {
		return true
	}
	return os.Getenv("WAYLAND_DISPLAY") != ""
}

func run(name string, args ...string) (string, error) {
	if _, err := exec.LookPath(name); err != nil {
		return "", fmt.Errorf("%s not found: %w", name, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return string(out), nil
}
