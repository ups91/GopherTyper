package input

import (
	"context"
	"errors"
	"testing"

	"github.com/ups91/GopherTyper/internal/recognizer"
)

type fakeTypewriter struct {
	texts []string
	err   error
}

func (t *fakeTypewriter) TypeText(_ context.Context, text string) error {
	t.texts = append(t.texts, text)
	return t.err
}

// TestDispatchesPartialAndFinalCallbacks — проверяет, что обработка событий вызывает
// колбэки частичного и финального текста и передаёт итоговый текст typewriter.
func TestDispatchesPartialAndFinalCallbacks(t *testing.T) {
	events := make(chan recognizer.Event, 2)
	events <- recognizer.Event{Kind: recognizer.PartialResult, Text: "hello"}
	events <- recognizer.Event{Kind: recognizer.FinalResult, Text: "hello"}
	close(events)
	partials, finals := 0, 0
	writer := &fakeTypewriter{}
	errs := TextCallbacks{
		OnPartialText: func(string) { partials++ },
		OnFinalText:   func(string) { finals++ },
		Typewriter:    writer,
	}.Dispatch(context.Background(), events)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if partials != 1 || finals != 1 {
		t.Fatalf("partial=%d final=%d", partials, finals)
	}
	if len(writer.texts) != 1 || writer.texts[0] != "hello" {
		t.Fatalf("typewriter received %v, want [hello]", writer.texts)
	}
}

func TestDispatchSurfacesTypewriterErrors(t *testing.T) {
	want := errors.New("typewriter failed")
	events := make(chan recognizer.Event, 1)
	events <- recognizer.Event{Kind: recognizer.FinalResult, Text: "hello"}
	close(events)

	errs := TextCallbacks{Typewriter: &fakeTypewriter{err: want}}.Dispatch(context.Background(), events)
	err := <-errs
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped typewriter error", err)
	}
	if _, ok := <-errs; ok {
		t.Fatal("error channel should close after the typewriter fails")
	}
}
