package testcase

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCodeFences(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name     string
		markdown string
		steps    []Step
	}{
		{
			name:     "tilde fence with options and longer closing fence",
			markdown: "~~~ sh exit_code=3\nexit 3\n~~~~ \t\n",
			steps:    []Step{shStep{script: "exit 3\n", exitCode: 3}},
		},
		{
			name:     "shorter and mismatched fences stay in the file",
			markdown: "````txt filename=a.txt\n```\n~~~~\n````suffix\n````\n",
			steps:    []Step{filenameStep{filename: "a.txt", content: "```\n~~~~\n````suffix\n"}},
		},
		{
			name:     "unlabelled block shields a nested example",
			markdown: "~~~~\n```sh\nexit 1\n```\n~~~~\n```sh\nexit 0\n```",
			steps:    []Step{shStep{script: "exit 0\n"}},
		},
		{
			name:     "strip at most the opening indentation",
			markdown: "  ~~~~sh\n   echo one\n echo two\n ~~~~\n",
			steps:    []Step{shStep{script: " echo one\necho two\n"}},
		},
		{
			name:     "not a fence",
			markdown: "~~sh\n    ~~~sh\n```sh```\n",
			steps:    []Step{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "test.md")
			require.NoError(t, os.WriteFile(path, []byte(test.markdown), 0o600))
			_, steps, err := parse(path)
			require.NoError(t, err)
			assert.Equal(t, test.steps, steps)
		})
	}
}

func TestUnclosedCodeFence(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "test.md")
	require.NoError(t, os.WriteFile(path, []byte("~~~~sh\nexit 0\n~~~\n"), 0o600))
	_, _, err := parse(path)
	require.ErrorContains(t, err, "unexpected EOF")
}
