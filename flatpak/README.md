# Flatpak

Files:

- `io.github.jamlfy.sayflow.yml`: Flatpak manifest (Freedesktop 25.08 + Go extension).
- `io.github.jamlfy.sayflow.desktop`: desktop entry.
- `io.github.jamlfy.sayflow.metainfo.xml`: AppStream metadata.

## Build

```bash
flatpak install flathub org.freedesktop.Platform//25.08 org.freedesktop.Sdk//25.08 org.freedesktop.Sdk.Extension.golang//25.08
flatpak-builder --user --install --force-clean build-dir flatpak/io.github.jamlfy.sayflow.yml
flatpak run io.github.jamlfy.sayflow
```

## Notes

- The manifest uses `build-args: --share=network` so `go build` can download modules. For Flathub submission, vendor Go dependencies and replace this with offline sources.
- Sayflow shells out to `piper` and `aplay`, and reads the clipboard. The manifest grants audio, Wayland/X11, network (voice downloads), and access to `~/.config/sayflow`, `~/.local/share/piper-voices`, and `~/.local/bin` (read-only) so an existing Piper install can be found.
- Clipboard access inside Flatpak depends on portal/backend behavior. If selection reading does not work in the sandbox, run the native binary or adjust permissions for your environment.
