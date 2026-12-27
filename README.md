# sayflow

Lector de texto a voz (TTS) para Linux escrito en **Go puro** con interfaz gráfica **Fyne v2** (sin HTML, WebView ni Electron). Reproduce la selección de texto mediante **Piper** y **aplay**, con detección local de idioma (`whatlanggo`) y un modo headless controlado por atajo global (`sayflow --toggle`).

## Características

- **Dos pestañas en Fyne**: *Configuración* (velocidad, buffer, idiomas y prueba de voz) y *Descargar voces* (catálogo oficial de Hugging Face con progreso y registro automático).
- **Detección de idioma sin red**: restringida mediante *whitelist* a los idiomas configurados en `config.json`, con agrupación de oraciones consecutivas del mismo idioma para minimizar cambios de voz.
- **Audio sin cortes**: un único proceso `aplay` por sesión y un pool de procesos `piper` mantenidos en memoria para cambiar de idioma en caliente sin recargar el modelo `.onnx`. `aplay` solo se reinicia si el siguiente bloque tiene un `sample_rate` distinto.
- **Toggle limpio**: `sayflow --toggle` inicia o detiene la lectura usando `/tmp/sayflow.pid`, matando todo el grupo de procesos (lector + Piper + aplay).
- **Portapapeles en Wayland y X11**: `wl-paste --primary` / `wl-paste` en Wayland; `xclip` / `xsel` en X11.
- **Multi idioma con GNU gettext**: catálogos `.po` para español, inglés, francés, portugués y alemán; idioma detectado automáticamente del entorno y seleccionable en la pestaña Configuración.

## Requisitos

- Go 1.22 o superior
- [`piper`](https://github.com/rhasspy/piper) (`/home/jam/.local/bin/piper` por defecto, o configurable)
- `aplay` (paquete `alsa-utils`, `/usr/bin/aplay`)
- `wl-paste` (Wayland) y/o `xclip` / `xsel` (X11)
- Para compilar la GUI con el driver OpenGL de Fyne en Linux: `libgl1-mesa-dev`, `libxkbcommon-dev`, `libx11-dev`, `libxrandr-dev`, `libxi-dev`, `libxcursor-dev`, `libxinerama-dev`, `libxxf86vm-dev`, `libwayland-dev`. **No compiles con `-tags=ci` para ejecutar la interfaz**: el tag `ci` usa el driver de pruebas/headless de Fyne y el proceso termina sin abrir ventana. `make test`/`make vet` sí lo usan automáticamente cuando faltan cabeceras, porque los tests no necesitan una ventana real.
- Opcional: herramientas GNU gettext (`xgettext`, `msgmerge`, `msgfmt`) para actualizar o compilar los catálogos de traducción.

## Compilación e instalación

```bash
make build          # genera ./sayflow (detecta automáticamente los tags de Fyne)
make install        # copia el binario a ~/.local/bin/sayflow
make test           # ejecuta todos los tests unitarios
make vet            # go vet
make fmt            # gofmt -w .
make clean          # borra el binario
make i18n-extract   # regenera locale/sayflow.pot desde el código
make i18n-update    # actualiza los .po con msgmerge
make i18n-compile   # valida y compila los .po a .mo
```

También puedes compilar directamente:

```bash
go build -o sayflow .          # requiere las dependencias de desarrollo de Fyne
go build -tags ci -o sayflow . # renderer de software de Fyne
```

Variables del Makefile: `GO` (por defecto `go`), `FYNE_TAGS` (se autodetecta; puedes forzar `make build FYNE_TAGS=ci`), `PREFIX` (para `make install`, por defecto `~/.local`), `TEST_FLAGS`.

## Uso

### Interfaz gráfica

```bash
make run          # o ./sayflow
```

- **Configuración**: slider de velocidad (`--length_scale`, `0.5`–`2.0`), slider de buffer (`-B`, `100000`–`1000000` µs), idioma de la interfaz (*Automático* o idioma concreto), idioma por defecto, lista dinámica de idiomas con *Agregar idioma* (código ISO 639-1 + archivo `.onnx`), *Eliminar*, *Guardar* y *Probar voz*.
- **Descargar voces**: selector de familia (`es`, `en`, `fr`, `pt`, `de`, …), lista de voces del catálogo oficial con *Descargar* y barra de progreso. Al terminar, la voz se guarda en `voices_dir`, se registra en `config.json` y se refresca la pestaña de Configuración.

### Atajo global (headless)

```bash
./sayflow --toggle
```

- Si no hay lectura activa, lanza un proceso independiente que lee la selección actual, detecta idiomas y reproduce el texto.
- Si ya hay una lectura en curso, termina limpiamente el grupo de procesos y borra `/tmp/sayflow.pid`.

Ejemplo de atajo en GNOME:

```bash
gsettings set org.gnome.settings-daemon.plugins.media-keys custom-keybindings "['/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/']"
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ name 'sayflow toggle'
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ command '/home/jam/.local/bin/sayflow --toggle'
gsettings set org.gnome.settings-daemon.plugins.media-keys.custom-keybinding:/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings/sayflow/ binding '<Super>r'
```

En Sway / Hyprland:

```conf
bindsym $mod+r exec ~/.local/bin/sayflow --toggle
```

## Configuración

Se guarda en `~/.config/sayflow/config.json` (escritura atómica):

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

| Campo | Descripción | Valor por defecto |
|---|---|---|
| `speed` | `--length_scale` de Piper (menor = más rápido) | `0.85` |
| `buffer_us` | `-B` de aplay en microsegundos | `500000` (0,5 s) |
| `piper_bin` | Ruta al ejecutable de Piper | `/home/jam/.local/bin/piper` |
| `aplay_bin` | Ruta a `aplay` | `/usr/bin/aplay` |
| `voices_dir` | Directorio de modelos `.onnx` | `~/.local/share/piper-voices` |
| `default_lang` | Idioma usado cuando no se detecta ninguno | `"es"` |
| `ui_lang` | Idioma de la interfaz y mensajes (`""` = automático desde el entorno) | `""` |
| `languages` | Mapa `código ISO 639-1 → {model_path, sample_rate}` | voces detectadas en `voices_dir` |

Si `sample_rate` es `0` o no está presente, se lee automáticamente del archivo `.onnx.json` vecino (`audio.sample_rate`).

## Arquitectura

```
sayflow/
├── main.go                       # --toggle / --read (headless) vs GUI Fyne
├── ui.go                         # Ventana Fyne con 2 pestañas
└── internal/
    ├── config/config.go          # config.json y lectura de sample_rate
    ├── clipboard/clipboard.go    # selección Wayland / X11
    ├── detector/detector.go      # limpieza PDF, split y agrupación por idioma
    ├── engine/engine.go          # pool Piper + aplay único + PID file / toggle
    ├── i18n/i18n.go              # integración GNU gettext y detección de locale
    └── models/downloader.go      # catálogo HF + descarga atómica con progreso
locale/
├── sayflow.pot                   # plantilla de msgids extraída con xgettext
└── <lang>/LC_MESSAGES/sayflow.po # catálogos: es, fr, pt, de (en = msgids)
```

**Sincronización del motor:** cada Piper se lanza con `--output-raw --debug`. Después de cada bloque de texto se envía una línea centinela de solo puntuación (`.......... ..........`), que Piper registra en stderr como `phonemes=[]` sin producir PCM. Esperar ese log garantiza que todo el audio del bloque ya entró en el pipe compartido de `aplay` antes de permitir que escriba otro Piper, evitando solapamientos sin recurrir a timeouts heurísticos. Si una versión de Piper no emitiera ese log, hay un fallback con timeout que reinicia la voz.

## Internacionalización (GNU gettext)

Los textos del código fuente están en inglés y se marcan con `i18n.T("...")` / `i18n.N("...", "...", n)`, que envuelven `gotext` (implementación Go de gettext). Los catálogos viven en `locale/<lang>/LC_MESSAGES/sayflow.po` y se cargan directamente desde `.po` (no hace falta compilar `.mo` para ejecutar la app).

- **Idioma activo**: si `ui_lang` está configurado, se usa ese; si no, se sigue el orden de gettext `LANGUAGE` → `LC_ALL` → `LC_MESSAGES` → `LANG` (por ejemplo `es_CO.UTF-8` usa el catálogo `es`, y si no hay coincidencia se muestran los msgids en inglés).
- **Cambio en caliente**: elegir otro idioma en *Idioma de la interfaz* guarda `ui_lang`, reconfigura gettext y reconstruye la ventana sin reiniciar. También se sincroniza `LANGUAGE` y se completan los bundles internos de Fyne (p. ej. el marcador «(Select one)» de `widget.Select`, ausente en los catálogos base de Fyne v2.8.5) para evitar avisos de traducción en consola.
- **Directorio de catálogos**: se busca en `SAYFLOW_LOCALES` (override), junto al binario (`locale/`), en el directorio actual, `~/.local/share/locale`, `/usr/local/share/locale` y `/usr/share/locale`.
- **Añadir un idioma**: `mkdir -p locale/it/LC_MESSAGES && msginit -i locale/sayflow.pot -o locale/it/LC_MESSAGES/sayflow.po -l it`, traducir los `msgstr` y ejecutar `make i18n-compile` para validar. Para regenerar la plantilla tras modificar cadenas: `make i18n-update`.

## Solución de problemas

- **No se reproduce nada en Wayland**: comprueba `wl-paste --primary` tras seleccionar texto. Algunos compositores requieren copiar al portapapeles (`Ctrl+C`) para que `wl-paste` sin `--primary` tenga contenido.
- **Error de ALSA / «device busy»**: si usas PipeWire o PulseAudio, asegúrate de que el dispositivo `default` de ALSA esté disponible (`aplay -l`, `pactl info`).
- **No se detecta un idioma**: el whitelist solo incluye los idiomas presentes en `languages`; agrega o descarga una voz para ese idioma.
- **Logs del modo headless**: se escriben en `~/.config/sayflow/session.log`.

## Licencia

Licenciado bajo **Apache License 2.0** (`SPDX-License-Identifier: Apache-2.0`). Consulta el texto completo en [`LICENSE`](LICENSE).

## Tests

```bash
make test         # go test ./...
make test-race    # go test -race ./...
```

Los tests son herméticos: usan `t.TempDir()`, servidores `httptest`, scripts simulados de `wl-paste`/`xclip`/`piper`/`aplay` y un PID file temporal, sin depender de hardware de audio ni de conexión a Hugging Face.
