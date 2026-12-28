# sayflow

![sayflow - settings](docs/screenshots/configuracion.png)

A pure Go text-to-speech (TTS) reader for Linux with a native **Fyne v2** desktop UI (no HTML, no WebView, no Electron). It reads the current text selection using **Piper** and **aplay**, with local language detection (`whatlanggo`) and a global hotkey-friendly headless mode (`sayflow --toggle`).

## Screenshots

| Settings | Languages and voices | Download voices |
|---|---|---|
| ![Settings](docs/screenshots/configuracion.png) | ![Languages and voices](docs/screenshots/idiomas.png) | ![Download voices](docs/screenshots/descargar-voces.png) |

## Features

- **Two Fyne tabs**: *Settings* (speed, buffer, languages, and voice testing) and *Download voices* (official Hugging Face catalog with progress and automatic registration).
- **Offline language detection**: restricted by a whitelist to the languages configured in `config.json`, grouping consecutive same-language sentences to minimize voice switches.
- **Gapless playback**: a single `aplay` process per reading session and a pool of in-memory `piper` processes for hot language switching without reloading `.onnx` models. `aplay` is restarted only when the next language block uses a different `sample_rate`.
- **Clean toggle**: `sayflow --toggle` starts or stops reading using `/tmp/sayflow.pid`, killing the whole process group (reader + Piper + aplay).
- **Wayland and X11 clipboard support**: `wl-paste --primary` / `wl-paste` on Wayland; `xclip` / `xsel` on X11.
- **Multilingual UI with GNU gettext**: `.po` catalogs for Spanish, English, French, Portuguese, and German; language is auto-detected from the environment and can be selected in Settings.

## Requirements

- Go 1.22+
- [`piper`](https://github.com/rhasspy/piper) (default: `/home/jam/.local/bin/piper`, configurable)
- `aplay` (`alsa-utils` package, default: `/usr/bin/aplay`)
- `wl-paste` (Wayland) and/or `xclip` / `xsel` (X11)
- To build the GUI with Fyne's OpenGL driver on Linux: `libgl1-mesa-dev`, `libxkbcommon-dev`, `libx11-dev`, `libxrandr-dev`, `libxi-dev`, `libxcursor-dev`, `libxinerama-dev`, `libxxf86vm-dev`, `libwayland-dev`. **Do not build with `-tags=ci` to run the desktop UI**: the `ci` tag uses Fyne's headless/test driver and the process exits without opening a window. `make test`/`make vet` use it automatically when dev headers are missing because tests do not need a real window.
- Optional: GNU gettext tools (`xgettext`, `msgmerge`, `msgfmt`) to update or compile translation catalogs.

## Build and install

Quick install (after cloning):

```bash
make install
```

This builds `sayflow` and installs it to `~/.local/bin/sayflow` (make sure `~/.local/bin` is in your `PATH`), and also installs the desktop entry.

You can also install with Go:

```bash
go install github.com/jamlfy/sayflow/cmd/sayflow@latest
```

Or build manually:

```bash
make build          # builds ./sayflow
make test           # runs unit tests
make vet            # go vet
make fmt            # gofmt -w .
make clean          # removes the binary
make i18n-extract   # regenerates locale/sayflow.pot from source
make i18n-update    # updates .po files with msgmerge
make i18n-compile   # validates and compiles .po files to .mo
```

Direct Go build:

```bash
go build -o sayflow ./cmd/sayflow
```

Makefile variables: `GO` (default `go`), `PREFIX` (default `~/.local`), `TEST_FLAGS`.

## Usage

### Desktop UI

```bash
make run          # or ./sayflow
```

- **Settings**: reading speed slider (`--length_scale`, `0.5`–`2.0`), audio buffer slider (`-B`, `100000`–`1000000` µs), interface language (*Auto* or a specific language), per-language voice selector, star button to mark the default language, *Add language* (ISO 639-1 code + `.onnx` file), *Remove*, *Save*, and *Test voice*.
- **Download voices**: language family selector (`es`, `en`, `fr`, `pt`, `de`, ...), official catalog voice list with *Download* and a progress bar. When a download finishes, the voice is saved to `voices_dir`, registered in `config.json`, and the Settings tab is refreshed. Installed voices show a *Test voice* button instead of *Download*.

### Global hotkey (headless)

```bash
./sayflow --toggle
```

- If no reading session is active, it launches a detached process that reads the current selection, detects languages, and plays the text.
- If a reading session is already active, it cleanly stops the process group and removes `/tmp/sayflow.pid`.
- **The same shortcut starts and stops**: first press starts, next press stops.

You can also stop explicitly:

```bash
./sayflow --stop
```

GNOME shortcut example:

```bash
gsettings set org.gnome.settings-daemon.plugins.media-keys custom-keybindings "['/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/']"
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ name 'sayflow toggle'
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ command '/home/jam/.local/bin/sayflow --toggle'
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ binding '<Primary><Shift>o'
```

Sway / Hyprland:

```conf
bindsym Ctrl+Shift+o exec ~/.local/bin/sayflow --toggle
# Optional: dedicated stop shortcut
bindsym Ctrl+Shift+p exec ~/.local/bin/sayflow --stop
```

## Configuration

Stored in `~/.config/sayflow/config.json` (atomic write):

```json
{
  "speed": 0.85,
  "buffer_us": 500000,
  "piper_bin": "/home/jam/.local/bin/piper",
  "aplay_bin": "/usr/bin/aplay",
  "voices_dir": "/home/jam/.local/share/piper-voices",
  "default_lang": "es",
  "ui_lang": "",
  "languages": {
    "es": {
      "model_path": "/home/jam/.local/share/piper-voices/es_ES-davefx-medium.onnx",
      "sample_rate": 22050
    }
  }
}
```

| Field | Description | Default |
|---|---|---|
| `speed` | Piper `--length_scale` (lower = faster) | `0.85` |
| `buffer_us` | aplay `-B` buffer in microseconds | `500000` (0.5 s) |
| `piper_bin` | Path to the Piper binary | `/home/jam/.local/bin/piper` |
| `aplay_bin` | Path to `aplay` | `/usr/bin/aplay` |
| `voices_dir` | Directory containing `.onnx` models | `~/.local/share/piper-voices` |
| `default_lang` | Language used when detection has no match | `"es"` |
| `ui_lang` | UI/message language (`""` = auto-detect from environment) | `""` |
| `languages` | Map `ISO 639-1 code → {model_path, sample_rate}` | voices detected in `voices_dir` |

If `sample_rate` is `0` or missing, it is read automatically from the adjacent `.onnx.json` file (`audio.sample_rate`).

## Architecture

```text
sayflow/
├── cmd/
│   └── sayflow/
│       └── main.go               # entrypoint: --toggle / --stop / --read vs GUI
├── internal/
│   ├── ui/
│   │   └── ui.go                 # Fyne window with 2 tabs
│   ├── config/config.go          # config.json and sample_rate loading
│   ├── clipboard/clipboard.go    # Wayland / X11 selection
│   ├── detector/detector.go      # PDF cleanup, sentence split, language grouping
│   ├── engine/engine.go          # Piper pool + single aplay + PID file / toggle
│   ├── i18n/i18n.go              # GNU gettext integration and locale detection
│   └── models/downloader.go      # Hugging Face catalog + atomic download with progress
├── locale/
│   ├── sayflow.pot               # msgid template extracted with xgettext
│   └── <lang>/LC_MESSAGES/
│       └── sayflow.po            # catalogs: es, fr, pt, de (en = msgids)
└── docs/
    └── screenshots/              # README screenshots
```

**Engine synchronization:** each Piper process is started with `--output-raw --debug`. After each text chunk, a punctuation-only sentinel line (`.......... ..........`) is sent; Piper logs it to stderr as `phonemes=[]` and produces zero PCM. Waiting for that log guarantees all chunk PCM was written to the shared `aplay` stdin pipe before another Piper writes, avoiding overlap without heuristic timeouts.

## Internationalization (GNU gettext)

Source strings are in English and wrapped with `i18n.T("...")` / `i18n.N("...", "...", n)`, backed by `gotext` (a Go gettext implementation). Catalogs live in `locale/<lang>/LC_MESSAGES/sayflow.po` and are loaded directly from `.po` files (no `.mo` compilation required to run the app).

- **Active language**: uses `ui_lang` when configured; otherwise follows gettext precedence `LANGUAGE` → `LC_ALL` → `LC_MESSAGES` → `LANG` (for example `es_CO.UTF-8` uses the `es` catalog; unknown locales fall back to English msgids).
- **Live switch**: changing *Interface language* in Settings saves `ui_lang`, reconfigures gettext, and rebuilds the window without restarting.
- **Catalog lookup**: `SAYFLOW_LOCALES` (override), next to the binary (`locale/`), current directory, `~/.local/share/locale`, `/usr/local/share/locale`, `/usr/share/locale`.
- **Add a language**: `mkdir -p locale/it/LC_MESSAGES && msginit -i locale/sayflow.pot -o locale/it/LC_MESSAGES/sayflow.po -l it`, translate `msgstr` entries, then run `make i18n-compile` to validate.

## Troubleshooting

- **No audio on Wayland**: check `wl-paste --primary` after selecting text. Some compositors require copying to the clipboard (`Ctrl+C`) so `wl-paste` (without `--primary`) has content.
- **ALSA / “device busy”**: if you use PipeWire or PulseAudio, make sure the ALSA `default` device is available (`aplay -l`, `pactl info`).
- **A language is not detected**: the whitelist only includes languages present in `languages`; add or download a voice for that language.
- **Headless mode logs**: written to `~/.config/sayflow/session.log`.

## License

Licensed under the **Apache License 2.0** (`SPDX-License-Identifier: Apache-2.0`). See [`LICENSE`](LICENSE).

## Tests

```bash
make test         # go test ./...
make test-race    # go test -race ./...
```

Tests are hermetic: they use `t.TempDir()`, `httptest` servers, fake `wl-paste`/`xclip`/`piper`/`aplay` scripts, and a temporary PID file, with no dependency on audio hardware or Hugging Face connectivity.

## CI / Automation

GitHub Actions workflows in `.github/workflows/`:

- `ci.yml`: runs formatting check, `make vet`, `make test`, and a CI-safe build on pushes/PRs.
- `release.yml`: builds a Linux release binary on `v*` tags and publishes a GitHub Release artifact.
- `screenshots.yml`: regenerates UI screenshots (`make screenshots`) and uploads them as artifacts (and commits updates on main).
- `flatpak.yml`: builds the Flatpak manifest.

Generate screenshots locally:

```bash
make screenshots
```
