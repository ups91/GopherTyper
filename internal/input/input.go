package input

import (
	"context"
	"errors"

	"github.com/ups91/GopherTyper/internal/recognizer"
	"github.com/ups91/GopherTyper/internal/typewriter"
)

// Hotkey — интерфейс регистрирует и обслуживает глобальную горячую клавишу.
type Hotkey interface {
	// Events выдаёт уведомления о нажатии зарегистрированной горячей клавиши.
	Events() <-chan struct{}
	// Close снимает регистрацию клавиши и завершает обслуживающий цикл.
	Close() error
}

// ErrInputUnavailable возвращается, если текущая платформа не предоставляет адаптер ввода.
var ErrInputUnavailable = errors.New("input adapter unavailable on this platform")

// TextCallbacks — набор колбэков распознавания и компонент, через который
// финализированный текст отправляется выбранному typewriter.
type TextCallbacks struct {
	// OnPartialText получает изменяемый промежуточный текст для показа в интерфейсе.
	OnPartialText func(string)
	// OnFinalText получает окончательный текст распознанного сегмента.
	OnFinalText func(string)
	// Typewriter получает только финальный текст, если реализация задана.
	Typewriter typewriter.Typewriter
}

// Dispatch — запускает фоновую горутину, которая из потока событий распознавателя
// получает частичные и финальные результаты, вызывает колбэки и передаёт финальный текст.
func (c TextCallbacks) Dispatch(ctx context.Context, events <-chan recognizer.Event) <-chan error {
	errs := make(chan error, 1)
	go func() {
		defer close(errs)
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-events:
				if !ok {
					return
				}
				switch event.Kind {
				case recognizer.PartialResult:
					if c.OnPartialText != nil {
						c.OnPartialText(event.Text)
					}
				case recognizer.FinalResult:
					if c.OnFinalText != nil {
						c.OnFinalText(event.Text)
					}
					if c.Typewriter != nil {
						if err := c.Typewriter.TypeText(ctx, event.Text); err != nil {
							select {
							case errs <- err:
							case <-ctx.Done():
							}
							return
						}
					}
				}
			}
		}
	}()
	return errs
}
