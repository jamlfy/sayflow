// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	fynelang "fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/jamlfy/sayflow/internal/config"
	"github.com/jamlfy/sayflow/internal/detector"
	"github.com/jamlfy/sayflow/internal/engine"
	"github.com/jamlfy/sayflow/internal/i18n"
	"github.com/jamlfy/sayflow/internal/models"
)

type uiApp struct {
	fyneApp fyne.App
	window  fyne.Window
	cfg     config.Config

	speedSlider  *widget.Slider
	speedLabel   *widget.Label
	bufferSlider *widget.Slider
	bufferLabel  *widget.Label
	uiLangSelect *widget.Select
	langChoices  map[string]string // label -> language code (""/auto)
	langBox      *fyne.Container
	status       *widget.Label

	catalog        models.Catalog
	catalogLoaded  bool
	selectedFamily string
	familySelect   *widget.Select
	voicesBox      *fyne.Container
	voicesStatus   *widget.Label
}

func Run(cfg config.Config) {
	// Make Fyne's own widget strings follow the configured UI language too.
	if cfg.UILang != "" {
		_ = os.Setenv("LANGUAGE", cfg.UILang)
	}
	registerFyneTranslations()
	a := app.NewWithID("sayflow")
	w := a.NewWindow("sayflow")
	u := &uiApp{fyneApp: a, window: w, cfg: cfg}
	w.SetContent(u.buildContent())
	w.Resize(fyne.NewSize(860, 640))
	w.CenterOnScreen()
	w.ShowAndRun()
}

// registerFyneTranslations adds the "(Select one)" placeholder used by
// widget.Select, which is missing from Fyne's built-in non-English bundles.
func registerFyneTranslations() {
	selectOne := map[string]string{
		"en":    "(Select one)",
		"es":    "(Seleccionar uno)",
		"fr":    "(Sélectionner un élément)",
		"pt":    "(Selecionar um item)",
		"pt_BR": "(Selecionar um item)",
		"de":    "(Bitte auswählen)",
	}
	for code, text := range selectOne {
		data, err := json.Marshal(map[string]string{"(Select one)": text})
		if err != nil {
			continue
		}
		_ = fynelang.AddTranslations(fyne.NewStaticResource(code+".json", data))
	}
}

func (u *uiApp) buildContent() fyne.CanvasObject {
	tabs := container.NewAppTabs(
		container.NewTabItem(i18n.T("Settings"), u.configTab()),
		container.NewTabItem(i18n.T("Download voices"), u.downloadTab()),
	)
	tabs.SetTabLocation(container.TabLocationTop)
	return tabs
}

// --- Pestaña 1: Configuración ---

func (u *uiApp) configTab() fyne.CanvasObject {
	u.speedLabel = widget.NewLabel(fmt.Sprintf("%.2f", u.cfg.Speed))
	u.speedSlider = widget.NewSlider(0.5, 2.0)
	u.speedSlider.Step = 0.05
	u.speedSlider.SetValue(u.cfg.Speed)
	u.speedSlider.OnChanged = func(v float64) {
		u.cfg.Speed = v
		u.speedLabel.SetText(fmt.Sprintf("%.2f", v))
	}

	u.bufferLabel = widget.NewLabel(i18n.T("%d µs (%.2f s)", u.cfg.BufferUS, float64(u.cfg.BufferUS)/1e6))
	u.bufferSlider = widget.NewSlider(100000, 1000000)
	u.bufferSlider.Step = 50000
	u.bufferSlider.SetValue(float64(u.cfg.BufferUS))
	u.bufferSlider.OnChanged = func(v float64) {
		u.cfg.BufferUS = int(v)
		u.bufferLabel.SetText(i18n.T("%d µs (%.2f s)", u.cfg.BufferUS, float64(u.cfg.BufferUS)/1e6))
	}

	u.uiLangSelect = u.buildUILangSelect()

	u.langBox = container.NewVBox()
	u.refreshLanguages()

	u.status = widget.NewLabel("")

	settings := container.NewVBox(
		widget.NewLabel(i18n.T("Reading speed (--length_scale)")),
		container.NewBorder(nil, nil, nil, u.speedLabel, u.speedSlider),
		widget.NewLabel(i18n.T("Audio buffer (-B, microseconds)")),
		container.NewBorder(nil, nil, nil, u.bufferLabel, u.bufferSlider),
		container.NewHBox(widget.NewLabel(i18n.T("Interface language:")), u.uiLangSelect),
	)

	addBtn := widget.NewButton(i18n.T("Add language"), u.showAddLanguage)
	saveBtn := widget.NewButton(i18n.T("Save"), u.saveConfig)
	actions := container.NewHBox(addBtn, saveBtn)

	header := container.NewVBox(
		widget.NewLabelWithStyle(i18n.T("Settings"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		settings,
		widget.NewLabelWithStyle(i18n.T("Configured languages"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
	)
	footer := container.NewVBox(actions, u.status)
	langs := container.NewVScroll(u.langBox)
	return container.NewBorder(header, footer, nil, nil, langs)
}

func (u *uiApp) buildUILangSelect() *widget.Select {
	u.langChoices = map[string]string{}
	autoLabel := i18n.T("(Auto)")
	u.langChoices[autoLabel] = ""
	choices := []string{autoLabel}
	for _, code := range i18n.AvailableLanguages() {
		label := code + " — " + i18n.LanguageName(code)
		u.langChoices[label] = code
		choices = append(choices, label)
	}
	current := u.cfg.UILang
	selected := autoLabel
	for label, code := range u.langChoices {
		if code == current && current != "" {
			selected = label
			break
		}
	}
	sel := widget.NewSelect(choices, func(label string) {
		code := u.langChoices[label]
		if code == u.cfg.UILang {
			return
		}
		u.cfg.UILang = code
		i18n.SetLanguage(code)
		_ = config.Save(u.cfg)
		u.window.SetContent(u.buildContent())
	})
	sel.SetSelected(selected)
	return sel
}

func (u *uiApp) refreshLanguages() {
	u.langBox.RemoveAll()
	codes := u.cfg.SortedLanguages()
	if len(codes) == 0 {
		u.langBox.Add(widget.NewLabel(i18n.T("No languages configured. Add one or download a voice.")))
		u.langBox.Refresh()
		return
	}
	// Ensure default language points to a configured language.
	if _, ok := u.cfg.Languages[u.cfg.DefaultLang]; !ok {
		u.cfg.DefaultLang = codes[0]
	}

	for _, code := range codes {
		code := code
		voice := u.cfg.Languages[code]

		isDefault := code == u.cfg.DefaultLang
		starText := "☆"
		starImportance := widget.MediumImportance
		if isDefault {
			starText = "★"
			starImportance = widget.HighImportance
		}
		starBtn := widget.NewButton(starText, func() {
			u.cfg.DefaultLang = code
			_ = config.Save(u.cfg)
			u.refreshLanguages()
			u.setStatus(i18n.T("Default language: %s", code))
		})
		starBtn.Importance = starImportance

		name := fmt.Sprintf("%s  ·  %s  (%d Hz)", code, filepath.Base(voice.ModelPath), voice.SampleRate)
		title := widget.NewLabel(name)
		title.TextStyle = fyne.TextStyle{Bold: true}
		pathLabel := widget.NewLabel(voice.ModelPath)

		options, selected := u.voiceOptionsForLang(code, voice.ModelPath)
		voiceSelect := widget.NewSelect(options, func(choice string) {
			modelPath := choice
			for _, p := range u.installedVoicePathsForLang(code) {
				if filepath.Base(p) == choice {
					modelPath = p
					break
				}
			}
			if modelPath == "" || modelPath == sameOrCurrentPath(voice.ModelPath, modelPath) {
				return
			}
			sr, err := config.SampleRateFromModel(modelPath)
			if err != nil {
				sr = voice.SampleRate
			}
			if sr <= 0 {
				sr = 22050
			}
			u.cfg.Languages[code] = config.VoiceConfig{ModelPath: modelPath, SampleRate: sr}
			_ = config.Save(u.cfg)
			u.refreshLanguages()
			u.setStatus(i18n.T("Voice selected for %s: %s", code, filepath.Base(modelPath)))
		})
		voiceSelect.PlaceHolder = i18n.T("Select a voice")
		if selected != "" {
			voiceSelect.SetSelected(selected)
		}

		var testBtn *widget.Button
		testBtn = widget.NewButton(i18n.T("Test voice"), func() { u.testInstalledVoice(code, testBtn) })
		remove := widget.NewButton(i18n.T("Remove"), func() {
			delete(u.cfg.Languages, code)
			if u.cfg.DefaultLang == code {
				remaining := u.cfg.SortedLanguages()
				if len(remaining) > 0 {
					u.cfg.DefaultLang = remaining[0]
				} else {
					u.cfg.DefaultLang = ""
				}
			}
			_ = config.Save(u.cfg)
			u.refreshLanguages()
		})

		controls := container.NewHBox(starBtn, widget.NewLabel(i18n.T("Voice:")), voiceSelect, testBtn, remove)
		row := container.NewVBox(title, pathLabel, controls, widget.NewSeparator())
		u.langBox.Add(row)
	}
	u.langBox.Refresh()
}

func sameOrCurrentPath(current, selected string) string {
	if samePath(current, selected) {
		return selected
	}
	return ""
}

func (u *uiApp) installedVoicePathsForLang(lang string) []string {
	seen := map[string]bool{}
	var paths []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if seen[p] {
			return
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return
		}
		seen[p] = true
		paths = append(paths, p)
	}

	// Currently configured voice first.
	if v, ok := u.cfg.Languages[lang]; ok {
		add(v.ModelPath)
	}

	// Scan voices_dir for models matching this language family.
	prefix := strings.ToLower(lang) + "_"
	entries, err := os.ReadDir(u.cfg.VoicesDir)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".onnx") {
				continue
			}
			lower := strings.ToLower(name)
			if strings.HasPrefix(lower, prefix) || detector.NormalizeCode(name) == detector.NormalizeCode(lang) {
				add(filepath.Join(u.cfg.VoicesDir, name))
			}
		}
	}
	return paths
}

func (u *uiApp) voiceOptionsForLang(lang, selectedPath string) ([]string, string) {
	paths := u.installedVoicePathsForLang(lang)
	options := make([]string, 0, len(paths))
	selected := ""
	for _, p := range paths {
		base := filepath.Base(p)
		options = append(options, base)
		if samePath(p, selectedPath) {
			selected = base
		}
	}
	if selected == "" && selectedPath != "" {
		base := filepath.Base(selectedPath)
		options = append([]string{base}, options...)
		selected = base
	}
	return options, selected
}

func samePath(a, b string) bool {
	if a == b {
		return true
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		return aa == bb
	}
	return filepath.Base(a) == filepath.Base(b)
}

func (u *uiApp) testInstalledVoice(lang string, btn *widget.Button) {
	voice, ok := u.cfg.Languages[lang]
	if !ok || strings.TrimSpace(voice.ModelPath) == "" {
		dialog.NewInformation(i18n.T("No voice"), i18n.T("Configure or download a voice before testing."), u.window).Show()
		return
	}
	phrase := testPhrase(lang)
	btn.Disable()
	u.setStatus(i18n.T("Testing voice (%s)…", lang))
	go func() {
		err := engine.SpeakText(u.cfg, phrase, lang)
		fyne.Do(func() {
			btn.Enable()
			if err != nil {
				u.setStatus(i18n.T("Test failed: %s", err))
				dialog.NewError(err, u.window).Show()
			} else {
				u.setStatus(i18n.T("Voice test finished"))
			}
		})
	}()
}

func (u *uiApp) saveConfig() {
	if err := config.Save(u.cfg); err != nil {
		dialog.NewError(err, u.window).Show()
		return
	}
	u.setStatus(i18n.T("Settings saved to %s", mustConfigPath()))
}

func (u *uiApp) setStatus(msg string) {
	u.status.SetText(msg)
}

func mustConfigPath() string {
	p, err := config.Path()
	if err != nil {
		return "~/.config/sayflow/config.json"
	}
	return p
}

func (u *uiApp) showAddLanguage() {
	codes := detector.SupportedCodes()
	codeSelect := widget.NewSelect(codes, func(string) {})
	if _, ok := detector.LookupLang(u.cfg.DefaultLang); ok {
		codeSelect.SetSelected(strings.ToLower(detector.NormalizeCode(u.cfg.DefaultLang)))
	} else {
		codeSelect.SetSelected("es")
	}

	pathLabel := widget.NewLabel(i18n.T("No file selected"))
	pathLabel.Wrapping = fyne.TextWrapBreak
	browse := widget.NewButton(i18n.T("Choose .onnx model"), func() {
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.NewError(err, u.window).Show()
				return
			}
			if reader == nil {
				return
			}
			path := reader.URI().Path()
			_ = reader.Close()
			pathLabel.SetText(path)
		}, u.window)
		fd.SetTitleText(i18n.T("Select Piper model (.onnx)"))
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".onnx"}))
		if listable, ok := storage.NewFileURI(u.cfg.VoicesDir).(fyne.ListableURI); ok {
			fd.SetLocation(listable)
		}
		fd.Show()
	})

	content := container.NewVBox(
		widget.NewLabel(i18n.T("Language code (ISO 639-1)")),
		codeSelect,
		widget.NewLabel(i18n.T("Model file (.onnx)")),
		browse,
		pathLabel,
	)
	d := dialog.NewCustomWithoutButtons(i18n.T("Add language"), content, u.window)
	add := widget.NewButton(i18n.T("Add"), func() {
		code := strings.ToLower(strings.TrimSpace(codeSelect.Selected))
		modelPath := strings.TrimSpace(pathLabel.Text)
		if code == "" {
			dialog.NewInformation(i18n.T("Language required"), i18n.T("Select a language code."), u.window).Show()
			return
		}
		if modelPath == "" || modelPath == i18n.T("No file selected") {
			dialog.NewInformation(i18n.T("Model required"), i18n.T("Select a .onnx file."), u.window).Show()
			return
		}
		if _, err := os.Stat(modelPath); err != nil {
			dialog.NewError(err, u.window).Show()
			return
		}
		sr, err := config.SampleRateFromModel(modelPath)
		if err != nil {
			sr = 22050
		}
		u.cfg.Languages[code] = config.VoiceConfig{ModelPath: modelPath, SampleRate: sr}
		if u.cfg.DefaultLang == "" {
			u.cfg.DefaultLang = code
		}
		u.refreshLanguages()
		u.setStatus(i18n.T("Language added: %s", code))
		d.Hide()
	})
	cancel := widget.NewButton(i18n.T("Cancel"), d.Hide)
	d.SetButtons([]fyne.CanvasObject{cancel, add})
	d.Show()
}

func testPhrase(lang string) string {
	switch detector.NormalizeCode(lang) {
	case "es":
		return "Hola, esto es una prueba de la voz de sayflow. El texto se lee en español."
	case "en":
		return "Hello, this is a test of the sayflow voice. The text is being read in English."
	case "fr":
		return "Bonjour, ceci est un test de la voix de sayflow. Le texte est lu en français."
	case "pt":
		return "Olá, este é um teste da voz do sayflow. O texto está sendo lido em português."
	case "de":
		return "Hallo, dies ist ein Test der sayflow Stimme. Der Text wird auf Deutsch gelesen."
	case "it":
		return "Ciao, questo è un test della voce di sayflow. Il testo viene letto in italiano."
	default:
		return "Hello, this is a sayflow voice test."
	}
}

// --- Pestaña 2: Descargar voces ---

func (u *uiApp) downloadTab() fyne.CanvasObject {
	u.voicesStatus = widget.NewLabel(i18n.T("Loading Hugging Face catalog…"))
	u.familySelect = widget.NewSelect([]string{}, func(family string) {
		u.selectedFamily = family
		u.refreshVoices()
	})
	u.voicesBox = container.NewVBox()

	header := container.NewVBox(
		widget.NewLabelWithStyle(i18n.T("Download voices"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(widget.NewLabel(i18n.T("Language family:")), u.familySelect, u.voicesStatus),
	)
	content := container.NewBorder(header, nil, nil, nil, container.NewVScroll(u.voicesBox))

	if u.catalogLoaded {
		u.familySelect.SetOptions(models.Families(u.catalog))
		u.familySelect.SetSelected(u.selectedFamily)
		u.voicesStatus.SetText(i18n.N("%d voice available", "%d voices available", len(u.catalog), len(u.catalog)))
		u.refreshVoices()
	} else {
		go u.loadCatalog()
	}
	return content
}

func (u *uiApp) loadCatalog() {
	cat, err := models.LoadCatalog()
	if err != nil {
		fyne.Do(func() {
			u.voicesStatus.SetText(i18n.T("Failed to load catalog"))
			dialog.NewError(err, u.window).Show()
		})
		return
	}
	fyne.Do(func() {
		u.catalog = cat
		u.catalogLoaded = true
		families := models.Families(cat)
		if len(families) == 0 {
			u.voicesStatus.SetText(i18n.T("Failed to load catalog"))
			return
		}
		u.familySelect.SetOptions(families)
		preferred := u.selectedFamily
		if preferred == "" {
			preferred = "es"
			found := false
			for _, f := range families {
				if f == preferred {
					found = true
					break
				}
			}
			if !found {
				preferred = families[0]
			}
		}
		u.familySelect.SetSelected(preferred)
		u.voicesStatus.SetText(i18n.N("%d voice available", "%d voices available", len(cat), len(cat)))
		u.refreshVoices()
	})
}

func (u *uiApp) refreshVoices() {
	u.voicesBox.RemoveAll()
	voices := models.Voices(u.catalog, u.selectedFamily)
	if len(voices) == 0 {
		u.voicesBox.Add(widget.NewLabel(i18n.T("No voices available for this family.")))
		u.voicesBox.Refresh()
		return
	}
	for _, v := range voices {
		v := v
		bar := widget.NewProgressBar()
		modelPath := filepath.Join(u.cfg.VoicesDir, filepath.Base(v.OnnxRelPath))
		installed := fileExists(modelPath) && fileExists(config.ModelConfigPath(modelPath))

		var actionBtn *widget.Button
		if installed {
			bar.SetValue(1)
			actionBtn = widget.NewButton(i18n.T("Test voice"), func() { u.testCatalogVoice(v, actionBtn) })
		} else {
			actionBtn = widget.NewButton(i18n.T("Download"), nil)
			actionBtn.OnTapped = func() { u.downloadVoice(v, bar, actionBtn) }
		}

		sizeMB := float64(v.SizeBytes) / (1024 * 1024)
		title := fmt.Sprintf("%s  ·  %s  ·  %s  (%.1f MB)", v.Key, v.LangName, v.Quality, sizeMB)
		status := ""
		if installed {
			status = "  [" + i18n.T("Installed") + "]"
		}
		row := container.NewVBox(
			widget.NewLabel(title+status),
			container.NewBorder(nil, nil, nil, actionBtn, bar),
			widget.NewSeparator(),
		)
		u.voicesBox.Add(row)
	}
	u.voicesBox.Refresh()
}

func (u *uiApp) downloadVoice(v models.Voice, bar *widget.ProgressBar, btn *widget.Button) {
	btn.Disable()
	bar.SetValue(0)
	u.voicesStatus.SetText(i18n.T("Downloading %s…", v.Key))
	go func() {
		modelPath, sr, err := models.DownloadVoice(v, u.cfg.VoicesDir, func(pct float64) {
			fyne.Do(func() { bar.SetValue(pct / 100) })
		})
		fyne.Do(func() {
			if err != nil {
				btn.Enable()
				u.voicesStatus.SetText(i18n.T("Failed to download %s", v.Key))
				dialog.NewError(err, u.window).Show()
				return
			}
			lang := strings.ToLower(v.Family)
			if lang == "" {
				lang = detector.NormalizeCode(v.LangCode)
			}
			if u.cfg.Languages == nil {
				u.cfg.Languages = make(map[string]config.VoiceConfig)
			}
			// Register as active voice for the language (user can switch later).
			u.cfg.Languages[lang] = config.VoiceConfig{ModelPath: modelPath, SampleRate: sr}
			if u.cfg.DefaultLang == "" {
				u.cfg.DefaultLang = lang
			}
			if err := config.Save(u.cfg); err != nil {
				btn.Enable()
				dialog.NewError(err, u.window).Show()
				return
			}
			u.refreshLanguages()
			u.voicesStatus.SetText(i18n.T("Voice installed: %s", v.Key))
			u.refreshVoices() // replaces Download with Test voice
		})
	}()
}

func (u *uiApp) testCatalogVoice(v models.Voice, btn *widget.Button) {
	modelPath := filepath.Join(u.cfg.VoicesDir, filepath.Base(v.OnnxRelPath))
	sr, err := config.SampleRateFromModel(modelPath)
	if err != nil || sr <= 0 {
		sr = 22050
	}
	lang := strings.ToLower(v.Family)
	if lang == "" {
		lang = detector.NormalizeCode(v.LangCode)
	}
	// Test this specific voice without changing the user's active selection.
	cfg := u.cfg
	cfg.Languages = map[string]config.VoiceConfig{}
	for k, val := range u.cfg.Languages {
		cfg.Languages[k] = val
	}
	cfg.Languages[lang] = config.VoiceConfig{ModelPath: modelPath, SampleRate: sr}
	cfg.DefaultLang = lang

	phrase := testPhrase(lang)
	btn.Disable()
	u.setStatus(i18n.T("Testing voice (%s)…", v.Key))
	go func() {
		err := engine.SpeakText(cfg, phrase, lang)
		fyne.Do(func() {
			btn.Enable()
			if err != nil {
				u.setStatus(i18n.T("Test failed: %s", err))
				dialog.NewError(err, u.window).Show()
			} else {
				u.setStatus(i18n.T("Voice test finished"))
			}
		})
	}()
}

func fileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
