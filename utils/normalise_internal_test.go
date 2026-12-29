package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeCodeFences(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "example.md")
	output := t.TempDir()
	nested := "```sh filename=inner.sh\nexit 0\n```\n"
	source := "  ~~~~md filename=outer.md\n" + nested + "~~~~~\n````sh filename=next.sh\n````\n"
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))
	require.NoError(t, normalize(path, output, map[string]string{"filename": "title"}, "no"))
	result, err := os.ReadFile(filepath.Join(output, "example.md"))
	require.NoError(t, err)
	assert.Equal(t, "  ~~~~md title=outer.md\n"+nested+"~~~~~\n````sh title=next.sh\n````\n", string(result))
}
