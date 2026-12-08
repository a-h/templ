package parser

import (
	"testing"

	"github.com/a-h/parse"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChildrenExpressionParser(t *testing.T) {
	var tests = []struct {
		name     string
		input    string
		expected *ChildrenExpression
	}{
		{
			name:  "standard",
			input: `{ children...}`,
			expected: &ChildrenExpression{
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 14, Line: 0, Col: 14},
				},
			},
		},
		{
			name:  "condensed",
			input: `{children...}`,
			expected: &ChildrenExpression{
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 13, Line: 0, Col: 13},
				},
			},
		},
		{
			name:  "extra spaces",
			input: `{  children...  }`,
			expected: &ChildrenExpression{
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 17, Line: 0, Col: 17},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := parse.NewInput([]byte(tt.input))
			result, ok, err := childrenExpression.Parse(input)
			require.NoError(t, err)
			assert.Truef(t, ok, "failed to parse at %d", input.Index())
			if diff := cmp.Diff(tt.expected, result); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestChildrenExpressionParserAllocsOK(t *testing.T) {
	RunParserAllocTest(t, childrenExpression, true, 3, `{ children... }`)
}

func TestChildrenExpressionParserAllocsSkip(t *testing.T) {
	RunParserAllocTest(t, childrenExpression, false, 2, ``)
}
