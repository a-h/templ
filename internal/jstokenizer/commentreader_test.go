package jstokenizer

import (
	"testing"

	"github.com/a-h/parse"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCommentReaderReadsComments(t *testing.T) {
	tests := []struct {
		name       string
		before     []string
		input      string
		expected   string
		expectedOK bool
	}{
		{
			name:       "a single line comment ends at a line feed",
			input:      "// a\nb",
			expected:   "// a\n",
			expectedOK: true,
		},
		{
			name:       "a single line comment ends at a line separator",
			input:      "// a b",
			expected:   "// a ",
			expectedOK: true,
		},
		{
			name:       "a single line comment ends at a paragraph separator",
			input:      "// a b",
			expected:   "// a ",
			expectedOK: true,
		},
		{
			name:       "a multi-line comment ends at its closing delimiter",
			input:      "/* a */b",
			expected:   "/* a */",
			expectedOK: true,
		},
		{
			name:       "an HTML open comment comments out the rest of the line",
			before:     []string{"a"},
			input:      "<!-- a\nb",
			expected:   "<!-- a\n",
			expectedOK: true,
		},
		{
			name:       "a hashbang at the start of the source is a comment",
			input:      "#! a\nb",
			expected:   "#! a\n",
			expectedOK: true,
		},
		{
			name:       "a hashbang after whitespace is not a comment",
			before:     []string{" "},
			input:      "#! a\nb",
			expectedOK: false,
		},
		{
			name:       "an HTML close comment at the start of the source is a comment",
			input:      "--> a\nb",
			expected:   "--> a\n",
			expectedOK: true,
		},
		{
			name:       "an HTML close comment after whitespace at the start of a line is a comment",
			before:     []string{"a", "\n", " "},
			input:      "--> a\nb",
			expected:   "--> a\n",
			expectedOK: true,
		},
		{
			name:       "an HTML close comment after a line separator is a comment",
			before:     []string{"a", " "},
			input:      "--> a\nb",
			expected:   "--> a\n",
			expectedOK: true,
		},
		{
			name:       "an HTML close comment after code on the same line is not a comment",
			before:     []string{"a"},
			input:      "--> a\nb",
			expectedOK: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reader := newCommentReader()
			for _, token := range tt.before {
				reader.Record(token)
			}
			actual, ok, err := reader.Read(parse.NewInput([]byte(tt.input)))
			require.NoError(t, err)
			require.Equal(t, tt.expectedOK, ok)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestCommentReaderReadsAnHTMLCloseCommentAfterAMultiLineCommentAtTheStartOfALine(t *testing.T) {
	reader := newCommentReader()
	pi := parse.NewInput([]byte("/* a */ --> b"))
	_, ok, err := reader.Read(pi)
	require.NoError(t, err)
	require.True(t, ok, "expected a multi-line comment")
	actual, ok, err := reader.Read(pi)
	require.NoError(t, err)
	assert.True(t, ok, "expected a comment")
	assert.Equal(t, "--> b", actual)
}
