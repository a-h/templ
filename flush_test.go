package templ

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type flushableErrorWriter struct {
	lastFlushPos    int
	pos             int
	sb              strings.Builder
	flushedSections []string
}

func (f *flushableErrorWriter) Write(p []byte) (n int, err error) {
	n, err = f.sb.Write(p)
	if err != nil {
		return
	}
	if n < len(p) {
		err = io.ErrShortWrite
	}
	f.pos += n
	return
}

func (f *flushableErrorWriter) Flush() error {
	f.flushedSections = append(f.flushedSections, f.sb.String()[f.lastFlushPos:f.pos])
	f.lastFlushPos = f.pos
	return nil
}

type flushableWriter struct {
	lastFlushPos    int
	pos             int
	sb              strings.Builder
	flushedSections []string
}

func (f *flushableWriter) Write(p []byte) (n int, err error) {
	n, err = f.sb.Write(p)
	if err != nil {
		return
	}
	if n < len(p) {
		err = io.ErrShortWrite
	}
	f.pos += n
	return
}

func (f *flushableWriter) Flush() {
	f.flushedSections = append(f.flushedSections, f.sb.String()[f.lastFlushPos:f.pos])
	f.lastFlushPos = f.pos
}

func TestFlush(t *testing.T) {
	t.Run("errors in child components are propagated", func(t *testing.T) {
		expectedErr := fmt.Errorf("test error")
		child := ComponentFunc(func(ctx context.Context, w io.Writer) error {
			return expectedErr
		})

		sb := new(strings.Builder)
		ctx := WithChildren(context.Background(), child)

		err := Flush().Render(ctx, sb)
		require.Same(t, expectedErr, err)
	})
	t.Run("can render to a flushable error writer", func(t *testing.T) {
		child := ComponentFunc(func(ctx context.Context, w io.Writer) error {
			_, err := w.Write([]byte("hello"))
			return err
		})

		b := &flushableErrorWriter{}
		ctx := WithChildren(context.Background(), child)

		// Render the FlushComponent to the buffer
		require.NoError(t, Flush().Render(ctx, b))
		require.Equal(t, []string{"hello"}, b.flushedSections)
	})
	t.Run("can render to a flushable writer", func(t *testing.T) {
		child := ComponentFunc(func(ctx context.Context, w io.Writer) error {
			_, err := w.Write([]byte("hello"))
			return err
		})

		b := &flushableWriter{}
		ctx := WithChildren(context.Background(), child)

		// Render the FlushComponent to the buffer
		require.NoError(t, Flush().Render(ctx, b))
		require.Equal(t, []string{"hello"}, b.flushedSections)
	})
	t.Run("non-flushable streams are a no-op", func(t *testing.T) {
		sb := new(strings.Builder)
		require.NoError(t, Flush().Render(context.Background(), sb))
	})
}
