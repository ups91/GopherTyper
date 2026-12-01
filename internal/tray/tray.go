package tray

import (
	"errors"
	"sync"

	"fyne.io/systray"
)

// Callbacks связывает действия меню трея с командами приложения.
type Callbacks struct {
	// OnToggle переключает активность распознавания речи.
	OnToggle func()
	// OnProvider запрашивает переключение на провайдера с указанным именем.
	OnProvider func(string)
	// OnSettings открывает или отображает текущие настройки приложения.
	OnSettings func()
	// OnQuit выполняет очистку приложения при завершении работы.
	OnQuit func()
}

// Tray управляет значком и контекстным меню приложения в системной области уведомлений.
type Tray struct {
	callbacks Callbacks
	once      sync.Once
}

// New создаёт икону трея с переданными колбэками.
func New(callbacks Callbacks) *Tray { return &Tray{callbacks: callbacks} }

// Run запускает цикл сообщений трея и блокируется до его закрытия.
func (t *Tray) Run() { systray.Run(t.onReady, t.onExit) }

// onReady инициализирует меню трея и запускает горутину обработки кликов по элементам.
func (t *Tray) onReady() {
	systray.SetIcon(iconBytes)
	systray.SetTitle("GopherTyper")
	systray.SetTooltip("GopherTyper speech dictation")
	toggle := systray.AddMenuItem("Включить / выключить распознавание", "Переключить диктовку")
	providers := systray.AddMenuItem("Провайдер распознавания", "Выбрать движок")
	vosk := providers.AddSubMenuItem("Vosk", "Локальный потоковый движок")
	whisper := providers.AddSubMenuItem("Whisper", "Распознавание окнами")
	parakeet := providers.AddSubMenuItem("Parakeet TDT", "Локальная офлайн-модель; результаты по паузам")
	google := providers.AddSubMenuItem("Google Cloud", "Каркас облачного провайдера")
	aws := providers.AddSubMenuItem("AWS Transcribe", "Каркас облачного провайдера")
	oracle := providers.AddSubMenuItem("Oracle Cloud", "Каркас облачного провайдера")
	settings := systray.AddMenuItem("Настройки / статус", "Открыть настройки")
	quit := systray.AddMenuItem("Выход", "Остановить приложение")
	go func() {
		for {
			select {
			case <-toggle.ClickedCh:
				if t.callbacks.OnToggle != nil {
					t.callbacks.OnToggle()
				}
			case <-vosk.ClickedCh:
				t.provider("vosk")
			case <-whisper.ClickedCh:
				t.provider("whisper")
			case <-parakeet.ClickedCh:
				t.provider("parakeet")
			case <-google.ClickedCh:
				t.provider("google")
			case <-aws.ClickedCh:
				t.provider("aws")
			case <-oracle.ClickedCh:
				t.provider("oracle")
			case <-settings.ClickedCh:
				if t.callbacks.OnSettings != nil {
					t.callbacks.OnSettings()
				}
			case <-quit.ClickedCh:
				if t.callbacks.OnQuit != nil {
					t.callbacks.OnQuit()
				}
				systray.Quit()
				return
			}
		}
	}()
}

// provider вызывает колбэк изменения провайдера, если он задан.
func (t *Tray) provider(name string) {
	if t.callbacks.OnProvider != nil {
		t.callbacks.OnProvider(name)
	}
}

// onExit вызывает колбэк выхода один раз.
func (t *Tray) onExit() {
	t.once.Do(func() {
		if t.callbacks.OnQuit != nil {
			t.callbacks.OnQuit()
		}
	})
}

// Close завершает работу трея.
func (t *Tray) Close() error {
	if t == nil {
		return errors.New("nil tray")
	}
	systray.Quit()
	return nil
}
