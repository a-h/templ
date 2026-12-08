package modcheck

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
)

func TestWalkUp(t *testing.T) {
	t.Run("finds go.mod in a parent directory", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/test\n"), 0600))
		subdir := filepath.Join(dir, "child")
		require.NoError(t, os.Mkdir(subdir, 0700))
		got, err := WalkUp(subdir)
		require.NoError(t, err)
		require.Equal(t, dir, got)
	})
	t.Run("returns an error when go.mod is missing", func(t *testing.T) {
		_, err := WalkUp(t.TempDir())
		require.EqualError(t, err, "could not find go.mod file")
	})
}

func TestCheckMissingModuleDirective(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		contents string
	}{
		{name: "empty file"},
		{name: "go directive only", contents: "go 1.26.0\n"},
		{name: "templ dependency without module", contents: "require github.com/a-h/templ v0.3.0\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(tt.contents), 0600))
			require.EqualError(t, Check(dir), "go.mod file is missing a module directive")
		})
	}
}

func TestPatchGoVersion(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "go 1.20",
			expected: "1.20",
		},
		{
			input:    "go 1.20.123",
			expected: "1.20.123",
		},
		{
			input:    "go 1.20.1",
			expected: "1.20.1",
		},
		{
			input:    "go 1.20rc1",
			expected: "1.20rc1",
		},
		{
			input:    "go 1.15",
			expected: "1.15",
		},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			input := "module github.com/a-h/templ\n\n" + string(test.input) + "\n" + "toolchain go1.27.9\n"
			mf, err := modfile.Parse("go.mod", []byte(input), nil)
			require.NoError(t, err, "failed to parse go.mod")
			assert.Equal(t, test.expected, mf.Go.Version)
		})
	}
}
