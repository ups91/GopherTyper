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
        "typewriter": "stdout",
        "sample_rate": 22050,
        "vosk": { "model_path": "models/vosk-custom" },
        "whisper": { "model_path": "models/custom.bin" },
        "parakeet": { "model_dir": "models/parakeet-custom" }
    }`)
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{
		"GOPHERTYPER_PROVIDER": "vosk",
		"GOPHERTYPER_LANGUAGE": "de",
	}
	cfg, err := Load([]string{"-config", path, "-provider", "aws"}, func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != "aws" || cfg.Language != "de" || cfg.Typewriter != "stdout" || cfg.SampleRate != 22050 ||
		cfg.Vosk.ModelPath != "models/vosk-custom" || cfg.Whisper.ModelPath != "models/custom.bin" {
		t.Fatalf("unexpected merged config: %+v", cfg)
	}
	if cfg.Parakeet.ModelDir != "models/parakeet-custom" {
		t.Fatalf("unexpected Parakeet model directory: %q", cfg.Parakeet.ModelDir)
	}
}

func TestTypewriterCanBeOverriddenByEnvironmentAndCLI(t *testing.T) {
	cfg, err := Load([]string{"-typewriter", "discard"}, func(key string) string {
		if key == "GOPHERTYPER_TYPEWRITER" {
			return "stdout"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Typewriter != "discard" {
		t.Fatalf("typewriter = %q, want CLI value discard", cfg.Typewriter)
	}
}

func TestParakeetModelDirectoryCanBeOverridden(t *testing.T) {
	cfg, err := Load([]string{"-provider", "parakeet", "-parakeet-model-dir", "models/from-cli"}, func(key string) string {
		if key == "GOPHERTYPER_PARAKEET_MODEL_DIR" {
			return "models/from-env"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Provider != "parakeet" || cfg.Parakeet.ModelDir != "models/from-cli" {
		t.Fatalf("unexpected Parakeet settings: provider=%q model_dir=%q", cfg.Provider, cfg.Parakeet.ModelDir)
	}
}

func TestVoskModelPathCanBeOverridden(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "environment", want: "models/from-env"},
		{name: "command line takes precedence", args: []string{"-model", "models/from-cli"}, want: "models/from-cli"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := Load(test.args, func(key string) string {
				if key == "GOPHERTYPER_MODEL_PATH" {
					return "models/from-env"
				}
				return ""
			})
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Vosk.ModelPath != test.want {
				t.Fatalf("expected Vosk model path %q, got %q", test.want, cfg.Vosk.ModelPath)
			}
		})
	}
}

// TestLoadRejectsUnknownProvider проверяет, что неизвестный провайдер вызывает ошибку валидации.
func TestLoadRejectsUnknownProvider(t *testing.T) {
	_, err := Load([]string{"-provider", "unknown"}, func(string) string { return "" })
	if err == nil {
		t.Fatal("expected invalid provider error")
	}
}

func TestLoadRejectsUnknownTypewriter(t *testing.T) {
	_, err := Load([]string{"-typewriter", "unknown"}, func(string) string { return "" })
	if err == nil {
		t.Fatal("expected invalid typewriter error")
	}
}

// TestLoadRejectsInvalidSampleRateEnvironment проверяет, что некорректное значение
// GOPHERTYPER_SAMPLE_RATE в окружении приводит к ошибке.
func TestLoadRejectsInvalidSampleRateEnvironment(t *testing.T) {
	_, err := Load(nil, func(key string) string {
		if key == "GOPHERTYPER_SAMPLE_RATE" {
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
