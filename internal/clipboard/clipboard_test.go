// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package clipboard

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setEnv(t *testing.T, key, value string) {
	t.Helper()
	old, had := os.LookupEnv(key)
	if err := os.Setenv(key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}

func installFakeTool(t *testing.T, name, script string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := os.Getenv("PATH")
	setEnv(t, "PATH", dir+string(os.PathListSeparator)+old)
	return dir
}

func TestUseWayland(t *testing.T) {
	setEnv(t, "XDG_SESSION_TYPE", "wayland")
	setEnv(t, "WAYLAND_DISPLAY", "")
	if !useWayland() {
		t.Error("expected Wayland when XDG_SESSION_TYPE=wayland")
	}
	setEnv(t, "XDG_SESSION_TYPE", "x11")
	setEnv(t, "WAYLAND_DISPLAY", "wayland-1")
	if !useWayland() {
		t.Error("expected Wayland when WAYLAND_DISPLAY is set")
	}
	setEnv(t, "WAYLAND_DISPLAY", "")
	if useWayland() {
		t.Error("expected X11 when neither Wayland variable is set")
	}
}

func TestReadWaylandPrimaryFirst(t *testing.T) {
	installFakeTool(t, "wl-paste", `
case "$*" in
  --primary) printf '  texto primario  ' ;;
  *) printf 'texto del portapapeles' ;;
esac`)
	setEnv(t, "XDG_SESSION_TYPE", "wayland")
	setEnv(t, "WAYLAND_DISPLAY", "wayland-1")
	got, err := Read()
	if err != nil || got != "texto primario" {
		t.Fatalf("Read = %q, %v; want %q", got, err, "texto primario")
	}
}

func TestReadWaylandFallbackToClipboard(t *testing.T) {
	installFakeTool(t, "wl-paste", `
case "$*" in
  --primary) printf '   ' ;;
  *) printf 'del clipboard' ;;
esac`)
	setEnv(t, "XDG_SESSION_TYPE", "wayland")
	got, err := Read()
	if err != nil || got != "del clipboard" {
		t.Fatalf("Read = %q, %v; want %q", got, err, "del clipboard")
	}
}

func TestReadX11PrimaryAndClipboard(t *testing.T) {
	installFakeTool(t, "xclip", `
case "$*" in
  -selection\ primary\ -o) printf 'X11 primary' ;;
  -selection\ clipboard\ -o) printf 'X11 clipboard' ;;
esac`)
	setEnv(t, "XDG_SESSION_TYPE", "x11")
	setEnv(t, "WAYLAND_DISPLAY", "")
	got, err := Read()
	if err != nil || got != "X11 primary" {
		t.Fatalf("Read primary = %q, %v", got, err)
	}

	installFakeTool(t, "xclip", `
case "$*" in
  -selection\ primary\ -o) exit 0 ;;
  -selection\ clipboard\ -o) printf 'X11 clipboard' ;;
esac`)
	got, err = Read()
	if err != nil || got != "X11 clipboard" {
		t.Fatalf("Read clipboard = %q, %v", got, err)
	}
}

func TestReadEmptySelection(t *testing.T) {
	installFakeTool(t, "wl-paste", `exit 0`)
	installFakeTool(t, "xclip", `exit 0`)
	installFakeTool(t, "xsel", `exit 0`)
	setEnv(t, "XDG_SESSION_TYPE", "x11")
	setEnv(t, "WAYLAND_DISPLAY", "")
	_, err := Read()
	if !errors.Is(err, ErrEmptySelection) {
		t.Fatalf("Read = %v, want ErrEmptySelection", err)
	}
}
