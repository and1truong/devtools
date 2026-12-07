package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime/debug"

	"github.com/egoist/mygo"

	"ccviewer/internal/redact"
)

// RedactErrors is the middleware that redacts every error a bound method
// returns before it reaches a page. It recovers panics too: MyGo would
// otherwise send and log the panic value as it is.
func RedactErrors(ctx context.Context, call mygo.CallInfo, next func(context.Context) (any, error)) (result any, err error) {
	defer func() {
		if r := recover(); r != nil {
			msg := redact.String(fmt.Sprintf("panic: %v", r))
			log.Printf("panic in %s: %s\n%s", call.Method, msg, redact.String(string(debug.Stack())))
			result, err = nil, errors.New(msg)
		}
	}()
	result, err = next(ctx)
	return result, redact.Error(err)
}
