//go:build !devspeech

package main

import (
	"context"
	"errors"
)

func runLocalVoice(context.Context, []string) error {
	return errors.New("voice is a development build (GPL espeak-ng isolation, LOCAL_FIRST §12.4): run `make local-voice`")
}
