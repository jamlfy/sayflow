package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"

	"github.com/jamlfy/sayflow/internal/config"
	"github.com/jamlfy/sayflow/internal/i18n"
	"github.com/jamlfy/sayflow/internal/models"
)

func TestGenerateScreenshots(t *testing.T) {
	if os.Getenv("SAYFLOW_GENERATE_SCREENSHOTS") == "" {
		t.Skip("set SAYFLOW_GENERATE_SCREENSHOTS=1 to generate screenshots")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SAYFLOW_LOCALES", filepath.Join("..", "..", "locale"))
	i18n.Init("en")

	// Fake voices dir with a sample model so the UI has content.
	voicesDir := filepath.Join(home, ".local", "share", "piper-voices")
	if err := os.MkdirAll(voicesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(voicesDir, "es_ES-davefx-medium.onnx")
	if err := os.WriteFile(model, []byte("onnx"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(model+".json", []byte(`{"audio":{"sample_rate":22050}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.VoicesDir = voicesDir
	cfg.DefaultLang = "es"
	cfg.Languages = map[string]config.VoiceConfig{
		"es": {ModelPath: model, SampleRate: 22050},
		"en": {ModelPath: filepath.Join(voicesDir, "en_US-lessac-medium.onnx"), SampleRate: 22050},
	}

	a := test.NewTempApp(t)
	w := test.NewWindow(nil)
	w.Resize(fyne.NewSize(920, 680))
	u := &uiApp{fyneApp: a, window: w, cfg: cfg}

	// Preload a fake catalog so the download tab renders without network.
	u.catalog = fakeCatalog()
	u.catalogLoaded = true
	u.selectedFamily = "es"

	w.SetContent(u.buildContent())
	w.Resize(fyne.NewSize(920, 680))

	outDir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Tab 1: Settings
	saveScreenshot(t, w, filepath.Join(outDir, "configuracion.png"))

	// Tab 2: Download voices
	tabs := w.Content().(*container.AppTabs)
	tabs.SelectIndex(1)
	saveScreenshot(t, w, filepath.Join(outDir, "descargar-voces.png"))

	// Also save a languages-focused screenshot (same settings tab, but named clearly)
	tabs.SelectIndex(0)
	saveScreenshot(t, w, filepath.Join(outDir, "idiomas.png"))
}

func fakeCatalog() models.Catalog {
	return models.Catalog{
		"es_ES-davefx-medium": {
			Key: "es_ES-davefx-medium", Name: "davefx", Quality: "medium",
			Language: models.Language{Code: "es_ES", Family: "es", NameEnglish: "Spanish"},
			Files: map[string]models.FileInfo{
				"es/es_ES/davefx/medium/es_ES-davefx-medium.onnx":      {SizeBytes: 63201294, MD5Digest: "x"},
				"es/es_ES/davefx/medium/es_ES-davefx-medium.onnx.json": {SizeBytes: 4817, MD5Digest: "y"},
			},
		},
		"es_MX-ald-medium": {
			Key: "es_MX-ald-medium", Name: "ald", Quality: "medium",
			Language: models.Language{Code: "es_MX", Family: "es", NameEnglish: "Spanish"},
			Files: map[string]models.FileInfo{
				"es/es_MX/ald/medium/es_MX-ald-medium.onnx":      {SizeBytes: 63201294, MD5Digest: "x"},
				"es/es_MX/ald/medium/es_MX-ald-medium.onnx.json": {SizeBytes: 4878, MD5Digest: "y"},
			},
		},
		"en_US-lessac-medium": {
			Key: "en_US-lessac-medium", Name: "lessac", Quality: "medium",
			Language: models.Language{Code: "en_US", Family: "en", NameEnglish: "English"},
			Files: map[string]models.FileInfo{
				"en/en_US/lessac/medium/en_US-lessac-medium.onnx":      {SizeBytes: 63201294, MD5Digest: "x"},
				"en/en_US/lessac/medium/en_US-lessac-medium.onnx.json": {SizeBytes: 4878, MD5Digest: "y"},
			},
		},
	}
}

func saveScreenshot(t *testing.T, w fyne.Window, path string) {
	t.Helper()
	img := w.Canvas().Capture()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	t.Logf("screenshot: %s", path)
}
