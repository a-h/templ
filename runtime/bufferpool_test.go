package runtime

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBufferPool(t *testing.T) {
	t.Run("can get a buffer from the pool", func(t *testing.T) {
		w, existing := GetBuffer(new(bytes.Buffer))
		assert.NotNil(t, w)
		assert.False(t, existing)
		assert.NoError(t, ReleaseBuffer(w))
	})
	t.Run("can get an existing buffer from the pool", func(t *testing.T) {
		w, existing := GetBuffer(new(bytes.Buffer))
		assert.NotNil(t, w)
		assert.False(t, existing)

		w, existing = GetBuffer(w)
		assert.NotNil(t, w)
		assert.True(t, existing)
		assert.NoError(t, ReleaseBuffer(w))
	})
	t.Run("can release any writer without error", func(t *testing.T) {
		assert.NoError(t, ReleaseBuffer(new(bytes.Buffer)))
	})
	t.Run("attempting to buffer a nil writer returns nil", func(t *testing.T) {
		w, existing := GetBuffer(nil)
		assert.Nil(t, w)
		assert.False(t, existing)
	})
}
