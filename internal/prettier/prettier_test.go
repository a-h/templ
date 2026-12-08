package prettier

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/tools/txtar"
)

func Test(t *testing.T) {
	archive, err := txtar.ParseFile("testdata.txtar")
	require.NoError(t, err)
	for i := 0; i < len(archive.Files)-1; i += 2 {
		require.Equalf(t, archive.Files[i].Name, archive.Files[i+1].Name, "test archive file pair at index %d", i)
		t.Run(archive.Files[i].Name, func(t *testing.T) {
			inputData := archive.Files[i].Data
			expectedData := archive.Files[i+1].Data
			input := strings.TrimSpace(string(inputData))
			expected := strings.TrimSpace(string(expectedData))
			actual, err := Run(input, archive.Files[i].Name, DefaultCommand())
			require.NoError(t, err)
			assert.Equal(t, expected, strings.TrimSpace(actual))
		})
	}
}

func TestIsAvailable(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping IsAvailable test in short mode")
	}
	tests := []struct {
		name     string
		command  string
		expected bool
	}{
		{name: "existing commands return true", command: "ls -lah", expected: true},
		{name: "non-existent commands return false", command: "templ_non_existent_command --use-tabs --stdin-filepath $TEMPL_PRETTIER_FILENAME", expected: false},
		{name: "empty commands return false", command: "", expected: false},
		{name: "whitespace-only commands return false", command: " \t\r\n", expected: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equalf(t, tt.expected, IsAvailable(tt.command), "IsAvailable(%q)", tt.command)
		})
	}
}

func TestDefaultCommand(t *testing.T) {
	bothAvailable := func(name string) (string, error) {
		if name == "prettier" || name == "prettierd" {
			return "/usr/bin/" + name, nil
		}
		return "", fmt.Errorf("not found")
	}
	onlyPrettier := func(name string) (string, error) {
		if name == "prettier" {
			return "/usr/bin/prettier", nil
		}
		return "", fmt.Errorf("not found")
	}
	onlyPrettierd := func(name string) (string, error) {
		if name == "prettierd" {
			return "/usr/bin/prettierd", nil
		}
		return "", fmt.Errorf("not found")
	}
	neitherAvailable := func(name string) (string, error) {
		return "", fmt.Errorf("not found")
	}

	tests := []struct {
		name     string
		shell    string
		lookPath func(string) (string, error)
		want     string
	}{
		{
			name:     "prefers prettier when both are available",
			shell:    "/bin/bash",
			lookPath: bothAvailable,
			want:     "prettier --use-tabs --stdin-filepath $TEMPL_PRETTIER_FILENAME",
		},
		{
			name:     "uses prettier when only prettier is available",
			shell:    "/bin/bash",
			lookPath: onlyPrettier,
			want:     "prettier --use-tabs --stdin-filepath $TEMPL_PRETTIER_FILENAME",
		},
		{
			name:     "falls back to prettierd when prettier is not available",
			shell:    "/bin/bash",
			lookPath: onlyPrettierd,
			want:     "prettierd --use-tabs --stdin-filepath $TEMPL_PRETTIER_FILENAME",
		},
		{
			name:     "returns prettier command when neither is available",
			shell:    "/bin/bash",
			lookPath: neitherAvailable,
			want:     "prettier --use-tabs --stdin-filepath $TEMPL_PRETTIER_FILENAME",
		},
		{
			name:     "nushell uses prettierd when prettier is not available",
			shell:    "/usr/bin/nu",
			lookPath: onlyPrettierd,
			want:     "prettierd --use-tabs --stdin-filepath $env.TEMPL_PRETTIER_FILENAME",
		},
		{
			name:     "nushell prefers prettier when both are available",
			shell:    "/usr/bin/nu",
			lookPath: bothAvailable,
			want:     "prettier --use-tabs --stdin-filepath $env.TEMPL_PRETTIER_FILENAME",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, defaultCommand(tt.shell, tt.lookPath))
		})
	}
}

func TestGetCommand(t *testing.T) {
	tests := []struct {
		name     string
		goos     string
		shell    string
		command  string
		wantPath string
		wantArgs []string
	}{
		{
			name:     "nushell uses a custom command",
			goos:     "linux",
			shell:    "/usr/bin/nu",
			command:  nuCommands["prettier"],
			wantPath: "/usr/bin/nu",
			wantArgs: []string{"/usr/bin/nu", "-c", nuCommands["prettier"]},
		},
		{
			name:     "bash uses the default posix command",
			goos:     "linux",
			shell:    "/bin/bash",
			command:  posixCommands["prettier"],
			wantPath: "/bin/bash",
			wantArgs: []string{"/bin/bash", "-c", posixCommands["prettier"]},
		},
		{
			name:     "zsh uses the default posix command",
			goos:     "linux",
			shell:    "/bin/zsh",
			command:  posixCommands["prettier"],
			wantPath: "/bin/zsh",
			wantArgs: []string{"/bin/zsh", "-c", posixCommands["prettier"]},
		},
		{
			name:     "empty shell defaults to the default posix command",
			goos:     "linux",
			shell:    "",
			command:  posixCommands["prettier"],
			wantPath: "/bin/sh",
			wantArgs: []string{"/bin/sh", "-c", posixCommands["prettier"]},
		},
		{
			name:     "windows uses cmd.exe regardless of shell",
			goos:     "windows",
			shell:    "C:\\Program Files\\PowerShell\\pwsh.exe",
			command:  "prettier --stdin-filepath test.html",
			wantPath: "cmd.exe",
			wantArgs: []string{"cmd.exe", "/C", "prettier --stdin-filepath test.html"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := getCommand(tt.goos, tt.shell, tt.command)
			assert.Equal(t, tt.wantPath, cmd.Path)
			assert.Equal(t, tt.wantArgs, cmd.Args)
		})
	}
}
