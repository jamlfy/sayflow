# Copyright 2026 sayflow contributors
# SPDX-License-Identifier: Apache-2.0

GO      ?= go
BINARY  ?= sayflow
PREFIX  ?= $(HOME)/.local
TEST_FLAGS ?=

# Fyne's GUI driver needs OpenGL/X11/Wayland development headers.
# Tests/vet can run headless with -tags=ci (Fyne software/test driver), but the
# real desktop window requires a normal build (no -tags=ci).
FYNE_HEADERS := gl x11 xrandr xxf86vm xi xcursor xinerama xkbcommon wayland-client wayland-cursor wayland-egl
FYNE_HEADERS_OK := $(shell pkg-config --exists $(FYNE_HEADERS) 2>/dev/null && echo yes)

# Tags for headless targets (test/vet). Auto-falls back to "ci" when dev headers
# are missing so unit tests still run on minimal systems.
ifeq ($(strip $(FYNE_HEADERS_OK)),yes)
CI_TAGS ?=
else
CI_TAGS ?= ci
endif
CI_TAGS_FLAG := $(if $(strip $(CI_TAGS)),-tags=$(CI_TAGS),)

I18N_DOMAIN := sayflow
LOCALE_DIR  := locale
I18N_SOURCES := cmd/sayflow/main.go internal/ui/ui.go internal/engine/engine.go

.PHONY: all build run toggle install install-go test test-race vet fmt deps clean i18n-extract i18n-update i18n-compile screenshots

all: build

## Compila el binario ./sayflow (GUI real; requiere cabeceras de Fyne/OpenGL)
build:
	$(GO) build -o $(BINARY) ./cmd/sayflow

## Compila y abre la interfaz gráfica
run: build
	./$(BINARY)

## Compila y ejecuta el modo headless (iniciar/detener lectura)
toggle: build
	./$(BINARY) --toggle

## Instala el binario en $(PREFIX)/bin (por defecto ~/.local/bin)
install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BINARY) $(PREFIX)/bin/$(BINARY)
	install -d $(HOME)/.local/share/applications
	install -m 0644 flatpak/io.github.jamlfy.sayflow.desktop $(HOME)/.local/share/applications/io.github.jamlfy.sayflow.desktop

## Instala desde GitHub con Go (requiere Go y dependencias de Fyne)
install-go:
	$(GO) install github.com/jamlfy/sayflow/cmd/sayflow@latest

## Ejecuta los tests unitarios (usa -tags=ci automáticamente si faltan headers)
test:
	$(GO) test $(CI_TAGS_FLAG) $(TEST_FLAGS) ./...

## Ejecuta los tests con detector de carreras
test-race:
	$(GO) test -race $(CI_TAGS_FLAG) $(TEST_FLAGS) ./...

## Analiza el código con go vet
vet:
	$(GO) vet $(CI_TAGS_FLAG) ./...

## Formatea el código fuente
fmt:
	gofmt -w .

## Descarga las dependencias de Go
deps:
	$(GO) mod download

## Elimina el binario compilado
clean:
	rm -f $(BINARY)

## Genera capturas de la UI en docs/screenshots/ (requiere -tags=ci)
screenshots:
	SAYFLOW_GENERATE_SCREENSHOTS=1 $(GO) test $(CI_TAGS_FLAG) -run TestGenerateScreenshots -v ./internal/ui/

## Extrae los msgids a locale/sayflow.pot (requiere GNU gettext)
i18n-extract:
	xgettext --from-code=UTF-8 --language=C++ --keyword=T --keyword=N:1,2 \
		--package-name=$(I18N_DOMAIN) --package-version=1.0 --output=$(LOCALE_DIR)/$(I18N_DOMAIN).pot $(I18N_SOURCES)

## Sincroniza los .po con el plantilla .pot (requiere GNU gettext)
i18n-update: i18n-extract
	@for po in $(LOCALE_DIR)/*/LC_MESSAGES/$(I18N_DOMAIN).po; do \
		msgmerge --update --backup=none $$po $(LOCALE_DIR)/$(I18N_DOMAIN).pot; \
	done

## Compila los .po a .mo y valida su sintaxis (requiere GNU gettext)
i18n-compile:
	@for po in $(LOCALE_DIR)/*/LC_MESSAGES/$(I18N_DOMAIN).po; do \
		msgfmt --check --statistics --output-file=$${po%.po}.mo $$po; \
	done
