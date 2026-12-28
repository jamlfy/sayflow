# Flatpak

Files:

- `io.github.jamlfy.sayflow.yml`: Flatpak manifest (Freedesktop 25.08 + Go extension).
- `io.github.jamlfy.sayflow.desktop`: desktop entry.
- `io.github.jamlfy.sayflow.metainfo.xml`: AppStream metadata.
- `io.github.jamlfy.sayflow.svg`: app icon.

## Build locally

```bash
flatpak install --user flathub org.freedesktop.Platform//25.08 org.freedesktop.Sdk//25.08 org.freedesktop.Sdk.Extension.golang//25.08
flatpak-builder --user --install --force-clean build-dir flatpak/io.github.jamlfy.sayflow.yml
flatpak run io.github.jamlfy.sayflow
```

## Notes

- The build uses vendored Go dependencies (`go mod vendor`) so it does not need network access during `flatpak-builder`.
- Sayflow shells out to `piper` and `aplay`, and reads the clipboard. The manifest grants audio, Wayland/X11, network (voice downloads), and access to `~/.config/sayflow`, `~/.local/share/piper-voices`, and `~/.local/bin` (read-only) so an existing Piper install can be found.
- Clipboard access inside Flatpak depends on portal/backend behavior. If selection reading does not work in the sandbox, run the native binary or adjust permissions for your environment.

## Flathub publishing (summary)

1. Make sure the app builds cleanly with `flatpak-builder` and passes AppStream validation.
2. Keep the app ID as `io.github.jamlfy.sayflow` (matches the GitHub repository owner).
3. Fork https://github.com/flathub/flathub and create a PR following Flathub's submission process (new app submission).
4. Submit the manifest from this `flatpak/` directory (or a repo containing it) as requested by Flathub review.
5. Ensure Go dependencies remain vendored/offline for the build.
