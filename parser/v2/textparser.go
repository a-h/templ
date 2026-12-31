package parser

import (
	"strings"
	"unicode"

	"github.com/a-h/parse"
)

var tagTemplOrNewLine = parse.Any(parse.Rune('<'), parse.Rune('{'), parse.Rune('}'), parse.String(" @"), parse.String("\t@"), parse.String("\r\n"), parse.Rune('\n'))

var textBody = parse.StringUntil(tagTemplOrNewLine)

var textParser = parse.Func(func(pi *parse.Input) (n Node, ok bool, err error) {
	from := pi.Position()

	// Read until a tag or templ expression opens.
	t := &Text{}
	if t.Value, ok, err = textBody.Parse(pi); err != nil || !ok {
		return
	}
	// Only skip ASCII whitespace, which is all that the whitespace parsers consume.
	// Other Unicode spaces, such as U+00A0, are text content.
	if strings.Trim(t.Value, " \t\n\v\f\r") == "" {
		return t, false, nil
	}
	if _, ok = pi.Peek(1); !ok {
		err = parse.Error("textParser: unterminated text, expected tag open, templ expression open, or newline", from)
		return
	}
	t.Range = NewRange(from, pi.Position())

	// Elide any void element closing tags.
	if _, _, err = voidElementCloser.Parse(pi); err != nil {
		return
	}

	// Parse trailing whitespace.
	ws, _, err := parse.Whitespace.Parse(pi)
	if err != nil {
		return t, false, err
	}
	t.TrailingSpace, err = NewTrailingSpace(ws)
	if err != nil {
		return t, false, err
	}

	return t, true, nil
})

func isWhitespace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}
