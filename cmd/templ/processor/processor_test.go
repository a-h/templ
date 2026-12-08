package processor

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFindTemplates(t *testing.T) {
	t.Run("returns an error if the directory does not exist", func(t *testing.T) {
		output := make(chan string)
		err := FindTemplates("nonexistent", nil, output)
		require.Truef(t, os.IsNotExist(err), "expected a missing directory error, got %v", err)
	})
}
