//go:build !windows || !typer

package input

import (
	"context"
)

type SendInputTyper struct{}

// TypeText сообщает, что системный ввод текста недоступен на этой платформе.
func (SendInputTyper) TypeText(context.Context, string) error { return ErrInputUnavailable }
