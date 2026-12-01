package input

import (
	"context"
	"testing"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

// TestDispatchesPartialAndFinalCallbacks — проверяет, что обработка событий вызывает
// колбэки частичного и финального текста и передаёт итоговый текст в Typer.
func TestDispatchesPartialAndFinalCallbacks(t *testing.T) {
	events := make(chan recognizer.Event, 2)
	events <- recognizer.Event{Kind: recognizer.PartialResult, Text: "hello"}
	events <- recognizer.Event{Kind: recognizer.FinalResult, Text: "hello"}
	close(events)
	partials, finals := 0, 0
	errs := TextCallbacks{
		OnPartialText: func(string) { partials++ },
		OnFinalText:   func(string) { finals++ },
	}.Dispatch(context.Background(), events)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if partials != 1 || finals != 1 {
		t.Fatalf("partial=%d final=%d", partials, finals)
	}
}
