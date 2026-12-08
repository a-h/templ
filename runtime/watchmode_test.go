package runtime

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetWatchedString(t *testing.T) {
	tests := []struct {
		name      string
		watchRoot string
		fileName  string
		expected  string
	}{
		{
			name:      "returns default value when file is outside watch root",
			watchRoot: "/root",
			fileName:  "/other/fileoutside_templ.go",
			expected:  "templ_file_value",
		},
		{
			name:      "uses cache when file is inside watch root",
			watchRoot: "/root",
			fileName:  "/root/fileinside_templ.go",
			expected:  "txt_file_value",
		},
		{
			name:      "uses cache when watch root is not set (legacy behaviour)",
			watchRoot: "",
			fileName:  "/root/file_templ.go",
			expected:  "txt_file_value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange.
			tmpDir := t.TempDir()

			// We have to actually make the file because GetWatchedString checks
			// the file's mod time to determine whether to use the cache or read
			// from disk.
			testFile := filepath.Join(tmpDir, tt.fileName)
			require.NoError(t, os.MkdirAll(filepath.Dir(testFile), 0755))
			require.NoError(t, os.WriteFile(testFile, []byte("test"), 0644))

			resolvedPath, err := filepath.EvalSymlinks(testFile)
			require.NoError(t, err)
			txtFile := GetDevModeTextFileName(resolvedPath)
			require.NoError(t, os.WriteFile(txtFile, []byte("txt_file_value"), 0644))

			watchRootPath := filepath.Join(tmpDir, tt.watchRoot)
			require.NoError(t, os.MkdirAll(watchRootPath, 0755))
			loader := NewStringLoader(watchRootPath)

			// Act.
			actual, err := loader.GetWatchedString(testFile, 1, "templ_file_value")
			require.NoError(t, err)

			// Assert.
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestWatchMode(t *testing.T) {
	t.Setenv("TEMPL_DEV_MODE_ROOT", "/tmp")

	t.Run("GetDevModeTextFileName respects the TEMPL_DEV_MODE_ROOT environment variable", func(t *testing.T) {
		expected := "/tmp/templ_14a26e43676c091fa17a7f4eccbbf62a44339e3cc6454b9a82c042227a21757f.txt"
		actual := GetDevModeTextFileName("test.templ")
		assert.Equal(t, expected, actual)
	})
	t.Run("GetDevModeTextFileName replaces _templ.go with .templ", func(t *testing.T) {
		expected := "/tmp/templ_14a26e43676c091fa17a7f4eccbbf62a44339e3cc6454b9a82c042227a21757f.txt"
		actual := GetDevModeTextFileName("test_templ.go")
		assert.Equal(t, expected, actual)
	})
	t.Run("GetDevModeTextFileName accepts absolute Linux paths", func(t *testing.T) {
		expected := "/tmp/templ_629591f679da14bbba764530c2965c6c8d3a8931f0ba867104c2ec441691ae22.txt"
		actual := GetDevModeTextFileName("/home/user/test.templ")
		assert.Equal(t, expected, actual)
	})
	t.Run("GetDevModeTextFileName accepts absolute Windows paths, which are normalized to Unix style before hashing", func(t *testing.T) {
		expected := "/tmp/templ_f0321c47222350b736aaa2d18a2b313be03da4fd4ebd80af5745434d8776376f.txt"
		actual := GetDevModeTextFileName(`C:\Windows\System32\test.templ`)
		assert.Equal(t, expected, actual)
	})
}

// writeWatchFiles creates a _templ.go file in dir and its dev mode .txt file, and returns
// the paths of both.
func writeWatchFiles(t testing.TB, dir, value string) (templFile, txtFile string) {
	t.Helper()
	templFile = filepath.Join(dir, "file_templ.go")
	if err := os.WriteFile(templFile, []byte("test"), 0644); err != nil {
		t.Fatalf("failed to write templ file: %v", err)
	}
	resolvedPath, err := filepath.EvalSymlinks(templFile)
	if err != nil {
		t.Fatalf("failed to eval symlinks for test file: %v", err)
	}
	txtFile = GetDevModeTextFileName(resolvedPath)
	if err := os.WriteFile(txtFile, []byte(value), 0644); err != nil {
		t.Fatalf("failed to write txt file: %v", err)
	}
	return templFile, txtFile
}

func TestGetWatchedStringThrottle(t *testing.T) {
	start := time.Now()
	// Explicit mtimes keep the change visible on filesystems with coarse timestamps. The
	// first is well in the past, like any .txt file that wasn't just written.
	firstModTime := start.Add(-time.Hour)
	tests := []struct {
		name     string
		elapsed  time.Duration
		modTime  time.Time
		expected string
	}{
		{
			name:     "cached strings are returned within the check interval",
			elapsed:  50 * time.Millisecond,
			modTime:  start.Add(-time.Minute),
			expected: "first",
		},
		{
			name:     "changed strings are returned after the check interval",
			elapsed:  150 * time.Millisecond,
			modTime:  start.Add(-time.Minute),
			expected: "second",
		},
		{
			name:     "cached strings are returned after the check interval when the mod time is unchanged",
			elapsed:  150 * time.Millisecond,
			modTime:  firstModTime,
			expected: "first",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange.
			tmpDir := t.TempDir()
			t.Setenv("TEMPL_DEV_MODE_ROOT", tmpDir)
			templFile, txtFile := writeWatchFiles(t, tmpDir, "first")
			require.NoError(t, os.Chtimes(txtFile, firstModTime, firstModTime))
			loader := NewStringLoader(tmpDir)
			loader.Now = func() time.Time { return start }
			_, err := loader.GetWatchedString(templFile, 1, "templ_file_value")
			require.NoError(t, err)

			// Act.
			require.NoError(t, os.WriteFile(txtFile, []byte("second"), 0644))
			require.NoError(t, os.Chtimes(txtFile, tt.modTime, tt.modTime))
			loader.Now = func() time.Time { return start.Add(tt.elapsed) }
			actual, err := loader.GetWatchedString(templFile, 1, "templ_file_value")

			// Assert.
			require.NoError(t, err)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestGetWatchedStringRetriesMissingFile(t *testing.T) {
	// Arrange.
	tmpDir := t.TempDir()
	t.Setenv("TEMPL_DEV_MODE_ROOT", tmpDir)
	loader := NewStringLoader(tmpDir)
	templFile := filepath.Join(tmpDir, "file_templ.go")
	_, err := loader.GetWatchedString(templFile, 1, "templ_file_value")
	require.Error(t, err, "before creating the file")

	// Act.
	writeWatchFiles(t, tmpDir, "txt_file_value")
	actual, err := loader.GetWatchedString(templFile, 1, "templ_file_value")

	// Assert.
	require.NoError(t, err, "after creating the file")
	assert.Equal(t, "txt_file_value", actual)
}

func BenchmarkGetWatchedString(b *testing.B) {
	tmpDir := b.TempDir()
	b.Setenv("TEMPL_DEV_MODE_ROOT", tmpDir)
	// A path a few directories deep, like a component in a real project.
	dir := filepath.Join(tmpDir, "project", "internal", "components", "page")
	if err := os.MkdirAll(dir, 0755); err != nil {
		b.Fatalf("failed to create directory: %v", err)
	}
	templFile, _ := writeWatchFiles(b, dir, "txt_file_value")
	loader := NewStringLoader(tmpDir)
	for b.Loop() {
		if _, err := loader.GetWatchedString(templFile, 1, "templ_file_value"); err != nil {
			b.Fatalf("unexpected error: %v", err)
		}
	}
}
