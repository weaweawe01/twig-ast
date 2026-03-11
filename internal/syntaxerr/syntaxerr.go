package syntaxerr

import "fmt"

type Error struct {
	Kind    string
	Line    int
	Column  int
	Message string
}

func New(line int, column int, message string) *Error {
	return &Error{
		Kind:    "SyntaxError",
		Line:    line,
		Column:  column,
		Message: message,
	}
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s\nline: %d\ncolumn: %d\nmessage: %s", e.Kind, e.Line, e.Column, e.Message)
}

func As(err error) (*Error, bool) {
	if err == nil {
		return nil, false
	}
	syntaxErr, ok := err.(*Error)
	return syntaxErr, ok
}
