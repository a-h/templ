package ignorefile

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected Patterns
	}{
		{
			name:     "empty file returns no patterns",
			content:  "",
			expected: nil,
		},
		{
			name:     "comments and blank lines are skipped",
			content:  "# comment\n\n# another comment\n",
			expected: nil,
		},
		{
			name:     "non-comment lines are returned as patterns",
			content:  "# Ignore test fixtures.\ngenerator/test-*\n\n# Ignore vendor.\nvendor\n",
			expected: Patterns{"generator/test-*", "vendor"},
		},
		{
			name:     "leading and trailing whitespace is trimmed",
			content:  "  generator/test-*  \n",
			expected: Patterns{"generator/test-*"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".templignore")
			require.NoError(t, os.WriteFile(path, []byte(tt.content), 0644))
			got, err := Parse(path)
			require.NoError(t, err)
			require.Len(t, got, len(tt.expected))
			for i := range got {
				assert.Equalf(t, tt.expected[i], got[i], "pattern %d", i)
			}
		})
	}
}

func TestParseMissingFile(t *testing.T) {
	got, err := Parse(filepath.Join(t.TempDir(), "nonexistent"))
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestMatches(t *testing.T) {
	tests := []struct {
		name     string
		patterns Patterns
		path     string
		expected bool
	}{
		{
			name:     "nil patterns never match",
			patterns: nil,
			path:     "anything",
			expected: false,
		},
		{
			name:     "literal pattern matches the same path",
			patterns: Patterns{"vendor"},
			path:     "vendor",
			expected: true,
		},
		{
			name:     "glob pattern matches a directory",
			patterns: Patterns{"generator/test-*"},
			path:     "generator/test-foo",
			expected: true,
		},
		{
			name:     "glob pattern matches a file inside a matched directory",
			patterns: Patterns{"generator/test-*"},
			path:     "generator/test-foo/bar.templ",
			expected: true,
		},
		{
			name:     "glob pattern does not match unrelated paths",
			patterns: Patterns{"generator/test-*"},
			path:     "generator/real-code/bar.templ",
			expected: false,
		},
		{
			name:     "star matches files in the same directory",
			patterns: Patterns{"*.bak"},
			path:     "foo.bak",
			expected: true,
		},
		{
			name:     "star does not match files in subdirectories",
			patterns: Patterns{"*.bak"},
			path:     "dir/foo.bak",
			expected: false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, tt.patterns.Matches(tt.path))
		})
	}
}

func TestShouldSkipFunc(t *testing.T) {
	t.Run("missing file returns a function that never skips", func(t *testing.T) {
		skip, err := ShouldSkipFunc(t.TempDir(), ".templignore_fmt")
		require.NoError(t, err)
		assert.False(t, skip("anything"))
	})
	t.Run("existing file returns a function that matches patterns", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".templignore_fmt"), []byte("generator/test-*\n"), 0644))
		skip, err := ShouldSkipFunc(dir, ".templignore_fmt")
		require.NoError(t, err)
		assert.True(t, skip("generator/test-foo"))
		assert.False(t, skip("generator/real-code"))
	})
}
