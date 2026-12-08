package symlink

import (
	"context"
	"io"
	"os"
	"path"
	"testing"

	"github.com/a-h/templ/cmd/templ/generatecmd"
	"github.com/a-h/templ/cmd/templ/testproject"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSymlink(t *testing.T) {
	t.Run("can generate if root is symlink", func(t *testing.T) {
		// templ generate -f templates.templ
		dir, err := testproject.Create("github.com/a-h/templ/cmd/templ/testproject")
		require.NoError(t, err, "failed to create test project")
		defer func() {
			assert.NoError(t, os.RemoveAll(dir))
		}()

		symlinkPath := dir + "-symlink"
		require.NoError(t, os.Symlink(dir, symlinkPath))
		defer func() {
			assert.NoError(t, os.Remove(symlinkPath))
		}()

		// Delete the templates_templ.go file to ensure it is generated.
		require.NoError(t, os.Remove(path.Join(symlinkPath, "templates_templ.go")))

		// Run the generate command.
		require.NoError(t, generatecmd.Run(context.Background(), io.Discard, io.Discard, []string{"-path", symlinkPath}))

		// Check the templates_templ.go file was created.
		_, err = os.Stat(path.Join(symlinkPath, "templates_templ.go"))
		require.NoError(t, err, "templates_templ.go was not created")
	})
}
