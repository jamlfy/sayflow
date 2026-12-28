// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package engine manages the Piper process pool, the single aplay output pipe
// and the headless --toggle lifecycle.
package engine

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jamlfy/sayflow/internal/clipboard"
	"github.com/jamlfy/sayflow/internal/config"
	"github.com/jamlfy/sayflow/internal/detector"
	"github.com/jamlfy/sayflow/internal/i18n"
)

// PIDFile holds the PID of the active headless reader process group leader.
var PIDFile = "/tmp/sayflow.pid"

// sentinel is a punctuation-only line: Piper logs it with --debug (phonemes=[])
// but produces zero PCM bytes. It acts as an exact "audio flushed" barrier.
const sentinel = ".......... .........."

const sentinelTimeout = 10 * time.Minute

type piperProc struct {
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	sentinelCh chan struct{}
	done       chan error
	sampleRate int
}

type Engine struct {
	cfg        config.Config
	aplay      *exec.Cmd
	aplayIn    *os.File
	aplayDone  chan error
	pipers     map[string]*piperProc
	sampleRate int

	stopOnce sync.Once
	stopCh   chan struct{}
	closed   bool
	ownsPID  bool
}

var (
	activeMu sync.Mutex
	active   *Engine
)

// New creates a reading session for cfg. Call Close when finished.
func New(cfg config.Config) *Engine {
	return &Engine{
		cfg:       cfg,
		pipers:    make(map[string]*piperProc),
		aplayDone: make(chan error, 1),
		stopCh:    make(chan struct{}),
	}
}

// SetActive registers the engine so signal handlers can stop it cleanly.
func SetActive(e *Engine) {
	activeMu.Lock()
	active = e
	activeMu.Unlock()
}

// Stop aborts the current reading session and releases all child processes.
func Stop() {
	activeMu.Lock()
	e := active
	active = nil
	activeMu.Unlock()
	if e != nil {
		e.Abort()
	}
}

// Toggle starts a detached headless reading session or stops the active one.
// It never initializes Fyne.
func Toggle(cfg config.Config) error {
	if pid, err := ReadPID(); err == nil && pid > 0 && IsAlive(pid) && isSayflowProcess(pid) {
		if err := KillProcessGroup(pid); err != nil {
			return fmt.Errorf("stop active reading: %w", err)
		}
		fmt.Println(i18n.T("sayflow: reading stopped"))
		return nil
	}
	// Remove a stale PID file before starting a new session.
	RemovePIDIfStale()

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("executable path: %w", err)
	}

	dir, err := config.Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	logFile, err := os.OpenFile(filepath.Join(dir, "session.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open session log: %w", err)
	}
	defer logFile.Close()

	cmd := exec.Command(exe, "--read")
	cmd.Dir = dir
	cmd.Stdin = nil // /dev/null
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start reader: %w", err)
	}
	pid := cmd.Process.Pid
	if err := WritePIDExclusive(pid); err != nil {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = cmd.Process.Release()
		return fmt.Errorf("another session is already active: %w", err)
	}
	_ = cmd.Process.Release()
	fmt.Println(i18n.T("sayflow: reading selection (--toggle to stop)"))
	return nil
}

// RunHeadless performs one complete read: clipboard -> detection -> audio.
func RunHeadless(cfg config.Config) error {
	pid := os.Getpid()
	if err := WritePID(pid); err != nil {
		return fmt.Errorf("write pid file: %w", err)
	}
	e := New(cfg)
	e.ownsPID = true
	SetActive(e)
	defer func() {
		e.Close()
		RemovePIDIf(pid)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(sigCh)
	go func() {
		<-sigCh
		e.Abort()
		os.Exit(0)
	}()

	text, err := clipboard.Read()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T("clipboard"), err)
	}
	segments := detector.SegmentText(text, cfg.SortedLanguages(), cfg.DefaultLang)
	if len(segments) == 0 {
		return errors.New(i18n.T("no speakable text found"))
	}
	return e.SpeakSegments(segments)
}

// SpeakText speaks a single phrase using the given language (or the default one).
func SpeakText(cfg config.Config, text, lang string) error {
	if lang == "" {
		lang = cfg.DefaultLang
	}
	e := New(cfg)
	defer e.Close()
	return e.SpeakSegments([]detector.Segment{{Lang: lang, Text: text}})
}

// SpeakSegments plays all segments through one aplay instance and a hot Piper pool.
func (e *Engine) SpeakSegments(segments []detector.Segment) error {
	if len(e.cfg.Languages) == 0 {
		return errors.New(i18n.T("no voices configured: add or download a voice first"))
	}
	for i, seg := range segments {
		select {
		case <-e.stopCh:
			return nil
		default:
		}
		if strings.TrimSpace(seg.Text) == "" {
			continue
		}
		if err := e.speakSegment(seg); err != nil {
			if i == 0 {
				return err
			}
			log.Printf("sayflow: %v", err)
		}
	}
	return nil
}

func (e *Engine) speakSegment(seg detector.Segment) error {
	voice, err := e.resolveVoice(seg.Lang)
	if err != nil {
		return err
	}
	if err := e.ensureAplay(voice.SampleRate); err != nil {
		return err
	}
	p, err := e.getPiper(seg.Lang, voice)
	if err != nil {
		return err
	}

	lines := strings.Join(strings.Fields(strings.ReplaceAll(seg.Text, "\n", " ")), " ")
	chunks := splitForPiper(lines)
	for _, chunk := range chunks {
		chunk = strings.TrimSpace(chunk)
		if chunk == "" {
			continue
		}
		select {
		case <-e.stopCh:
			return nil
		default:
		}

		// Drain any stale barrier notification before sending the next chunk.
		select {
		case <-p.sentinelCh:
		default:
		}

		if _, err := io.WriteString(p.stdin, chunk+"\n"+sentinel+"\n"); err != nil {
			e.dropPiper(seg.Lang)
			return fmt.Errorf("write to piper (%s): %w", seg.Lang, err)
		}

		// Wait until Piper has logged the sentinel, meaning all PCM of this
		// chunk has already been written into the shared aplay stdin pipe.
		timeout := 2*time.Minute + time.Duration(len(chunk)/10)*time.Second
		timer := time.NewTimer(timeout)
		select {
		case <-e.stopCh:
			timer.Stop()
			return nil
		case _, ok := <-p.sentinelCh:
			timer.Stop()
			if !ok {
				e.dropPiper(seg.Lang)
				return fmt.Errorf("piper (%s) exited while speaking", seg.Lang)
			}
		case <-timer.C:
			e.dropPiper(seg.Lang)
			return fmt.Errorf("piper (%s) timed out waiting for audio block", seg.Lang)
		}
	}
	return nil
}

func splitForPiper(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	runes := []rune(text)
	const maxChunk = 1000
	var parts []string
	start := 0
	lastBoundary := -1
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '.' || r == '!' || r == '?' || r == ':' || r == ';' {
			if i+1 == len(runes) || runes[i+1] == ' ' {
				lastBoundary = i + 1
			}
		}
		size := i + 1 - start
		if size >= maxChunk {
			cut := lastBoundary
			if cut <= start {
				// No punctuation boundary found; cut at whitespace.
				cut = -1
				for j := i; j > start; j-- {
					if runes[j] == ' ' {
						cut = j
						break
					}
				}
				if cut <= start {
					cut = i + 1
				}
			}
			part := strings.TrimSpace(string(runes[start:cut]))
			if part != "" {
				parts = append(parts, part)
			}
			start = cut
			for start < len(runes) && runes[start] == ' ' {
				start++
			}
			i = start - 1
			lastBoundary = -1
		}
	}
	if start < len(runes) {
		part := strings.TrimSpace(string(runes[start:]))
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return []string{text}
	}
	return parts
}

func (e *Engine) resolveVoice(lang string) (config.VoiceConfig, error) {
	voice, ok := e.cfg.Languages[lang]
	if !ok || voice.ModelPath == "" {
		for key, v := range e.cfg.Languages {
			if detector.NormalizeCode(key) == detector.NormalizeCode(lang) {
				voice, ok = v, true
				break
			}
		}
	}
	if !ok || voice.ModelPath == "" {
		return voice, errors.New(i18n.T("no voice configured for language %q", lang))
	}
	if voice.SampleRate <= 0 {
		if sr, err := config.SampleRateFromModel(voice.ModelPath); err == nil {
			voice.SampleRate = sr
		}
	}
	if voice.SampleRate <= 0 {
		voice.SampleRate = 22050
	}
	return voice, nil
}

// ensureAplay keeps a single aplay process open; it is only restarted when the
// sample rate of the next language differs from the current one.
func (e *Engine) ensureAplay(rate int) error {
	if e.aplay != nil && e.sampleRate == rate {
		return nil
	}
	if e.aplay != nil {
		e.closePipers()
		if err := e.closeAplay(true); err != nil {
			log.Printf("sayflow: aplay shutdown: %v", err)
		}
	}
	return e.startAplay(rate)
}

func (e *Engine) startAplay(rate int) error {
	bin := e.aplayBin()
	args := []string{
		"-q",
		"-B", strconv.Itoa(e.cfg.BufferUS),
		"-r", strconv.Itoa(rate),
		"-f", "S16_LE",
		"-t", "raw",
		"-",
	}
	cmd := exec.Command(bin, args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("aplay stdin pipe: %w", err)
	}
	inFile, ok := in.(*os.File)
	if !ok {
		_ = in.Close()
		return errors.New("aplay stdin pipe is not an OS file")
	}
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = in.Close()
		return fmt.Errorf("start %s: %w", bin, err)
	}
	e.aplay = cmd
	e.aplayIn = inFile
	e.sampleRate = rate
	e.aplayDone = make(chan error, 1)
	go func() { e.aplayDone <- cmd.Wait() }()
	return nil
}

func (e *Engine) closeAplay(drain bool) error {
	if e.aplay == nil {
		return nil
	}
	if e.aplayIn != nil {
		_ = e.aplayIn.Close()
		e.aplayIn = nil
	}
	var err error
	if drain {
		// Let aplay play all buffered audio. No short timeout: long texts can
		// legitimately take minutes to drain.
		err = <-e.aplayDone
	} else {
		select {
		case err = <-e.aplayDone:
		case <-time.After(500 * time.Millisecond):
			_ = e.aplay.Process.Kill()
			err = <-e.aplayDone
		}
	}
	e.aplay = nil
	e.sampleRate = 0
	return err
}

func (e *Engine) getPiper(lang string, voice config.VoiceConfig) (*piperProc, error) {
	if p, ok := e.pipers[lang]; ok && p.cmd.ProcessState == nil {
		return p, nil
	}

	bin := e.piperBin()
	args := []string{
		"--model", voice.ModelPath,
		"--length_scale", strconv.FormatFloat(e.cfg.Speed, 'f', -1, 64),
		"--output-raw",
		"--debug",
	}
	cmd := exec.Command(bin, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("piper stdin pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("piper stderr pipe: %w", err)
	}
	// Child inherits aplay's stdin write end directly; the parent keeps it open
	// so that individual Piper processes can exit without closing aplay.
	cmd.Stdout = e.aplayIn
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}

	p := &piperProc{
		cmd:        cmd,
		stdin:      stdin,
		sentinelCh: make(chan struct{}, 1),
		done:       make(chan error, 1),
		sampleRate: voice.SampleRate,
	}
	go func() {
		reader := bufio.NewReaderSize(stderr, 64*1024)
		marker := []byte("text=" + sentinel + ", phonemes=[]")
		for {
			line, err := reader.ReadSlice('\n')
			if len(line) > 0 && bytes.Contains(line, marker) {
				select {
				case p.sentinelCh <- struct{}{}:
				default:
				}
			}
			if err != nil {
				if err == bufio.ErrBufferFull {
					// Line longer than buffer (happens when piper logs the full
					// input text); keep scanning for the marker in next chunks.
					continue
				}
				break
			}
		}
		close(p.sentinelCh)
		// StderrPipe must be fully drained before Wait.
		_, _ = io.Copy(io.Discard, stderr)
		p.done <- cmd.Wait()
	}()

	e.pipers[lang] = p
	return p, nil
}

func (e *Engine) dropPiper(lang string) {
	p, ok := e.pipers[lang]
	if !ok {
		return
	}
	delete(e.pipers, lang)
	_ = p.stdin.Close()
	select {
	case <-p.done:
	case <-time.After(1 * time.Second):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

func (e *Engine) closePipers() {
	for lang := range e.pipers {
		e.dropPiper(lang)
	}
}

// Close drains audio gracefully: waits for aplay to finish playing buffered audio.
func (e *Engine) Close() {
	e.shutdown(true)
}

// Abort stops playback immediately.
func (e *Engine) Abort() {
	e.shutdown(false)
}

func (e *Engine) shutdown(drain bool) {
	if e.closed {
		return
	}
	e.closed = true
	e.stopOnce.Do(func() { close(e.stopCh) })
	e.closePipers()
	_ = e.closeAplay(drain)
	if e.ownsPID {
		RemovePIDIf(os.Getpid())
	}
}

func (e *Engine) piperBin() string {
	if _, err := os.Stat(e.cfg.PiperBin); err == nil {
		return e.cfg.PiperBin
	}
	if path, err := exec.LookPath("piper"); err == nil {
		return path
	}
	return e.cfg.PiperBin
}

func (e *Engine) aplayBin() string {
	if _, err := os.Stat(e.cfg.AplayBin); err == nil {
		return e.cfg.AplayBin
	}
	if path, err := exec.LookPath("aplay"); err == nil {
		return path
	}
	return e.cfg.AplayBin
}

// --- PID file helpers ---

// ReadPID returns the PID stored in /tmp/sayflow.pid.
func ReadPID() (int, error) {
	data, err := os.ReadFile(PIDFile)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, errors.New("invalid pid file")
	}
	return pid, nil
}

// WritePID writes our PID to the PID file.
func WritePID(pid int) error {
	return os.WriteFile(PIDFile, []byte(strconv.Itoa(pid)+"\n"), 0o644)
}

// WritePIDExclusive creates the PID file only if no active session owns it.
func WritePIDExclusive(pid int) error {
	f, err := os.OpenFile(PIDFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%d\n", pid)
	return err
}

// IsAlive reports whether a process with the given PID is still running
// (zombies waiting to be reaped are considered dead).
func IsAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	return !isZombie(pid)
}

func isZombie(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	s := string(data)
	i := strings.LastIndex(s, ")")
	return i >= 0 && i+2 < len(s) && s[i+2] == 'Z'
}

// RemovePIDIf removes the PID file only when it still contains pid.
func RemovePIDIf(pid int) {
	cur, err := ReadPID()
	if err == nil && cur == pid {
		_ = os.Remove(PIDFile)
	}
}

// RemovePIDIfStale removes the PID file when its process is no longer alive.
func RemovePIDIfStale() {
	pid, err := ReadPID()
	if err != nil || !IsAlive(pid) || !isSayflowProcess(pid) {
		_ = os.Remove(PIDFile)
	}
}

func isSayflowProcess(pid int) bool {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "sayflow")
}

// KillProcessGroup terminates the reader and all of its children (piper, aplay).
func KillProcessGroup(pid int) error {
	// The reader was started with Setpgid: true, so -pid targets the whole group.
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !IsAlive(pid) {
			RemovePIDIf(pid)
			return nil
		}
		time.Sleep(25 * time.Millisecond)
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = syscall.Kill(pid, syscall.SIGKILL)
	time.Sleep(50 * time.Millisecond)
	RemovePIDIf(pid)
	return nil
}
