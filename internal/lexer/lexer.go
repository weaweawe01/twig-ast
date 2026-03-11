package lexer

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/weaweawe01/twig-ast/internal/syntaxerr"
)

type TokenType int

const (
	TokenText TokenType = iota
	TokenVar
	TokenBlock
)

type Token struct {
	Type   TokenType
	Value  string
	Offset int
	Line   int
	Column int
}

func ScanTemplate(source string) ([]Token, error) {
	return ScanNamedTemplate(source, "template")
}

func ScanNamedTemplate(source string, templateName string) ([]Token, error) {
	var tokens []Token
	pos := 0

	for pos < len(source) {
		switch {
		case strings.HasPrefix(source[pos:], "{{"):
			start := pos
			pos += 2
			// Handle whitespace control: {{-
			trimLeft := false
			if pos < len(source) && source[pos] == '-' {
				trimLeft = true
				pos++
			}
			end := strings.Index(source[pos:], "}}")
			if end == -1 {
				line, column := lineColumnAt(source, start)
				_ = column
				return nil, syntaxerr.New(line, 0, fmt.Sprintf("Unclosed %q in %q at line %d.", "variable", templateName, line))
			}
			value := source[pos : pos+end]
			// Handle whitespace control: -}}
			if strings.HasSuffix(value, "-") {
				value = value[:len(value)-1]
			}
			if trimLeft && len(tokens) > 0 && tokens[len(tokens)-1].Type == TokenText {
				tokens[len(tokens)-1].Value = strings.TrimRight(tokens[len(tokens)-1].Value, " \t\n\r")
			}
			line, column := lineColumnAt(source, start)
			tokens = append(tokens, Token{Type: TokenVar, Value: strings.TrimSpace(value), Offset: start, Line: line, Column: column})
			pos += end + 2
		case strings.HasPrefix(source[pos:], "{%"):
			start := pos
			pos += 2
			// Handle whitespace control: {%-
			trimLeft := false
			if pos < len(source) && source[pos] == '-' {
				trimLeft = true
				pos++
			}
			end := strings.Index(source[pos:], "%}")
			if end == -1 {
				line, column := lineColumnAt(source, start)
				_ = column
				return nil, syntaxerr.New(line, 0, fmt.Sprintf("Unclosed %q in %q at line %d.", "block", templateName, line))
			}
			value := source[pos : pos+end]
			// Handle whitespace control: -%}
			trimRight := false
			if strings.HasSuffix(value, "-") {
				value = value[:len(value)-1]
				trimRight = true
			}
			if trimLeft && len(tokens) > 0 && tokens[len(tokens)-1].Type == TokenText {
				tokens[len(tokens)-1].Value = strings.TrimRight(tokens[len(tokens)-1].Value, " \t\n\r")
			}
			line, column := lineColumnAt(source, start)
			tagValue := strings.TrimSpace(value)
			tokens = append(tokens, Token{Type: TokenBlock, Value: tagValue, Offset: start, Line: line, Column: column})
			pos += end + 2

			// Handle verbatim tag: everything until {% endverbatim %} is raw text
			// Must be before whitespace skipping to preserve raw text
			if tagValue == "verbatim" {
				endTag := "{% endverbatim %}"
				endIdx := strings.Index(source[pos:], endTag)
				if endIdx == -1 {
					eline, _ := lineColumnAt(source, pos)
					return nil, syntaxerr.New(eline, 0, fmt.Sprintf("Unclosed %q tag in %q.", "verbatim", templateName))
				}
				rawText := source[pos : pos+endIdx]
				if rawText != "" {
					rline, rcol := lineColumnAt(source, pos)
					tokens = append(tokens, Token{Type: TokenText, Value: rawText, Offset: pos, Line: rline, Column: rcol})
				}
				pos += endIdx
				// Now add the endverbatim block token
				evstart := pos
				pos += len(endTag)
				eline, ecol := lineColumnAt(source, evstart)
				tokens = append(tokens, Token{Type: TokenBlock, Value: "endverbatim", Offset: evstart, Line: eline, Column: ecol})
				pos = skipWhitespace(source, pos)
			} else {
				// Skip leading whitespace after block end (like PHP does)
				if trimRight {
					pos = skipWhitespace(source, pos)
				} else {
					pos = skipWhitespace(source, pos)
				}
			}
		case strings.HasPrefix(source[pos:], "{#"):
			start := pos
			pos += 2
			end := strings.Index(source[pos:], "#}")
			if end == -1 {
				line, column := lineColumnAt(source, start)
				_ = column
				return nil, syntaxerr.New(line, 0, fmt.Sprintf("Unclosed %q in %q at line %d.", "comment", templateName, line))
			}
			pos += end + 2
			// Skip leading whitespace after comment end (like PHP does)
			pos = skipWhitespace(source, pos)
		default:
			start := pos
			next := nextDelimiter(source[pos:])
			text := source[pos:]
			if next >= 0 {
				text = source[pos : pos+next]
				pos += next
			} else {
				pos = len(source)
			}
			if text != "" {
				line, column := lineColumnAt(source, start)
				tokens = append(tokens, Token{Type: TokenText, Value: text, Offset: start, Line: line, Column: column})
			}
		}
	}

	return tokens, nil
}

func nextDelimiter(source string) int {
	indexes := []int{
		indexOrMax(strings.Index(source, "{{")),
		indexOrMax(strings.Index(source, "{%")),
		indexOrMax(strings.Index(source, "{#")),
	}
	min := -1
	for _, idx := range indexes {
		if idx == -1 {
			continue
		}
		if min == -1 || idx < min {
			min = idx
		}
	}
	return min
}

func indexOrMax(v int) int {
	if v < 0 {
		return -1
	}
	return v
}

func lineColumnAt(source string, offset int) (int, int) {
	line := 1
	column := 1
	for i := 0; i < offset && i < len(source); i++ {
		if source[i] == '\n' {
			line++
			column = 1
			continue
		}
		column++
	}
	return line, column
}

// skipWhitespace skips leading whitespace characters and returns the new position
func skipWhitespace(source string, pos int) int {
	for pos < len(source) && unicode.IsSpace(rune(source[pos])) {
		pos++
	}
	return pos
}
