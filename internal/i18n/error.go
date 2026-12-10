package i18n

import "strings"

// messageError keeps errors independent of the live UI language and preserves
// underlying OS/IO errors for errors.Is and errors.As. Plain Error defaults to
// Chinese for diagnostics outside the UI.
type messageError struct {
	key   string
	args  []any
	cause error
}

func (e *messageError) Error() string { return Default().Describe(e) }
func (e *messageError) Unwrap() error { return e.cause }

func Error(key string, args ...any) error {
	return &messageError{key: key, args: args}
}

// Wrap renders cause as the last positional argument of the translated message.
func Wrap(key string, cause error, args ...any) error {
	return &messageError{key: key, args: args, cause: cause}
}

func (c *Catalog) Describe(err error) string {
	if e, ok := err.(*messageError); ok {
		if e.cause == nil {
			return c.Text(e.key, e.args...)
		}
		return c.Text(e.key, append(append([]any(nil), e.args...), c.Describe(e.cause))...)
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var lines []string
		for _, cause := range joined.Unwrap() {
			lines = append(lines, c.Describe(cause))
		}
		return strings.Join(lines, "\n")
	}
	if err == nil {
		return ""
	}
	return err.Error()
}
