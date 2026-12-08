package proxy

import (
	"context"
	"log/slog"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	lsp "github.com/a-h/templ/lsp/protocol"
)

// mockClient records the parameters it receives.
type mockClient struct {
	applyEditParams         *lsp.ApplyWorkspaceEditParams
	publishDiagnosticParams *lsp.PublishDiagnosticsParams
	showDocumentParams      *lsp.ShowDocumentParams
}

func (m *mockClient) ShowDocument(ctx context.Context, params *lsp.ShowDocumentParams) (*lsp.ShowDocumentResult, error) {
	m.showDocumentParams = params
	return &lsp.ShowDocumentResult{Success: true}, nil
}

func (m *mockClient) ApplyEdit(ctx context.Context, params *lsp.ApplyWorkspaceEditParams) (*lsp.ApplyWorkspaceEditResponse, error) {
	m.applyEditParams = params
	return &lsp.ApplyWorkspaceEditResponse{Applied: true}, nil
}

func (m *mockClient) PublishDiagnostics(ctx context.Context, params *lsp.PublishDiagnosticsParams) error {
	m.publishDiagnosticParams = params
	return nil
}

func (m *mockClient) Progress(context.Context, *lsp.ProgressParams) error { return nil }
func (m *mockClient) WorkDoneProgressCreate(context.Context, *lsp.WorkDoneProgressCreateParams) error {
	return nil
}
func (m *mockClient) LogMessage(context.Context, *lsp.LogMessageParams) error   { return nil }
func (m *mockClient) ShowMessage(context.Context, *lsp.ShowMessageParams) error { return nil }
func (m *mockClient) ShowMessageRequest(context.Context, *lsp.ShowMessageRequestParams) (*lsp.MessageActionItem, error) {
	return nil, nil
}
func (m *mockClient) Telemetry(context.Context, any) error                              { return nil }
func (m *mockClient) RegisterCapability(context.Context, *lsp.RegistrationParams) error { return nil }
func (m *mockClient) UnregisterCapability(context.Context, *lsp.UnregistrationParams) error {
	return nil
}
func (m *mockClient) Configuration(context.Context, *lsp.ConfigurationParams) ([]any, error) {
	return nil, nil
}
func (m *mockClient) WorkspaceFolders(context.Context) ([]lsp.WorkspaceFolder, error) {
	return nil, nil
}

func TestApplyEditConvertsWorkspaceEdit(t *testing.T) {
	mock := &mockClient{}
	cache := NewSourceMapCache()
	cache.Set("file:///project/component.templ", newTestSourceMap())
	log := slog.Default()
	client := Client{
		Log:             log,
		Target:          mock,
		SourceMapCache:  cache,
		DiagnosticCache: NewDiagnosticCache(),
	}

	_, err := client.ApplyEdit(context.Background(), &lsp.ApplyWorkspaceEditParams{
		Edit: lsp.WorkspaceEdit{
			DocumentChanges: []lsp.TextDocumentEdit{
				{
					TextDocument: lsp.OptionalVersionedTextDocumentIdentifier{
						TextDocumentIdentifier: lsp.TextDocumentIdentifier{URI: "file:///project/component_templ.go"},
					},
					Edits: []lsp.TextEdit{{Range: goRange(), NewText: "newName"}},
				},
				{
					TextDocument: lsp.OptionalVersionedTextDocumentIdentifier{
						TextDocumentIdentifier: lsp.TextDocumentIdentifier{URI: "file:///project/main.go"},
					},
					Edits: []lsp.TextEdit{{Range: lsp.Range{Start: lsp.Position{Line: 3, Character: 0}, End: lsp.Position{Line: 3, Character: 5}}, NewText: "newName"}},
				},
			},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, mock.applyEditParams)
	// The _templ.go document change should be converted.
	assert.Equal(t, lsp.DocumentURI("file:///project/component.templ"), mock.applyEditParams.Edit.DocumentChanges[0].TextDocument.URI)
	if diff := cmp.Diff(templRange(), mock.applyEditParams.Edit.DocumentChanges[0].Edits[0].Range); diff != "" {
		t.Errorf("expected range to be converted (-want +got):\n%s", diff)
	}
	// The .go document change should be unchanged.
	assert.Equal(t, lsp.DocumentURI("file:///project/main.go"), mock.applyEditParams.Edit.DocumentChanges[1].TextDocument.URI)
}

func TestPublishDiagnosticsDropsGoFiles(t *testing.T) {
	mock := &mockClient{}
	cache := NewSourceMapCache()
	log := slog.Default()
	client := Client{
		Log:             log,
		Target:          mock,
		SourceMapCache:  cache,
		DiagnosticCache: NewDiagnosticCache(),
	}

	err := client.PublishDiagnostics(context.Background(), &lsp.PublishDiagnosticsParams{
		URI: "file:///project/main.go",
		Diagnostics: []lsp.Diagnostic{
			{
				Range:   lsp.Range{Start: lsp.Position{Line: 5, Character: 0}, End: lsp.Position{Line: 5, Character: 10}},
				Message: "undefined variable",
			},
		},
	})
	require.NoError(t, err)
	// Diagnostics for regular .go files should be dropped because the Go
	// extension publishes those directly.
	assert.Nil(t, mock.publishDiagnosticParams)
}

func TestPublishDiagnosticsConvertsTemplGoFiles(t *testing.T) {
	mock := &mockClient{}
	cache := NewSourceMapCache()
	cache.Set("file:///project/component.templ", newTestSourceMap())
	log := slog.Default()
	client := Client{
		Log:             log,
		Target:          mock,
		SourceMapCache:  cache,
		DiagnosticCache: NewDiagnosticCache(),
	}

	err := client.PublishDiagnostics(context.Background(), &lsp.PublishDiagnosticsParams{
		URI: "file:///project/component_templ.go",
		Diagnostics: []lsp.Diagnostic{
			{
				Range:   lsp.Range{Start: lsp.Position{Line: 15, Character: 20}, End: lsp.Position{Line: 15, Character: 30}},
				Message: "unused variable",
			},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, mock.publishDiagnosticParams)
	assert.Equal(t, lsp.DocumentURI("file:///project/component.templ"), mock.publishDiagnosticParams.URI)
	diag := mock.publishDiagnosticParams.Diagnostics[0]
	assert.Equal(t, lsp.Position{Line: 5, Character: 10}, diag.Range.Start)
}

func TestShowDocument(t *testing.T) {
	goSelection := goRange()
	templSelection := templRange()
	tests := []struct {
		name     string
		input    lsp.ShowDocumentParams
		expected lsp.ShowDocumentParams
	}{
		{
			name: "_templ.go URIs and selections are converted to templ",
			input: lsp.ShowDocumentParams{
				URI:       "file:///project/component_templ.go",
				TakeFocus: true,
				Selection: &goSelection,
			},
			expected: lsp.ShowDocumentParams{
				URI:       "file:///project/component.templ",
				TakeFocus: true,
				Selection: &templSelection,
			},
		},
		{
			name: "_templ.go URIs without a selection are converted to templ",
			input: lsp.ShowDocumentParams{
				URI: "file:///project/component_templ.go",
			},
			expected: lsp.ShowDocumentParams{
				URI: "file:///project/component.templ",
			},
		},
		{
			name: "external URLs are forwarded unchanged",
			input: lsp.ShowDocumentParams{
				URI:      "https://pkg.go.dev/fmt",
				External: true,
			},
			expected: lsp.ShowDocumentParams{
				URI:      "https://pkg.go.dev/fmt",
				External: true,
			},
		},
		{
			name: "go URIs are forwarded unchanged",
			input: lsp.ShowDocumentParams{
				URI:       "file:///project/main.go",
				Selection: &goSelection,
			},
			expected: lsp.ShowDocumentParams{
				URI:       "file:///project/main.go",
				Selection: &goSelection,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockClient{}
			cache := NewSourceMapCache()
			cache.Set("file:///project/component.templ", newTestSourceMap())
			client := Client{
				Log:             slog.Default(),
				Target:          mock,
				SourceMapCache:  cache,
				DiagnosticCache: NewDiagnosticCache(),
			}

			result, err := client.ShowDocument(context.Background(), &tt.input)
			require.NoError(t, err)
			assert.True(t, result.Success)
			require.NotNil(t, mock.showDocumentParams)
			if diff := cmp.Diff(tt.expected, *mock.showDocumentParams); diff != "" {
				t.Errorf("unexpected params (-want +got):\n%s", diff)
			}
		})
	}
}
