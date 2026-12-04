package pdf

import (
	"context"
	"errors"
	"strings"
)

const (
	ErrUnknown           = "UNKNOWN_ERROR"
	ErrNavigation        = "NAVIGATION_FAILED"
	ErrBrowserConnection = "BROWSER_CONNECTION_FAILED"
	ErrPDFGeneration     = "PDF_GENERATION_FAILED"
	ErrTimeout           = "TIMEOUT"
)

func ClassifyError(err error) (code, message string) {
	if err == nil {
		return ErrUnknown, "An unknown error occurred"
	}
	msg := err.Error()
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return ErrTimeout, msg
	case strings.Contains(msg, "net::"):
		return ErrNavigation, msg
	case strings.Contains(msg, "Protocol error"), strings.Contains(msg, "launch browser"), strings.Contains(msg, "open page"):
		return ErrBrowserConnection, msg
	case strings.Contains(msg, "PrintToPDF"):
		return ErrPDFGeneration, msg
	}
	return ErrUnknown, msg
}
