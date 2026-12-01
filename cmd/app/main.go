package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/ups91/GopherTyper/internal/audio"
	"github.com/ups91/GopherTyper/internal/config"
	"github.com/ups91/GopherTyper/internal/input"
	"github.com/ups91/GopherTyper/internal/recognizer"
	"github.com/ups91/GopherTyper/internal/recognizer/cloud"
	"github.com/ups91/GopherTyper/internal/recognizer/parakeet"
	"github.com/ups91/GopherTyper/internal/recognizer/vosk"
	"github.com/ups91/GopherTyper/internal/recognizer/whisper"
	"github.com/ups91/GopherTyper/internal/tray"
	"github.com/ups91/GopherTyper/internal/typewriter"
)

type application struct {
	cfg       config.Config
	manager   *recognizer.SpeechProviderManager
	mu        sync.Mutex
	ctx       context.Context
	runCancel context.CancelFunc
	source    audio.AudioSource
	pcm       chan []byte
	enabled   bool
}

func main() {
	cfg, err := config.Load(os.Args[1:], os.Getenv) // Загружает настройки из файла, окружения и аргументов командной строки.
	if err != nil {                                 // Проверяет, удалось ли прочитать и проверить конфигурацию.
		log.Fatal(err) // Пишет фатальную ошибку и завершает запуск при неверных настройках.
	} // Завершает ветку обработки ошибки конфигурации.
	if cfg.Help { // Проверяет, запросил ли пользователь справку вместо запуска приложения.
		return // Завершает работу после вывода справки парсером командной строки.
	} // Завершает обработку запроса справки.
	if cfg.CreateDefaultConfig { // Проверяет, нужно ли создать файл с документированными настройками по умолчанию.
		if err := config.WriteDefault(cfg.ConfigFile); err != nil { // Создаёт конфигурацию по указанному пути и сообщает об ошибке записи.
			log.Fatal(err) // Завершает запуск, если файл нельзя создать без потери существующих настроек.
		} // Завершает обработку ошибки создания файла.
		log.Printf("default configuration created: %s", cfg.ConfigFile) // Показывает путь созданного файла.
		return                                                          // Завершает работу после выполнения одноразовой команды.
	} // Завершает обработку команды создания конфигурации.
	if cfg.NoDaemon { // Подключает или создаёт консоль, чтобы foreground-режим показывал журнал и принимал Ctrl+C.
		if err := attachForegroundConsole(); err != nil { // Проверяет, доступна ли консоль для интерактивного режима.
			log.Fatal(err) // Завершает запуск, если foreground-режим нельзя корректно представить пользователю.
		} // Завершает обработку ошибки подключения консоли.
	} // Завершает подготовку консоли foreground-режима.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM) // Создаёт контекст, отменяемый системным сигналом завершения.
	defer cancel()                                                                           // Гарантирует освобождение ресурсов контекста при выходе из main.
	app := newApplication(ctx, cfg)                                                          // Собирает менеджер распознавания и состояние приложения.
	if cfg.NoDaemon {                                                                        // Выбирает foreground-режим без системного трея.
		if err := app.Toggle(); err != nil { // Запускает захват и распознавание сразу при запуске в foreground-режиме.
			log.Fatal(err) // Завершает запуск и показывает причину, если захват аудио не стартовал.
		} // Завершает проверку результата запуска диктовки.
		log.Printf("running in foreground; press Ctrl+C to stop") // Сообщает способ остановки foreground-процесса.
		<-ctx.Done()                                              // Ожидает Ctrl+C или системный сигнал завершения.
		if err := app.Stop(); err != nil {                        // Останавливает распознавание и освобождает аудиоресурсы.
			log.Printf("stop application: %v", err) // Записывает ошибку освобождения ресурсов.
		} // Завершает проверку остановки приложения.
		return // Завершает программу после остановки foreground-режима.
	} // Завершает выбор foreground-режима.
	t := tray.New(tray.Callbacks{ // Создаёт трей и передаёт ему обработчики действий меню.
		OnToggle: func() { // Назначает обработчик пункта включения/выключения диктовки.
			if err := app.Toggle(); err != nil { // Переключает захват и распознавание и проверяет ошибку запуска.
				log.Printf("toggle recognition: %v", err) // Записывает ошибку переключения в журнал.
			} // Завершает проверку результата переключения.
		}, // Завершает обработчик переключения диктовки.
		OnProvider: func(name string) { // Назначает обработчик выбора движка распознавания.
			if err := app.SwitchProvider(name); err != nil { // Переключает провайдера и при активности перезапускает пайплайн.
				log.Printf("switch provider: %v", err) // Записывает ошибку переключения провайдера.
			} // Завершает проверку результата переключения провайдера.
		}, // Завершает обработчик выбора провайдера.
		OnSettings: func() { // Назначает обработчик открытия пункта настроек и статуса.
			provider, language, microphone := app.Status()                                                // Получает текущий провайдер, язык и выбранный микрофон.
			log.Printf("Settings: provider=%s language=%s microphone=%s", provider, language, microphone) // Показывает текущее состояние в журнале.
		}, // Завершает обработчик настроек.
		OnQuit: func() { _ = app.Stop() }, // Останавливает активное распознавание при закрытии приложения.
	}) // Завершает передачу набора обработчиков в трей.
	hotkey, hotkeyErr := input.NewGlobalHotkey(cfg.Hotkey) // Регистрирует настроенное глобальное сочетание клавиш.
	if hotkeyErr != nil {                                  // Проверяет, удалось ли операционной системе зарегистрировать сочетание.
		log.Printf("global hotkey unavailable: %v", hotkeyErr) // Сообщает о проблеме, оставляя меню трея доступным.
	} else { // Настраивает обработку событий, если регистрация успешна.
		defer hotkey.Close() // Снимает регистрацию сочетания при выходе из main.
		go func() {          // Выносит чтение событий горячей клавиши в отдельную горутину.
			for { // Продолжает ожидать события до закрытия приложения или канала.
				select { // Ожидает либо отмену приложения, либо нажатие клавиши.
				case <-ctx.Done(): // Получает сигнал остановки приложения.
					return // Завершает горутину после отмены контекста.
				case _, ok := <-hotkey.Events(): // Читает очередное событие горячей клавиши.
					if !ok { // Проверяет, не завершил ли адаптер выдачу событий.
						return // Завершает горутину при закрытии канала горячей клавиши.
					} // Завершает проверку состояния канала событий.
					if err := app.Toggle(); err != nil { // Переключает диктовку и проверяет ошибку.
						log.Printf("toggle recognition from hotkey: %v", err) // Записывает ошибку переключения по горячей клавише.
					} // Завершает обработку результата переключения.
				} // Завершает выбор события или отмены контекста.
			} // Завершает цикл чтения событий горячей клавиши.
		}() // Запускает функцию-обработчик в отдельной горутине.
	} // Завершает настройку горячей клавиши.
	go func() { <-ctx.Done(); _ = app.Stop(); t.Close() }() // Останавливает ресурсы и закрывает трей при системной отмене.
	t.Run()                                                 // Запускает цикл сообщений трея и удерживает приложение до команды выхода.
}

// newApplication — собирает объект приложения и фабрики всех поддерживаемых
// провайдеров распознавания на базе конфигурации.
func newApplication(parent context.Context, cfg config.Config) *application {
	a := &application{cfg: cfg, ctx: parent}
	a.manager = recognizer.NewManager(map[string]recognizer.Factory{
		"vosk": func() (recognizer.SpeechRecognizer, error) {
			return vosk.New(vosk.Config{ModelPath: cfg.Vosk.ModelPath, SampleRate: 16000})
		},
		"whisper": func() (recognizer.SpeechRecognizer, error) {
			language := cfg.Whisper.Language
			if language == "" {
				language = cfg.Language
			}
			return whisper.New(whisper.Config{ModelPath: cfg.Whisper.ModelPath, Language: language})
		},
		"parakeet": func() (recognizer.SpeechRecognizer, error) {
			return parakeet.New(parakeet.Config{
				ModelDir: cfg.Parakeet.ModelDir, Language: cfg.Language,
			})
		},
		"google": func() (recognizer.SpeechRecognizer, error) {
			return cloud.NewGoogle(cloud.GoogleConfig{ProjectID: cfg.Cloud.Google.ProjectID, CredentialsFile: cfg.Cloud.Google.CredentialsFile, Language: cfg.Language})
		},
		"aws": func() (recognizer.SpeechRecognizer, error) {
			return cloud.NewAWS(cloud.AWSConfig{Region: cfg.Cloud.AWS.Region, Language: cfg.Language})
		},
		"oracle": func() (recognizer.SpeechRecognizer, error) {
			return cloud.NewOracle(cloud.OracleConfig{Region: cfg.Cloud.Oracle.Region, CompartmentID: cfg.Cloud.Oracle.CompartmentID, Language: cfg.Language})
		},
	})
	return a
}

// Toggle — переключает режим диктовки: останавливает распознавание, если оно
// активно, и запускает его, если выключено.
func (a *application) Toggle() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.enabled {
		return a.stopLocked()
	}
	return a.startLocked()
}

// startLocked — запускает захват с микрофона, переключает провайдера распознавания
// и поднимает фоновые горутины обработки аудио и сбора ошибок (вызывать под мьютексом).
func (a *application) startLocked() error {
	output, err := typewriter.New(a.cfg.Typewriter)
	if err != nil {
		return fmt.Errorf("configure typewriter: %w", err)
	}
	source, err := audio.NewMalgoSource(a.cfg.Microphone, a.cfg.SampleRate, 1)
	if err != nil {
		return fmt.Errorf("start microphone: %w", err)
	}
	runCtx, cancel := context.WithCancel(a.ctx)
	a.runCancel = cancel
	frames, sourceErrors := source.Frames(runCtx)
	pcm := make(chan []byte, 32)
	events, providerErrors, err := a.manager.Switch(runCtx, a.cfg.Provider, pcm)
	if err != nil {
		cancel()
		if closeErr := source.Close(); closeErr != nil {
			return errors.Join(err, closeErr)
		}
		return err
	}
	a.source = source
	a.pcm = pcm
	callbacks := input.TextCallbacks{
		OnPartialText: func(text string) { log.Printf("partial: %s", text) },
		OnFinalText:   func(text string) { log.Printf("final: %s", text) },
		Typewriter:    output,
	}
	dispatchErrors := callbacks.Dispatch(runCtx, events)
	a.enabled = true
	go a.processAudio(runCtx, frames, pcm)
	go a.observeErrors(runCtx, sourceErrors, providerErrors, dispatchErrors)
	return nil
}

// processAudio — читает кадры с микрофона, прогоняет их через аудио-конвейер
// (нормализация + кодирование в PCM 16 кГц mono) и пишет результат в канал PCM.
func (a *application) processAudio(ctx context.Context, frames <-chan audio.Frame, pcmOut chan []byte) {
	defer close(pcmOut)
	processor := audio.Pipeline{
		Stages:  []audio.Processor{audio.Normalizer{Gain: 1}},
		Encoder: audio.PCM16kMono{TargetRate: 16000},
	}
	for {
		select {
		case <-ctx.Done():
			return
		case frame, ok := <-frames:
			if !ok {
				return
			}
			pcm, err := processor.Process(frame)
			if err != nil {
				log.Printf("process audio: %v", err)
				continue
			}
			select {
			case pcmOut <- pcm:
			case <-ctx.Done():
				return
			}
		}
	}
}

// observeErrors — для каждого переданного канала ошибок запускает горутину,
// которая читает и логирует ошибки до отмены контекста.
func (a *application) observeErrors(ctx context.Context, channels ...<-chan error) {
	for _, channel := range channels {
		ch := channel
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case err, ok := <-ch:
					if !ok {
						return
					}
					if err != nil {
						log.Printf("runtime: %v", err)
					}
				}
			}
		}()
	}
}

// SwitchProvider — меняет провайдера распознавания; если диктовка активна,
// корректно перезапускает её с новым провайдером.
func (a *application) SwitchProvider(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.Provider = name
	if !a.enabled {
		return nil
	}
	return errors.Join(a.stopLocked(), a.startLocked())
}

// Status — возвращает текущие значения провайдера, языка и микрофона для показа в трее.
func (a *application) Status() (provider, language, microphone string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Provider, a.cfg.Language, a.cfg.Microphone
}

// Stop — публичная обёртка остановки приложения с блокировкой мьютекса.
func (a *application) Stop() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stopLocked()
}

// stopLocked — отменяет контекст запуска, останавливает провайдера и закрывает
// источник звука, возвращая объединённую ошибку (вызывать под мьютексом).
func (a *application) stopLocked() error {
	a.enabled = false
	if a.runCancel != nil {
		a.runCancel()
		a.runCancel = nil
	}
	providerErr := a.manager.Stop()
	var sourceErr error
	if a.source != nil {
		sourceErr = a.source.Close()
		a.source = nil
	}
	a.pcm = nil
	return errors.Join(providerErr, sourceErr)
}
