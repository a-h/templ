package runtime

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

var wasClosed bool

type closable struct {
	*httptest.ResponseRecorder
}

func (c *closable) Close() error {
	wasClosed = true
	return nil
}

func TestBuffer(t *testing.T) {
	underlying := httptest.NewRecorder()
	w, _ := GetBuffer(&closable{underlying})
	t.Run("can write to a buffer", func(t *testing.T) {
		_, err := w.Write([]byte("A"))
		assert.NoError(t, err)
	})
	t.Run("can write a string to a buffer", func(t *testing.T) {
		_, err := w.WriteString("A")
		assert.NoError(t, err)
	})
	t.Run("can flush a buffer", func(t *testing.T) {
		assert.NoError(t, w.Flush())
	})
	t.Run("can close a buffer", func(t *testing.T) {
		assert.NoError(t, w.Close())
		assert.True(t, wasClosed)
	})
	t.Run("can get the size of a buffer", func(t *testing.T) {
		assert.Equal(t, DefaultBufferSize, w.Size())
	})
	t.Run("can reset a buffer", func(t *testing.T) {
		w.Reset(underlying)
	})
	assert.Equal(t, "AA", underlying.Body.String())
}

type failStream struct {
}

var errTest = errors.New("test error")

func (f *failStream) Write(p []byte) (n int, err error) {
	return 0, errTest
}

func (f *failStream) Close() error {
	return errTest
}

func TestBufferErrors(t *testing.T) {
	w, _ := GetBuffer(&failStream{})
	t.Run("close errors are returned", func(t *testing.T) {
		assert.Same(t, errTest, w.Close())
	})
}
