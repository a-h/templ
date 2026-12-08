package run_test

import (
	"context"
	"embed"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/a-h/templ/cmd/templ/generatecmd/run"
	"github.com/stretchr/testify/require"
)

//go:embed testprogram/*
var testprogram embed.FS

func TestGoRun(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping test in short mode.")
	}

	// Copy testprogram to a temporary directory.
	dir, err := os.MkdirTemp("", "testprogram")
	require.NoError(t, err, "failed to make test directory")
	files, err := testprogram.ReadDir("testprogram")
	require.NoError(t, err, "failed to read embedded directory")
	for _, file := range files {
		srcFileName := "testprogram/" + file.Name()
		srcData, err := testprogram.ReadFile(srcFileName)
		require.NoErrorf(t, err, "failed to read source file %q", srcFileName)
		tgtFileName := filepath.Join(dir, file.Name())
		require.NoErrorf(t, os.WriteFile(tgtFileName, srcData, 0644), "failed to write target file %q", tgtFileName)
	}
	// Rename the go.mod.embed file to go.mod.
	require.NoError(t, os.Rename(filepath.Join(dir, "go.mod.embed"), filepath.Join(dir, "go.mod")))

	tests := []struct {
		name string
		cmd  string
	}{
		{
			name: "Well behaved programs get shut down",
			cmd:  "go run .",
		},
		{
			name: "Badly behaved programs get shut down",
			cmd:  "go run . -badly-behaved",
		},
		{
			name: "Shell constructs work",
			cmd:  "go run . && echo done",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			cmd, err := run.Run(ctx, dir, tt.cmd)
			require.NoError(t, err, "failed to run program")

			time.Sleep(1 * time.Second)

			pid := cmd.Process.Pid

			require.NoError(t, run.KillAll())

			// Check the parent process is no longer running.
			require.Errorf(t, cmd.Process.Signal(os.Signal(syscall.Signal(0))), "process %d is still running", pid)
			// Check that the child was stopped.
			body, err := readResponse("http://localhost:7777")
			require.Errorf(t, err, "child process is still running: %s", body)
		})
	}
}

func readResponse(url string) (body string, err error) {
	resp, err := http.Get(url)
	if err != nil {
		return body, err
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		_ = resp.Body.Close()
		return body, err
	}
	if err = resp.Body.Close(); err != nil {
		return body, err
	}
	return string(b), nil
}
