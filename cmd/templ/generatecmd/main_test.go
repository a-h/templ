package generatecmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path"
	"regexp"
	"testing"
	"time"

	"github.com/a-h/templ/cmd/templ/testproject"
	"github.com/a-h/templ/runtime"
	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
)

func TestGenerate(t *testing.T) {
	t.Run("can print help", func(t *testing.T) {
		// templ generate -help
		stdout := &bytes.Buffer{}
		require.NoError(t, Run(context.Background(), stdout, io.Discard, []string{"-help"}))
		require.Contains(t, stdout.String(), "usage: templ generate")
	})
	t.Run("can generate a file in place", func(t *testing.T) {
		// templ generate -f templates.templ
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		defer func() {
			assert.NoError(t, os.RemoveAll(dir))
		}()

		// Delete the templates_templ.go file to ensure it is generated.
		require.NoError(t, os.Remove(path.Join(dir, "templates_templ.go")))

		// Run the generate command.
		require.NoError(t, Run(context.Background(), io.Discard, io.Discard, []string{"-f", path.Join(dir, "templates.templ")}))

		// Check the templates_templ.go file was created.
		_, err = os.Stat(path.Join(dir, "templates_templ.go"))
		require.NoError(t, err, "templates_templ.go was not created")
	})
	t.Run("check succeeds when files are up to date", func(t *testing.T) {
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		defer func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Logf("failed to remove temp dir: %v", err)
			}
		}()

		// First, generate the file so it is up to date.
		require.NoError(t, Run(context.Background(), io.Discard, io.Discard, []string{"-f", path.Join(dir, "templates.templ")}))

		// Now run in check mode; it should succeed.
		require.NoError(t, Run(context.Background(), io.Discard, io.Discard, []string{"-check", "-f", path.Join(dir, "templates.templ")}))
	})
	t.Run("check fails when files are out of date", func(t *testing.T) {
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		defer func() {
			if err := os.RemoveAll(dir); err != nil {
				t.Logf("failed to remove temp dir: %v", err)
			}
		}()

		// Delete the generated file to simulate stale output.
		require.NoError(t, os.Remove(path.Join(dir, "templates_templ.go")))

		err = Run(context.Background(), io.Discard, io.Discard, []string{"-check", "-f", path.Join(dir, "templates.templ")})
		require.ErrorContains(t, err, "not up to date:")
	})
	t.Run("can generate a file in watch mode", func(t *testing.T) {
		// templ generate -f templates.templ
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		defer func() {
			assert.NoError(t, os.RemoveAll(dir))
		}()

		// Delete the templates_templ.go file to ensure it is generated.
		require.NoError(t, os.Remove(path.Join(dir, "templates_templ.go")))
		ctx, cancel := context.WithCancel(context.Background())

		var eg errgroup.Group
		eg.Go(func() error {
			return Run(ctx, io.Discard, io.Discard, []string{"-path", dir, "-watch"})
		})

		// Check the templates_templ.go file was created, with backoff.
		devModeTextFileName := runtime.GetDevModeTextFileName(path.Join(dir, "templates_templ.go"))
		for i := range 5 {
			time.Sleep(time.Second * time.Duration(i))
			_, err = os.Stat(path.Join(dir, "templates_templ.go"))
			if err != nil {
				continue
			}
			_, err = os.Stat(devModeTextFileName)
			if err != nil {
				continue
			}
			break
		}
		assert.NoError(t, err, "template files were not created")

		cancel()
		assert.NoError(t, eg.Wait())

		// Check the templates_templ.txt file was removed.
		_, err = os.Stat(path.Join(dir, devModeTextFileName))
		assert.Error(t, err, "templates_templ.txt was not removed")
	})
	t.Run("a non-watch generate does not delete dev mode text files", func(t *testing.T) {
		// A one-off `templ generate` must not delete the dev mode text files
		// of a watch session that may still be running.
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		t.Cleanup(func() { removeDir(t, dir) })

		// Simulate a running watch session by creating its dev mode text file.
		txtFile := runtime.GetDevModeTextFileName(path.Join(dir, "templates.templ"))
		require.NoError(t, os.WriteFile(txtFile, []byte("existing content"), 0o644))
		t.Cleanup(func() { removeFile(t, txtFile) })

		require.NoError(t, Run(context.Background(), io.Discard, io.Discard, []string{"-path", dir}))
		_, err = os.Stat(txtFile)
		require.NoError(t, err)
	})
	t.Run("a missing dev mode text file is recreated on regeneration", func(t *testing.T) {
		// If the dev mode text file is deleted externally, the next generation
		// must rewrite it even when the template's literals are unchanged.
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err)
		t.Cleanup(func() { removeDir(t, dir) })

		fseh := NewFSEventHandler(slog.New(slog.DiscardHandler), dir, true, nil, false, false, FileWriter, false)
		templFile := path.Join(dir, "templates.templ")
		txtFile := runtime.GetDevModeTextFileName(templFile)
		t.Cleanup(func() { removeFile(t, txtFile) })

		event := fsnotify.Event{Name: templFile, Op: fsnotify.Create}
		_, err = fseh.HandleEvent(context.Background(), event)
		require.NoError(t, err, "first event")
		_, err = os.Stat(txtFile)
		require.NoError(t, err, "dev mode text file was not created")

		// Delete the file, then regenerate. Content is unchanged (so the hash
		// matches), but the mod time is bumped to trigger a new event.
		require.NoError(t, os.Remove(txtFile))
		future := time.Now().Add(time.Hour)
		require.NoError(t, os.Chtimes(templFile, future, future))
		_, err = fseh.HandleEvent(context.Background(), event)
		require.NoError(t, err, "second event")
		_, err = os.Stat(txtFile)
		require.NoError(t, err, "dev mode text file was not recreated after deletion")
	})
}

func removeDir(t *testing.T, dir string) {
	t.Helper()
	assert.NoError(t, os.RemoveAll(dir))
}

func removeFile(t *testing.T, name string) {
	t.Helper()
	if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("failed to remove %q: %v", name, err)
	}
}

func TestCheckWriter(t *testing.T) {
	t.Run("returns no changed files when content matches", func(t *testing.T) {
		dir := t.TempDir()
		f := path.Join(dir, "test.go")
		content := []byte("package main\n")
		require.NoError(t, os.WriteFile(f, content, 0o644))

		writer, getChanged := NewCheckWriter()
		require.NoError(t, writer(f, content))
		require.Empty(t, getChanged())
	})
	t.Run("records filename when content differs", func(t *testing.T) {
		dir := t.TempDir()
		f := path.Join(dir, "test.go")
		require.NoError(t, os.WriteFile(f, []byte("old content"), 0o644))

		writer, getChanged := NewCheckWriter()
		require.NoError(t, writer(f, []byte("new content")))
		require.Equal(t, []string{f}, getChanged())
	})
	t.Run("records filename when file does not exist", func(t *testing.T) {
		f := path.Join(t.TempDir(), "nonexistent.go")

		writer, getChanged := NewCheckWriter()
		require.NoError(t, writer(f, []byte("content")))
		require.Equal(t, []string{f}, getChanged())
	})
}

func TestDefaultWatchPattern(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		matches bool
	}{
		{
			name:    "empty file names do not match",
			input:   "",
			matches: false,
		},
		{
			name:    "*_templ.txt is no longer matched, Windows",
			input:   `C:\Users\adrian\github.com\a-h\templ\cmd\templ\testproject\strings_templ.txt`,
			matches: false,
		},
		{
			name:    "*_templ.txt is no longer matched, Unix",
			input:   "/Users/adrian/github.com/a-h/templ/cmd/templ/testproject/strings_templ.txt",
			matches: false,
		},
		{
			name:    "*.templ files match, Windows",
			input:   `C:\Users\adrian\github.com\a-h\templ\cmd\templ\testproject\templates.templ`,
			matches: true,
		},
		{
			name:    "*.templ files match, Unix",
			input:   "/Users/adrian/github.com/a-h/templ/cmd/templ/testproject/templates.templ",
			matches: true,
		},
		{
			name:    "*_templ.go files match, Windows",
			input:   `C:\Users\adrian\github.com\a-h\templ\cmd\templ\testproject\templates_templ.go`,
			matches: true,
		},
		{
			name:    "*_templ.go files match, Unix",
			input:   "/Users/adrian/github.com/a-h/templ/cmd/templ/testproject/templates_templ.go",
			matches: true,
		},
		{
			name:    "*.go files match, Windows",
			input:   `C:\Users\adrian\github.com\a-h\templ\cmd\templ\testproject\templates.go`,
			matches: true,
		},
		{
			name:    "*.go files match, Unix",
			input:   "/Users/adrian/github.com/a-h/templ/cmd/templ/testproject/templates.go",
			matches: true,
		},
		{
			name:    "*.css files do not match",
			input:   "/Users/adrian/github.com/a-h/templ/cmd/templ/testproject/templates.css",
			matches: false,
		},
	}
	wpRegexp, err := regexp.Compile(defaultWatchPattern)
	require.NoError(t, err, "failed to compile default watch pattern")
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			require.Equalf(t, test.matches, wpRegexp.MatchString(test.input), "matching %q", test.input)
		})
	}
}

func TestArgs(t *testing.T) {
	t.Run("Help is true if the help flag is set", func(t *testing.T) {
		_, _, help, err := NewArguments(io.Discard, io.Discard, []string{"-help"})
		require.NoError(t, err)
		require.True(t, help)
	})
	t.Run("Help is false if the help flag is not set", func(t *testing.T) {
		_, _, help, err := NewArguments(io.Discard, io.Discard, []string{})
		require.NoError(t, err)
		require.False(t, help)
	})
	t.Run("The worker count is set to the number of CPUs if not specified", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{})
		require.NoError(t, err)
		require.NotZero(t, args.WorkerCount)
	})
	t.Run("If toStdout is true, the file name must be specified", func(t *testing.T) {
		_, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-stdout"})
		require.Error(t, err)
	})
	t.Run("If toStdout is true, and the file name is specified, it writes to stdout", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-stdout", "-f", "output.templ"})
		require.NoError(t, err)
		require.Equal(t, "output.templ", args.FileName)
		require.NotNil(t, args.FileWriter)
	})
	t.Run("If the watchPattern is empty, it defaults to the default pattern", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{})
		require.NoError(t, err)
		require.Equal(t, defaultWatchPattern, args.WatchPattern.String())
	})
	t.Run("If the watchPattern is set, it is checked for validity", func(t *testing.T) {
		_, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-watch-pattern", "invalid[pattern"})
		require.Error(t, err)
	})
	t.Run("If the watch flag is set, watch is set to true", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-watch"})
		require.NoError(t, err)
		require.True(t, args.Watch)
	})
	t.Run("If the watch flag is not set, watch is false", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{})
		require.NoError(t, err)
		require.False(t, args.Watch)
	})
	t.Run("The cmd flag can be set to specify a command to run after generating", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-cmd", "echo hello"})
		require.NoError(t, err)
		require.Equal(t, "echo hello", args.Command)
	})
	t.Run("-check sets Check to true", func(t *testing.T) {
		args, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-check"})
		require.NoError(t, err)
		require.True(t, args.Check)
	})
	t.Run("-check with -watch returns an error", func(t *testing.T) {
		_, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-check", "-watch"})
		require.Error(t, err)
	})
	t.Run("-check with -stdout returns an error", func(t *testing.T) {
		_, _, _, err := NewArguments(io.Discard, io.Discard, []string{"-check", "-stdout", "-f", "test.templ"})
		require.Error(t, err)
	})
}
