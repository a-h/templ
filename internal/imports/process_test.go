package imports

import (
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ/cmd/templ/testproject"
	"github.com/a-h/templ/parser/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/txtar"
)

func TestFormatting(t *testing.T) {
	files, _ := filepath.Glob("testdata/*.txtar")
	assert.NotEmpty(t, files, "no test files found")
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			a, err := txtar.ParseFile(file)
			require.NoError(t, err, "failed to parse txtar file")
			require.Len(t, a.Files, 2)
			template, err := parser.ParseString(clean(a.Files[0].Data))
			require.NoError(t, err, "failed to parse template")
			template.Filepath = a.Files[0].Name
			tf, err := Process(template)
			require.NoError(t, err, "failed to process file")
			expected := string(a.Files[1].Data)
			actual := new(strings.Builder)
			require.NoError(t, tf.Write(actual))
			if diff := cmp.Diff(expected, actual.String()); diff != "" {
				t.Errorf("%s:\n%s", file, diff)
				t.Errorf("expected:\n%s", showWhitespace(expected))
				t.Errorf("actual:\n%s", showWhitespace(actual.String()))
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

func clean(b []byte) string {
	b = bytes.ReplaceAll(b, []byte("$\n"), []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\n"))
	return string(b)
}

func TestImport(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping test in short mode.")
		return
	}

	tests := []struct {
		name       string
		src        string
		assertions func(t *testing.T, updated string)
	}{
		{
			name: "hyphenated imports are retained when used",
			src: `package main

import "fmt"
import "github.com/a-h/templ/cmd/templ/testproject/css-classes"

templ Page(count int) {
	{ fmt.Sprintf("%d", count) }
	{ cssclasses.Header }
}
`,
			assertions: func(t *testing.T, updated string) {
				// The import should be retained because cssclasses.Header uses it
				// It should either be unnamed or named (cssclasses)
				assert.Contains(t, updated, "github.com/a-h/templ/cmd/templ/testproject/css-classes")
			},
		},
		{
			name: "named imports are retained",
			src: `package main

import "fmt"
import  cssclasses "github.com/a-h/templ/cmd/templ/testproject/css-classes"

templ Page(count int) {
	{ fmt.Sprintf("%d", count) }
	{ cssclasses.Header }
}
`,
			assertions: func(t *testing.T, updated string) {
				assert.Equal(t, 1, strings.Count(updated, `cssclasses "github.com/a-h/templ/cmd/templ/testproject/css-classes"`))
				assert.Equal(t, 1, strings.Count(updated, "github.com/a-h/templ/cmd/templ/testproject/css-classes"))
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			// Create test project.
			dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
			require.NoError(t, err, "failed to create test project")
			defer func() {
				assert.NoError(t, os.RemoveAll(dir))
			}()

			// Load the templates.templ file.
			filePath := path.Join(dir, "templates.templ")
			require.NoError(t, os.WriteFile(filePath, []byte(test.src), 0660))

			// Parse the new file.
			template, err := parser.Parse(filePath)
			require.NoError(t, err, "failed to parse template")
			template.Filepath = filePath
			tf, err := Process(template)
			require.NoError(t, err, "failed to process file")

			// Write it back out after processing.
			buf := new(strings.Builder)
			require.NoError(t, tf.Write(buf))

			// Assert.
			test.assertions(t, buf.String())
		})
	}
}
