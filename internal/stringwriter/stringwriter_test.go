package stringwriter

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type failingWriter struct {
	writes int
}

func (w *failingWriter) Write(p []byte) (n int, err error) {
	w.writes++
	return 0, errors.New("write failed")
}

func TestWriteStrings(t *testing.T) {
	t.Run("strings are written in order", func(t *testing.T) {
		var sb strings.Builder
		require.NoError(t, WriteStrings(&sb, "a", "", "b", "c"))
		assert.Equal(t, "abc", sb.String())
	})
	t.Run("writing stops at the first error", func(t *testing.T) {
		w := &failingWriter{}
		require.Error(t, WriteStrings(w, "a", "b"))
		assert.Equal(t, 1, w.writes)
	})
}
