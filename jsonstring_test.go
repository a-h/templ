package templ_test

import (
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/require"
)

func TestJSONString(t *testing.T) {
	t.Run("renders input data as a JSON string", func(t *testing.T) {
		data := map[string]any{"foo": "bar"}
		actual, err := templ.JSONString(data)
		require.NoError(t, err)
		require.Equal(t, `{"foo":"bar"}`, actual)
	})
	t.Run("returns an error if the data cannot be marshalled", func(t *testing.T) {
		data := make(chan int)
		_, err := templ.JSONString(data)
		require.Error(t, err)
	})
}
