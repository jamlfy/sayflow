// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// sayflow is a Piper-based text-to-speech reader for Linux with a Fyne GUI and
// a headless --toggle mode driven by the current text selection.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/jamlfy/sayflow/internal/config"
	"github.com/jamlfy/sayflow/internal/engine"
	"github.com/jamlfy/sayflow/internal/i18n"
	"github.com/jamlfy/sayflow/internal/ui"
)

func main() {
	toggle := flag.Bool("toggle", false, "start or stop headless reading of the current selection")
	read := flag.Bool("read", false, "internal: run a single headless reading session")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, "sayflow:", err)
		os.Exit(1)
	}
	i18n.Init(cfg.UILang)

	switch {
	case *toggle:
		// Headless path: never initialize Fyne.
		if err := engine.Toggle(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "sayflow:", err)
			os.Exit(1)
		}
	case *read:
		if err := engine.RunHeadless(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "sayflow:", err)
			os.Exit(1)
		}
	default:
		ui.Run(cfg)
	}
}
