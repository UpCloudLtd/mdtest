package testrun

import (
	"encoding/xml"
	"testing"
	"time"

	"github.com/UpCloudLtd/mdtest/testcase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReadTestsuite_zeroDuration(t *testing.T) {
	t.Parallel()

	now := time.Now()
	run := RunResult{
		Started:  now,
		Finished: now,
		TestResults: []testcase.TestResult{
			{Name: "instant", Started: now, Finished: now},
			{Name: "never started"},
		},
	}

	data, err := xml.Marshal(readTestsuite(run, RunParameters{}))
	require.NoError(t, err)

	assert.Regexp(t, `<testsuite [^>]*time="0"`, string(data))
	assert.Contains(t, string(data), `<testcase name="instant" time="0">`)
	assert.Contains(t, string(data), `<testcase name="never started">`)
}
