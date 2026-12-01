package input

import (
	"context"
	"errors"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

// TextTyper — интерфейс вводит произнесённый текст в целевую систему.
type TextTyper interface {
	// TypeText вводит текст в целевое окно или возвращает ошибку платформенного адаптера.
	TypeText(context.Context, string) error
}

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
// финализированный текст отправляется в систему ввода.
type TextCallbacks struct {
	// OnPartialText получает изменяемый промежуточный текст для показа в интерфейсе.
	OnPartialText func(string)
	// OnFinalText получает окончательный текст распознанного сегмента.
	OnFinalText func(string)
	// Typer вводит только финальный текст, если адаптер задан.
	Typer TextTyper
}

// Dispatch — запускает фоновую горутину, которая из потока событий распознавателя
// получает частичные и финальные результаты, вызывает колбэки и отправляет текст через Typer.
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
					if c.Typer != nil {
						if err := c.Typer.TypeText(ctx, event.Text); err != nil {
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
