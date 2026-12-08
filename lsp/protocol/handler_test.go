package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/a-h/templ/lsp/jsonrpc2"
)

func TestCancelHandler(t *testing.T) {
	tests := []struct {
		name   string
		id     jsonrpc2.ID
		params json.RawMessage
		code   jsonrpc2.Code
	}{
		{name: "numeric ID", id: jsonrpc2.NewNumberID(42), params: json.RawMessage(`{"id":42}`)},
		{name: "string ID", id: jsonrpc2.NewStringID("42"), params: json.RawMessage(`{"id":"42"}`)},
		{name: "missing ID", id: jsonrpc2.NewNumberID(0), params: json.RawMessage(`{}`), code: jsonrpc2.ParseError},
		{name: "null ID", id: jsonrpc2.NewNumberID(0), params: json.RawMessage(`{"id":null}`), code: jsonrpc2.ParseError},
		{name: "fractional ID", id: jsonrpc2.NewNumberID(42), params: json.RawMessage(`{"id":42.5}`), code: jsonrpc2.ParseError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requestCtx context.Context
			handler := CancelHandler(func(ctx context.Context, _ jsonrpc2.Replier, _ jsonrpc2.Request) error {
				requestCtx = ctx
				return nil
			})
			call, err := jsonrpc2.NewCall(tt.id, "test", nil)
			if err != nil {
				t.Fatal(err)
			}
			reply := func(_ context.Context, _ any, err error) error { return err }
			if err := handler(t.Context(), reply, call); err != nil {
				t.Fatal(err)
			}
			notification, err := jsonrpc2.NewNotification(MethodCancelRequest, tt.params)
			if err != nil {
				t.Fatal(err)
			}
			err = handler(t.Context(), reply, notification)
			if tt.code != 0 {
				var rpcErr *jsonrpc2.Error
				if !errors.As(err, &rpcErr) || rpcErr.Code != tt.code || requestCtx.Err() != nil {
					t.Fatalf("notification returned %v and request context returned %v, want a parse error and an active request", err, requestCtx.Err())
				}
				return
			}
			if err != nil || requestCtx.Err() != context.Canceled {
				t.Fatalf("notification returned %v and request context returned %v, want nil and context.Canceled", err, requestCtx.Err())
			}
		})
	}
}
