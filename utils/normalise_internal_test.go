package utils

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func normalizeWithTitle(t *testing.T, source string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "example.md")
	output := t.TempDir()
	require.NoError(t, os.WriteFile(path, []byte(source), 0o600))
	require.NoError(t, normalize(path, output, map[string]string{"filename": "title"}, "no"))
	result, err := os.ReadFile(filepath.Join(output, "example.md"))
	require.NoError(t, err)
	return string(result)
}

func TestNormalizeCodeFences(t *testing.T) {
	t.Parallel()

	nested := "```sh filename=inner.sh\nexit 0\n```\n"
	source := "  ~~~~md filename=outer.md\n" + nested + "~~~~~\n````sh filename=next.sh\n````\n"
	want := "  ~~~~md title=outer.md\n" + nested + "~~~~~\n````sh title=next.sh\n````\n"
	assert.Equal(t, want, normalizeWithTitle(t, source))
}

func TestNormalizeFenceSeparator(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		source string
		want   string
	}{
		{"single tilde", "~~~ ~ filename=example.txt\n~~~\n", "~~~ ~ title=example.txt\n~~~\n"},
		{"indented fence with tab", "   ~~~~\t~~txt\n~~~~\n", "   ~~~~ ~~txt\n~~~~\n"},
		{"ordinary language", "~~~ sh\n~~~\n", "~~~sh\n~~~\n"},
		{"different marker", "``` ~txt\n```\n", "```~txt\n```\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, normalizeWithTitle(t, test.source))
		})
	}
}
