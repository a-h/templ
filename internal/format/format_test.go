package format

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ/internal/prettier"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/txtar"
)

func TestFormatting(t *testing.T) {
	if !prettier.IsAvailable(prettier.DefaultCommand()) {
		t.Skip("Prettier is not available, skipping formatting tests")
	}
	files, _ := filepath.Glob("testdata/*.txt")
	assert.NotEmpty(t, files, "no test files found")
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			t.Parallel()
			a, err := txtar.ParseFile(file)
			require.NoError(t, err)
			require.Len(t, a.Files, 2)
			actual, _, err := Templ(a.Files[0].Data, "", Config{PrettierRequired: true})
			require.NoError(t, err, "first format pass")
			expected := string(a.Files[1].Data)
			if diff := cmp.Diff(expected, string(actual)); diff != "" {
				t.Errorf("Expected:\n%s\nActual:\n%s\n", showWhitespace(expected), showWhitespace(string(actual)))

				expectedLines := strings.Split(expected, "\n")
				actualLines := strings.Split(string(actual), "\n")
				assert.Len(t, actualLines, len(expectedLines))
			}

			secondPass, _, err := Templ(actual, "", Config{PrettierRequired: true})
			require.NoError(t, err, "second format pass")
			if diff := cmp.Diff(string(actual), string(secondPass)); diff != "" {
				t.Errorf("expected formatting to be idempotent, but second pass differs:\n%s", diff)
			}
		})
	}
}

func showWhitespace(s string) string {
	s = strings.ReplaceAll(s, "\n", "⏎\n")
	s = strings.ReplaceAll(s, "\t", "→")
	s = strings.ReplaceAll(s, " ", "·")
	return s
}
