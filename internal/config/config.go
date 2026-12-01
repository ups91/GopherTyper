package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// DefaultFileName is the configuration file used when no path is supplied.
const DefaultFileName = "settings.conf"

// Config contains the application's persisted settings and command-line actions.
// Settings are merged in this order: defaults, file, environment, then CLI flags.
type Config struct {
	Provider string `json:"provider"` // Provider выбирает движок распознавания.

	Language string `json:"language"` // Language задаёт основной язык распознавания в формате, который понимает выбранный движок.

	Microphone string `json:"microphone"` // Microphone содержит имя устройства захвата; пустое значение означает устройство по умолчанию.

	SampleRate int `json:"sample_rate"` // SampleRate задаёт частоту захвата звука в герцах.

	Typewriter string `json:"typewriter"` // Typewriter выбирает active, stdout или discard.

	Vosk                VoskConfig     `json:"vosk"`
	Whisper             WhisperConfig  `json:"whisper"`
	Parakeet            ParakeetConfig `json:"parakeet"`
	Cloud               CloudConfig    `json:"cloud"`
	Hotkey              string         `json:"hotkey"`
	ConfigFile          string         `json:"-"`
	Help                bool           `json:"-"`
	CreateDefaultConfig bool           `json:"-"`
	NoDaemon            bool           `json:"-"`
}

// VoskConfig contains the Vosk model directory.
type VoskConfig struct {
	ModelPath string `json:"model_path"`
}

// WhisperConfig contains the whisper.cpp model path and recognition language.
type WhisperConfig struct {
	ModelPath string `json:"model_path"`
	Language  string `json:"language"`
}

// ParakeetConfig contains the directory holding sherpa-onnx TDT model files.
type ParakeetConfig struct {
	ModelDir string `json:"model_dir"`
}

// CloudConfig groups settings for cloud speech-recognition providers.
type CloudConfig struct {
	Google GoogleConfig `json:"google"`
	AWS    AWSConfig    `json:"aws"`
	Oracle OracleConfig `json:"oracle"`
}

// GoogleConfig contains the Google Cloud project and credentials file settings.
type GoogleConfig struct {
	ProjectID       string `json:"project_id"`
	CredentialsFile string `json:"credentials_file"`
}

// AWSConfig contains the AWS region used by the Transcribe adapter.
type AWSConfig struct {
	Region string `json:"region"`
}

// OracleConfig contains the Oracle Cloud region and compartment identifier.
type OracleConfig struct {
	Region        string `json:"region"`
	CompartmentID string `json:"compartment_id"`
}

// Defaults returns the built-in settings used when a source omits a value.
func Defaults() Config {
	return Config{
		Provider: "vosk", Language: "en-US", SampleRate: 16000,
		Typewriter: "active", Hotkey: "CTRL+ALT+D", ConfigFile: DefaultFileName,
	}
}

// Load parses command-line options and merges the selected settings file,
// GOPHERTYPER_* environment variables, and explicitly supplied CLI flags.
func Load(args []string, getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	flags := flag.NewFlagSet("gophertyper", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.Usage = func() { writeUsage(os.Stderr, flags) }
	configPath := flags.String("config", "", "path to the commented JSON configuration file")
	help := flags.Bool("help", false, "show this help and exit")
	flags.BoolVar(help, "h", false, "show this help and exit")
	createConfig := flags.Bool("create-default-config", false, "create a commented default settings.conf and exit")
	noDaemon := flags.Bool("nodaemon", false, "run in the foreground")
	provider := flags.String("provider", "", "speech provider: vosk, whisper, parakeet, google, aws, oracle")
	model := flags.String("model", "", "Vosk model directory")
	language := flags.String("language", "", "recognition language")
	mic := flags.String("microphone", "", "audio input device name")
	rate := flags.Int("sample-rate", 0, "capture sample rate")
	whisperModel := flags.String("whisper-model", "", "Whisper model file")
	whisperLanguage := flags.String("whisper-language", "", "Whisper recognition language")
	parakeetModelDir := flags.String("parakeet-model-dir", "", "Parakeet TDT model directory")
	googleProject := flags.String("google-project-id", "", "Google Cloud project ID")
	googleCredentials := flags.String("google-credentials-file", "", "Google credentials file")
	awsRegion := flags.String("aws-region", "", "AWS region")
	oracleRegion := flags.String("oracle-region", "", "Oracle Cloud region")
	oracleCompartment := flags.String("oracle-compartment-id", "", "Oracle Cloud compartment ID")
	hotkey := flags.String("hotkey", "", "global toggle hotkey")
	typewriterName := flags.String("typewriter", "", "text output: active, stdout, or discard")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			cfg := Defaults()
			cfg.Help = true
			return cfg, nil
		}
		return Config{}, err
	}
	if flags.NArg() != 0 {
		return Config{}, fmt.Errorf("unexpected positional arguments: %s", strings.Join(flags.Args(), " "))
	}

	cfg := Defaults()
	cfg.Help = *help
	cfg.CreateDefaultConfig = *createConfig
	cfg.NoDaemon = *noDaemon
	if cfg.Help {
		writeUsage(os.Stdout, flags)
		return cfg, nil
	}
	envConfigPath := strings.TrimSpace(getenv("GOPHERTYPER_CONFIG"))
	cfg.ConfigFile = envConfigPath
	if cfg.ConfigFile == "" {
		cfg.ConfigFile = DefaultFileName
	}
	if flagsWasSet(flags, "config") {
		cfg.ConfigFile = *configPath
	}
	if cfg.CreateDefaultConfig {
		return cfg, nil
	}
	if cfg.ConfigFile != "" {
		data, err := os.ReadFile(cfg.ConfigFile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("read config file %q: %w", cfg.ConfigFile, err)
		}
		if errors.Is(err, os.ErrNotExist) && (flagsWasSet(flags, "config") || envConfigPath != "") {
			return Config{}, fmt.Errorf("read config file %q: %w", cfg.ConfigFile, err)
		}
		if err == nil {
			clean, err := stripJSONComments(data)
			if err != nil {
				return Config{}, fmt.Errorf("parse config file %q: %w", cfg.ConfigFile, err)
			}
			if err := json.Unmarshal(clean, &cfg); err != nil {
				return Config{}, fmt.Errorf("parse config file %q: %w", cfg.ConfigFile, err)
			}
		}
	}
	cfg.ConfigFile = strings.TrimSpace(cfg.ConfigFile)
	if err := applyEnv(&cfg, getenv); err != nil {
		return Config{}, err
	}
	// The selected CLI path identifies the file source and cannot be replaced by file contents.
	if flagsWasSet(flags, "config") {
		cfg.ConfigFile = *configPath
	} else if envPath := strings.TrimSpace(getenv("GOPHERTYPER_CONFIG")); envPath != "" {
		cfg.ConfigFile = envPath
	}

	if flagsWasSet(flags, "provider") {
		cfg.Provider = *provider
	}
	if flagsWasSet(flags, "model") {
		cfg.Vosk.ModelPath = *model
	}
	if flagsWasSet(flags, "language") {
		cfg.Language, cfg.Whisper.Language = *language, *language
	}
	if flagsWasSet(flags, "microphone") {
		cfg.Microphone = *mic
	}
	if flagsWasSet(flags, "sample-rate") {
		cfg.SampleRate = *rate
	}
	if flagsWasSet(flags, "whisper-model") {
		cfg.Whisper.ModelPath = *whisperModel
	}
	if flagsWasSet(flags, "whisper-language") {
		cfg.Whisper.Language = *whisperLanguage
	}
	if flagsWasSet(flags, "parakeet-model-dir") {
		cfg.Parakeet.ModelDir = *parakeetModelDir
	}
	if flagsWasSet(flags, "google-project-id") {
		cfg.Cloud.Google.ProjectID = *googleProject
	}
	if flagsWasSet(flags, "google-credentials-file") {
		cfg.Cloud.Google.CredentialsFile = *googleCredentials
	}
	if flagsWasSet(flags, "aws-region") {
		cfg.Cloud.AWS.Region = *awsRegion
	}
	if flagsWasSet(flags, "oracle-region") {
		cfg.Cloud.Oracle.Region = *oracleRegion
	}
	if flagsWasSet(flags, "oracle-compartment-id") {
		cfg.Cloud.Oracle.CompartmentID = *oracleCompartment
	}
	if flagsWasSet(flags, "hotkey") {
		cfg.Hotkey = *hotkey
	}
	if flagsWasSet(flags, "typewriter") {
		cfg.Typewriter = *typewriterName
	}
	cfg.Provider = strings.ToLower(strings.TrimSpace(cfg.Provider))
	cfg.Typewriter = strings.ToLower(strings.TrimSpace(cfg.Typewriter))
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// flagsWasSet reports whether the user explicitly supplied the named option.
func flagsWasSet(flags *flag.FlagSet, name string) bool {
	wasSet := false
	flags.Visit(func(current *flag.Flag) {
		if current.Name == name {
			wasSet = true
		}
	})
	return wasSet
}

// applyEnv applies non-empty GOPHERTYPER_* values over the settings-file values.
func applyEnv(cfg *Config, getenv func(string) string) error {
	set := func(key string, dst *string) {
		if value := getenv(key); value != "" {
			*dst = value
		}
	}
	set("GOPHERTYPER_PROVIDER", &cfg.Provider)
	set("GOPHERTYPER_MODEL_PATH", &cfg.Vosk.ModelPath)
	set("GOPHERTYPER_LANGUAGE", &cfg.Language)
	set("GOPHERTYPER_MICROPHONE", &cfg.Microphone)
	set("GOPHERTYPER_HOTKEY", &cfg.Hotkey)
	set("GOPHERTYPER_TYPEWRITER", &cfg.Typewriter)
	set("GOPHERTYPER_WHISPER_MODEL", &cfg.Whisper.ModelPath)
	set("GOPHERTYPER_WHISPER_LANGUAGE", &cfg.Whisper.Language)
	set("GOPHERTYPER_PARAKEET_MODEL_DIR", &cfg.Parakeet.ModelDir)
	set("GOPHERTYPER_GOOGLE_PROJECT_ID", &cfg.Cloud.Google.ProjectID)
	set("GOPHERTYPER_GOOGLE_CREDENTIALS_FILE", &cfg.Cloud.Google.CredentialsFile)
	set("GOPHERTYPER_AWS_REGION", &cfg.Cloud.AWS.Region)
	set("GOPHERTYPER_ORACLE_REGION", &cfg.Cloud.Oracle.Region)
	set("GOPHERTYPER_ORACLE_COMPARTMENT_ID", &cfg.Cloud.Oracle.CompartmentID)
	if value := getenv("GOPHERTYPER_SAMPLE_RATE"); value != "" {
		rate, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("parse GOPHERTYPER_SAMPLE_RATE: %w", err)
		}
		cfg.SampleRate = rate
	}
	return nil
}

// Validate rejects unsupported providers and invalid core runtime settings.
func (c Config) Validate() error {
	c.Provider = strings.ToLower(strings.TrimSpace(c.Provider))
	switch c.Provider {
	case "vosk", "whisper", "parakeet", "google", "aws", "oracle":
	default:
		return fmt.Errorf("unsupported provider %q", c.Provider)
	}
	switch strings.ToLower(strings.TrimSpace(c.Typewriter)) {
	case "active", "stdout", "discard":
	default:
		return fmt.Errorf("unsupported typewriter %q", c.Typewriter)
	}
	if c.SampleRate <= 0 {
		return errors.New("sample_rate must be positive")
	}
	if strings.TrimSpace(c.Hotkey) == "" {
		return errors.New("hotkey must not be empty")
	}
	return nil
}

// WriteDefault creates a commented JSON configuration at path without overwriting existing data.
func WriteDefault(path string) error {
	if strings.TrimSpace(path) == "" {
		path = DefaultFileName
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create default config %q: %w", path, err)
	}
	if _, err := io.WriteString(file, defaultConfigText); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write default config %q: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close default config %q: %w", path, err)
	}
	return nil
}

// writeUsage prints the supported command-line options and their descriptions.
func writeUsage(out io.Writer, flags *flag.FlagSet) {
	fmt.Fprintln(out, "GopherTyper - speech-to-text dictation")
	fmt.Fprintln(out, "Usage: gophertyper [options]")
	fmt.Fprintln(out, "Configuration precedence: defaults < settings file < GOPHERTYPER_* environment < CLI options")
	flags.SetOutput(out)
	flags.PrintDefaults()
}

// stripJSONComments removes // and /* */ comments while preserving quoted strings and line breaks.
func stripJSONComments(source []byte) ([]byte, error) {
	result := make([]byte, 0, len(source))
	inString, escaped := false, false
	for i := 0; i < len(source); i++ {
		ch := source[i]
		if inString {
			result = append(result, ch)
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		if ch == '"' {
			inString = true
			result = append(result, ch)
			continue
		}
		if ch == '/' && i+1 < len(source) && source[i+1] == '/' {
			for i+1 < len(source) && source[i+1] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(source) && source[i+1] == '*' {
			i += 2
			closed := false
			for i < len(source) {
				if source[i] == '*' && i+1 < len(source) && source[i+1] == '/' {
					i++
					closed = true
					break
				}
				if source[i] == '\n' || source[i] == '\r' {
					result = append(result, source[i])
				}
				i++
			}
			if !closed {
				return nil, errors.New("unterminated block comment")
			}
			continue
		}
		result = append(result, ch)
	}
	return result, nil
}

const defaultConfigText = `{
  // Select the recognizer: vosk, whisper, parakeet, google, aws, or oracle.
  "provider": "vosk",
  // Language used by the selected recognizer.
  "language": "en-US",
  // Leave empty to use the operating system's default microphone.
  "microphone": "",
  // Where final results are sent: active, stdout, or discard.
  "typewriter": "active",
  // Audio capture sample rate in hertz.
  "sample_rate": 16000,
  "vosk": {
    // Path to the Vosk model directory.
    "model_path": "models/vosk-model-small-en-us-0.15"
  },
  "whisper": {
    // Path to a whisper.cpp GGML model file.
    "model_path": "models/ggml-base.en.bin",
    // Whisper language code; use "auto" for automatic detection.
    "language": "en"
  },
  "parakeet": {
    // Directory containing the Parakeet encoder, decoder, joiner, and tokens files.
    "model_dir": "models/parakeet-tdt-0.6b-v2-int8"
  },
  "cloud": {
    "google": { "project_id": "", "credentials_file": "" },
    "aws": { "region": "" },
    "oracle": { "region": "", "compartment_id": "" }
  },
  // Global shortcut that toggles dictation.
  "hotkey": "CTRL+ALT+D"
}
`
