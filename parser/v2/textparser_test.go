package parser

import (
	"strings"
	"testing"

	"github.com/a-h/parse"
	"github.com/google/go-cmp/cmp"
)

func TestTextParser(t *testing.T) {
	var tests = []struct {
		name     string
		input    string
		expected *Text
	}{
		{
			name:  "Text ends at an element start",
			input: `abcdef<a href="https://example.com">More</a>`,
			expected: &Text{
				Value: "abcdef",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 6, Line: 0, Col: 6},
				},
			},
		},
		{
			name:  "Text ends at a templ expression start",
			input: `abcdef{ "test" }`,
			expected: &Text{
				Value: "abcdef",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 6, Line: 0, Col: 6},
				},
			},
		},
		{
			name:  "Text may contain spaces",
			input: `abcdef ghijk{ "test" }`,
			expected: &Text{
				Value: "abcdef ghijk",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 12, Line: 0, Col: 12},
				},
			},
		},
		{
			name:  "Text may contain named references",
			input: `abcdef&nbsp;ghijk{ "test" }`,
			expected: &Text{
				Value: "abcdef&nbsp;ghijk",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 17, Line: 0, Col: 17},
				},
			},
		},
		{
			name:  "Text may contain base 10 numeric references",
			input: `abcdef&#32;ghijk{ "test" }`,
			expected: &Text{
				Value: "abcdef&#32;ghijk",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 16, Line: 0, Col: 16},
				},
			},
		},
		{
			name:  "Text may contain hexadecimal numeric references",
			input: `abcdef&#x20;ghijk{ "test" }`,
			expected: &Text{
				Value: "abcdef&#x20;ghijk",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 17, Line: 0, Col: 17},
				},
			},
		},
		{
			name:  "Multiline text is collected line by line",
			input: "Line 1\nLine 2",
			expected: &Text{
				Value: "Line 1",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 6, Line: 0, Col: 6},
				},
				TrailingSpace: "\n",
			},
		},
		{
			name:  "Text ends before inline templ element expression",
			input: "Left: @left()",
			expected: &Text{
				Value: "Left:",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 5, Line: 0, Col: 5},
				},
				TrailingSpace: " ",
			},
		},
		{
			name:  "Text containing @ without preceding space is plain text",
			input: "user@example.com\n",
			expected: &Text{
				Value: "user@example.com",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 16, Line: 0, Col: 16},
				},
				TrailingSpace: "\n",
			},
		},
		{
			name:  "Text ends before tab-prefixed templ element expression",
			input: "Left:\t@left()",
			expected: &Text{
				Value: "Left:",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 5, Line: 0, Col: 5},
				},
				TrailingSpace: " ",
			},
		},
		{
			name:  "Multiline text is collected line by line (Windows)",
			input: "Line 1\r\nLine 2",
			expected: &Text{
				Value: "Line 1",
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 6, Line: 0, Col: 6},
				},
				TrailingSpace: "\n",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := parse.NewInput([]byte(tt.input))
			actual, ok, err := textParser.Parse(input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !ok {
				t.Fatalf("unexpected failure for input %q", tt.input)
			}
			if diff := cmp.Diff(tt.expected, actual); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestTextParserNonASCIISpaces(t *testing.T) {
	// HTML doesn't treat these characters as whitespace, so they're text content.
	tests := map[string]string{
		"no-break space":            "\u00a0",
		"ideographic space":         "\u3000",
		"em space":                  "\u2003",
		"surrounded by ASCII space": " \u00a0 ",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			src := "package p\n\ntempl f(a, b string) {\n\t<p>" + content + "</p>\n\t<p>{ a }" + content + "{ b }</p>\n}\n"
			tf, err := ParseString(src)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			var formatted strings.Builder
			if err := tf.Write(&formatted); err != nil {
				t.Fatalf("unexpected write error: %v", err)
			}
			if got := strings.Count(formatted.String(), strings.Trim(content, " ")); got != 2 {
				t.Errorf("expected the content to be kept twice, got %d in %q", got, formatted.String())
			}
		})
	}
}
