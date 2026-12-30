// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jamlfy/sayflow/internal/config"
	"github.com/jamlfy/sayflow/internal/detector"
)

func withTempPIDFile(t *testing.T) string {
	t.Helper()
	old := PIDFile
	PIDFile = filepath.Join(t.TempDir(), "sayflow.pid")
	t.Cleanup(func() { PIDFile = old })
	return PIDFile
}

func installFakeTools(t *testing.T) (piperBin, aplayBin, piperLog, aplayLog, aplayOut string) {
	t.Helper()
	dir := t.TempDir()
	piperBin = filepath.Join(dir, "fake-piper")
	aplayBin = filepath.Join(dir, "fake-aplay")
	piperLog = filepath.Join(dir, "piper.log")
	aplayLog = filepath.Join(dir, "aplay.log")
	aplayOut = filepath.Join(dir, "aplay.raw")

	piperScript := `#!/usr/bin/env python3
import os, sys
with open(os.environ["FAKE_PIPER_LOG"], "a") as f:
    f.write("START %d %s\n" % (os.getpid(), " ".join(sys.argv[1:])))
for line in iter(sys.stdin.readline, ''):
    line = line.rstrip("\n")
    if line == ".......... ..........":
        print("DEBUG:piper_tts.voice:text=%s, phonemes=[]" % line, file=sys.stderr, flush=True)
    else:
        print("PCM:%s" % line, flush=True)
`
	aplayScript := `#!/bin/sh
echo "START $$ $*" >> "$FAKE_APLAY_LOG"
cat > "$FAKE_APLAY_OUT"
echo "END $$" >> "$FAKE_APLAY_LOG"
`
	if err := os.WriteFile(piperBin, []byte(piperScript), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aplayBin, []byte(aplayScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_PIPER_LOG", piperLog)
	t.Setenv("FAKE_APLAY_LOG", aplayLog)
	t.Setenv("FAKE_APLAY_OUT", aplayOut)
	return
}

func TestPIDHelpers(t *testing.T) {
	path := withTempPIDFile(t)
	if err := WritePID(os.Getpid()); err != nil {
		t.Fatal(err)
	}
	pid, err := ReadPID()
	if err != nil || pid != os.Getpid() {
		t.Fatalf("ReadPID = %d, %v; want %d", pid, err, os.Getpid())
	}
	if err := WritePIDExclusive(12345); err == nil {
		t.Error("WritePIDExclusive should fail when PID file exists")
	}
	RemovePIDIf(99999)
	if _, err := os.Stat(path); err != nil {
		t.Error("RemovePIDIf with another PID deleted the file")
	}
	RemovePIDIf(os.Getpid())
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("RemovePIDIf did not delete matching PID file")
	}
	if !IsAlive(os.Getpid()) || IsAlive(99999999) {
		t.Error("IsAlive gave unexpected result")
	}
	if err := WritePID(99999999); err != nil {
		t.Fatal(err)
	}
	RemovePIDIfStale()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("RemovePIDIfStale did not remove dead PID")
	}
}

func TestHelperSleep(t *testing.T) {
	if os.Getenv("SAYFLOW_TEST_HELPER") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}

// startHelper launches this test binary under a name containing "sayflow" in a
// dedicated process group, so isSayflowProcess and KillProcessGroup behave as
// they do for a real --read session.
func startHelper(t *testing.T) *exec.Cmd {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(t.TempDir(), "sayflow-helper")
	if err := os.Symlink(exe, helper); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(helper, "-test.run=^TestHelperSleep$")
	cmd.Env = append(os.Environ(), "SAYFLOW_TEST_HELPER=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	return cmd
}

func TestKillProcessGroup(t *testing.T) {
	path := withTempPIDFile(t)
	cmd := startHelper(t)
	if err := WritePID(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if err := KillProcessGroup(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if IsAlive(cmd.Process.Pid) || cmd.ProcessState == nil {
		t.Fatal("helper process still alive after KillProcessGroup")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("KillProcessGroup did not remove PID file")
	}
}

func TestToggleStopsActiveSession(t *testing.T) {
	withTempPIDFile(t)
	cmd := startHelper(t)
	if err := WritePID(cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if err := Toggle(config.Default()); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if IsAlive(cmd.Process.Pid) || cmd.ProcessState == nil {
		t.Fatal("helper process still alive after Toggle stop")
	}
}

func TestEngineHotPoolAndSingleAplay(t *testing.T) {
	withTempPIDFile(t)
	piperBin, aplayBin, piperLog, aplayLog, aplayOut := installFakeTools(t)
	cfg := config.Default()
	cfg.PiperBin = piperBin
	cfg.AplayBin = aplayBin
	cfg.Languages = map[string]config.VoiceConfig{
		"es": {ModelPath: "/tmp/es.onnx", SampleRate: 22050},
		"en": {ModelPath: "/tmp/en.onnx", SampleRate: 22050},
	}
	e := New(cfg)
	defer e.Close()

	segments := []detector.Segment{
		{Lang: "es", Text: "Hola."},
		{Lang: "en", Text: "Hello."},
		{Lang: "es", Text: "Adiós."},
	}
	if err := e.SpeakSegments(segments); err != nil {
		t.Fatal(err)
	}
	e.Close() // drain aplay so output is fully flushed
	aLog, err := os.ReadFile(aplayLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(aLog), "START") != 1 {
		t.Fatalf("expected one aplay process, got:\n%s", aLog)
	}
	if !strings.Contains(string(aLog), "-q -B 500000 -r 22050 -f S16_LE -t raw -") {
		t.Fatalf("unexpected aplay arguments:\n%s", aLog)
	}
	pLog, err := os.ReadFile(piperLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(pLog), "START") != 2 {
		t.Fatalf("expected two Piper processes (es reused for third block), got:\n%s", pLog)
	}
	out, err := os.ReadFile(aplayOut)
	if err != nil {
		t.Fatal(err)
	}
	want := "PCM:Hola.\nPCM:Hello.\nPCM:Adiós.\n"
	if string(out) != want {
		t.Fatalf("aplay output = %q, want %q", out, want)
	}
}

func TestEngineRestartsAplayOnSampleRateChange(t *testing.T) {
	withTempPIDFile(t)
	piperBin, aplayBin, _, aplayLog, _ := installFakeTools(t)
	cfg := config.Default()
	cfg.PiperBin = piperBin
	cfg.AplayBin = aplayBin
	cfg.Languages = map[string]config.VoiceConfig{
		"es": {ModelPath: "/tmp/es.onnx", SampleRate: 22050},
		"de": {ModelPath: "/tmp/de.onnx", SampleRate: 16000},
	}
	e := New(cfg)
	defer e.Close()
	if err := e.SpeakSegments([]detector.Segment{
		{Lang: "es", Text: "Hola."},
		{Lang: "de", Text: "Hallo."},
	}); err != nil {
		t.Fatal(err)
	}
	aLog, err := os.ReadFile(aplayLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(aLog), "START") != 2 ||
		!strings.Contains(string(aLog), "-r 22050") ||
		!strings.Contains(string(aLog), "-r 16000") {
		t.Fatalf("expected aplay restart with new sample rate, got:\n%s", aLog)
	}
}

func TestSpeakTextAndMissingVoice(t *testing.T) {
	withTempPIDFile(t)
	piperBin, aplayBin, _, aplayLog, aplayOut := installFakeTools(t)
	cfg := config.Default()
	cfg.PiperBin = piperBin
	cfg.AplayBin = aplayBin
	cfg.Languages = map[string]config.VoiceConfig{
		"es": {ModelPath: "/tmp/es.onnx", SampleRate: 22050},
	}
	if err := SpeakText(cfg, "Frase de prueba.", "es"); err != nil {
		t.Fatal(err)
	}
	out, _ := os.ReadFile(aplayOut)
	if strings.TrimSpace(string(out)) != "PCM:Frase de prueba." {
		t.Fatalf("unexpected output: %q", out)
	}
	aLog, _ := os.ReadFile(aplayLog)
	if strings.Count(string(aLog), "START") != 1 {
		t.Fatalf("expected single aplay session: %s", aLog)
	}

	empty := New(config.Config{Languages: map[string]config.VoiceConfig{}})
	defer empty.Close()
	if err := empty.SpeakSegments([]detector.Segment{{Lang: "es", Text: "Hola"}}); err == nil {
		t.Fatal("expected error when no voices are configured")
	}
}
