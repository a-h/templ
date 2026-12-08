package testeventhandler

import (
	"context"
	"errors"
	"fmt"
	"go/scanner"
	"go/token"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/require"

	"github.com/a-h/templ/cmd/templ/generatecmd"
	"github.com/a-h/templ/generator"
)

func TestGoFileWritten(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{}))

	templContent := []byte(`package testgofilewritten

templ hello() {
	<div>Hello</div>
}
`)
	file, err := os.CreateTemp("", "*.templ")
	require.NoError(t, err, "failed to create temporary file")
	templFileName := file.Name()
	goFileName := strings.TrimSuffix(templFileName, ".templ") + "_templ.go"
	defer func() {
		_ = file.Close()
		if err := os.Remove(templFileName); err != nil {
			t.Logf("Warning: failed to remove temp file %s: %v", templFileName, err)
		}
		if err := os.Remove(goFileName); err != nil {
			t.Logf("Warning: failed to remove generated file %s: %v", goFileName, err)
		}
	}()

	_, err = file.Write(templContent)
	require.NoError(t, err, "failed to write templ content")
	require.NoError(t, file.Sync())

	dir := filepath.Dir(templFileName)
	fseh := generatecmd.NewFSEventHandler(log, dir, false, []generator.GenerateOpt{}, false, false, generatecmd.FileWriter, false)

	t.Run("first generation writes the Go file", func(t *testing.T) {
		result, err := fseh.HandleEvent(context.Background(), fsnotify.Event{Name: templFileName, Op: fsnotify.Create})
		require.NoError(t, err)
		require.True(t, result.GoFileWritten)
		_, err = os.Stat(goFileName)
		require.NoError(t, err, "expected generated Go file to exist")
	})

	t.Run("second generation with unchanged content does not write", func(t *testing.T) {
		now := time.Now().Add(time.Second)
		require.NoError(t, os.Chtimes(templFileName, now, now))
		result, err := fseh.HandleEvent(context.Background(), fsnotify.Event{Name: templFileName, Op: fsnotify.Write})
		require.NoError(t, err)
		require.False(t, result.GoFileWritten)
	})

	t.Run("fresh handler skips write when Go file on disk is up to date", func(t *testing.T) {
		goFileInfoBefore, err := os.Stat(goFileName)
		require.NoError(t, err)

		now := time.Now().Add(2 * time.Second)
		require.NoError(t, os.Chtimes(templFileName, now, now))

		freshHandler := generatecmd.NewFSEventHandler(log, dir, false, []generator.GenerateOpt{}, false, false, generatecmd.FileWriter, false)
		result, err := freshHandler.HandleEvent(context.Background(), fsnotify.Event{Name: templFileName, Op: fsnotify.Create})
		require.NoError(t, err)
		require.False(t, result.GoFileWritten)

		goFileInfoAfter, err := os.Stat(goFileName)
		require.NoError(t, err)
		require.True(t, goFileInfoBefore.ModTime().Equal(goFileInfoAfter.ModTime()))
	})

	t.Run("fresh handler writes when templ content has changed", func(t *testing.T) {
		changedContent := []byte(`package testgofilewritten

templ hello() {
	<div>Hello, World</div>
}
`)
		require.NoError(t, os.WriteFile(templFileName, changedContent, 0o644))

		freshHandler := generatecmd.NewFSEventHandler(log, dir, false, []generator.GenerateOpt{}, false, false, generatecmd.FileWriter, false)
		result, err := freshHandler.HandleEvent(context.Background(), fsnotify.Event{Name: templFileName, Op: fsnotify.Create})
		require.NoError(t, err)
		require.True(t, result.GoFileWritten)
	})
}

// extractErrorList unwraps errors until it finds a scanner.ErrorList
func extractErrorList(err error) (scanner.ErrorList, bool) {
	if err == nil {
		return nil, false
	}

	if list, ok := err.(scanner.ErrorList); ok {
		return list, true
	}

	return extractErrorList(errors.Unwrap(err))
}

func TestErrorLocationMapping(t *testing.T) {
	tests := []struct {
		name           string
		rawFileName    string
		errorPositions []token.Position
	}{
		{
			name:        "single error outputs location in srcFile",
			rawFileName: "single_error.templ.error",
			errorPositions: []token.Position{
				{Offset: 46, Line: 3, Column: 20},
			},
		},
		{
			name:        "multiple errors all output locations in srcFile",
			rawFileName: "multiple_errors.templ.error",
			errorPositions: []token.Position{
				{Offset: 41, Line: 3, Column: 15},
				{Offset: 101, Line: 7, Column: 22},
				{Offset: 126, Line: 10, Column: 1},
			},
		},
	}

	slog := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{}))
	var fw generatecmd.FileWriterFunc
	fseh := generatecmd.NewFSEventHandler(slog, ".", false, []generator.GenerateOpt{}, false, false, fw, false)

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// The raw files cannot end in .templ because they will cause the generator to fail. Instead,
			// we create a tmp file that ends in .templ only for the duration of the test.
			rawFile, err := os.Open(test.rawFileName)
			require.NoErrorf(t, err, "failed to open file %s", test.rawFileName)
			defer func() {
				require.NoErrorf(t, rawFile.Close(), "failed to close raw file %s", test.rawFileName)
			}()

			file, err := os.CreateTemp("", fmt.Sprintf("*%s.templ", test.rawFileName))
			require.NoErrorf(t, err, "failed to create a temporary file for %s", test.rawFileName)
			tempFileName := file.Name()
			defer func() {
				_ = file.Close()
				if err := os.Remove(tempFileName); err != nil {
					t.Logf("Warning: Failed to remove tmp file %s: %v", tempFileName, err)
				}
			}()

			_, err = io.Copy(file, rawFile)
			require.NoErrorf(t, err, "failed to copy %s to %s", test.rawFileName, tempFileName)

			// Ensure file is synced to disk and file pointer is at the beginning
			require.NoError(t, file.Sync())

			event := fsnotify.Event{Name: tempFileName, Op: fsnotify.Write}
			_, err = fseh.HandleEvent(context.Background(), event)
			require.Error(t, err)

			list, ok := extractErrorList(err)
			require.True(t, ok, "failed to extract ErrorList from error")
			require.Len(t, list, len(test.errorPositions))

			for i, err := range list {
				expected := test.errorPositions[i]
				expected.Filename = tempFileName

				if diff := cmp.Diff(expected, err.Pos); diff != "" {
					t.Errorf("Error position mismatch (-expected +actual):\n%s", diff)
				}
			}
		})
	}
}
