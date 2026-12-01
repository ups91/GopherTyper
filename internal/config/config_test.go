package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadSourcePrecedence проверяет порядок приоритета источников конфигурации:
// defaults -> file -> environment -> CLI flags.
func TestLoadSourcePrecedence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.conf")
	content := []byte(`{
        // A trailing comment is allowed after values.
        "provider": "whisper",
        "language": "fr",
        "sample_rate": 22050,
        "whisper": { "model_path": "models/custom.bin" }
    }`)
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"VOICEDESK_PROVIDER": "vosk",
		"VOICEDESK_LANGUAGE": "de",
	}
	cfg, err := Load([]string{"-config", path, "-provider", "aws"}, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != "aws" || cfg.Language != "de" || cfg.SampleRate != 22050 || cfg.Whisper.ModelPath != "models/custom.bin" {
		t.Fatalf("unexpected merged config: %+v", cfg)
	}
}

// TestLoadRejectsUnknownProvider проверяет, что неизвестный провайдер вызывает ошибку валидации.
func TestLoadRejectsUnknownProvider(t *testing.T) {
	_, err := Load([]string{"-provider", "unknown"}, func(string) string { return "" })
	if err == nil {
		t.Fatal("expected invalid provider error")
	}
}

// TestLoadRejectsInvalidSampleRateEnvironment проверяет, что некорректное значение
// VOICEDESK_SAMPLE_RATE в окружении приводит к ошибке.
func TestLoadRejectsInvalidSampleRateEnvironment(t *testing.T) {
	_, err := Load(nil, func(key string) string {
		if key == "VOICEDESK_SAMPLE_RATE" {
			return "sixteen-k"
		}
		return ""
	})
	if err == nil {
		t.Fatal("expected invalid environment sample rate error")
	}
}

// TestSpecificWhisperSettingsOverrideGenericLanguage проверяет, что флаги whisper-specific
// (например, -whisper-language) имеют приоритет над общим -language.
func TestSpecificWhisperSettingsOverrideGenericLanguage(t *testing.T) {
	cfg, err := Load([]string{"-language", "fr-FR", "-whisper-language", "fr"}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "fr-FR" || cfg.Whisper.Language != "fr" {
		t.Fatalf("unexpected languages: general=%q whisper=%q", cfg.Language, cfg.Whisper.Language)
	}
}
