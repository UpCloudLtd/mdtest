package testcase

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/UpCloudLtd/mdtest/globals"
	"github.com/UpCloudLtd/mdtest/utils"
	"github.com/UpCloudLtd/progress"
	"github.com/UpCloudLtd/progress/messages"
	"github.com/google/cel-go/cel"
	"github.com/google/cel-go/common/types"
)

type EnvSource string

const (
	EnvSourceBuiltIn  EnvSource = "builtin"
	EnvSourceCommand  EnvSource = "command"
	EnvSourceEnviron  EnvSource = "environ"
	EnvSourceTestcase EnvSource = "testcase"
)

type EnvBySource map[EnvSource][]string

func (e EnvBySource) Merge() []string {
	merged := e[EnvSourceEnviron]
	merged = append(merged, e[EnvSourceTestcase]...)
	merged = append(merged, e[EnvSourceCommand]...)
	merged = append(merged, e[EnvSourceBuiltIn]...)
	return merged
}

type testStatus struct {
	Params TestParameters
	Env    EnvBySource
}

func (t *testStatus) GetEnv() []string {
	return t.Env.Merge()
}

func (t *testStatus) GetCelEnv() (*cel.Env, error) {
	m := utils.EnvEntriesAsMap(t.GetEnv())
	opts := make([]cel.EnvOption, 0, len(m))
	for k, v := range m {
		opts = append(opts, cel.Constant(k, cel.StringType, types.String(v)))
	}

	env, err := cel.NewEnv(opts...)
	if err != nil {
		err = fmt.Errorf("failed to initialize CEL environment: %w", err)
	}
	return env, err
}

func NewTestStatus(params TestParameters) testStatus {
	status := testStatus{
		Env:    make(map[EnvSource][]string),
		Params: params,
	}

	status.Env[EnvSourceEnviron] = os.Environ()
	status.Env[EnvSourceBuiltIn] = []string{
		fmt.Sprintf("MDTEST_JOBID=%d", params.JobID),
		"MDTEST_RUNID=" + params.RunID,
		"MDTEST_TESTID=" + params.TestID,
		"MDTEST_VERSION=" + globals.Version,
		"MDTEST_WORKSPACE=" + getTestDirPath(params),
	}
	status.Env[EnvSourceCommand] = params.EnvOverride

	return status
}

type TestParameters struct {
	WorkingDir       string
	EnvOverride      []string
	JobID            int
	RunID            string
	TestID           string
	TestLog          *progress.Progress
	OutputToTerminal bool
	WarningsAsErrors bool
	StdoutWriter     io.Writer
	StderrWriter     io.Writer
}

type TestResult struct {
	Name         string
	Started      time.Time
	Finished     time.Time
	Success      bool
	SuccessCount int
	FailureCount int
	StepsCount   int
	Results      []StepResult
	Error        error
}

func (t TestResult) HasWarnings() bool {
	for _, res := range t.Results {
		if len(res.Warnings) > 0 {
			return true
		}
	}
	return false
}

func (t TestResult) SkippedCount() int {
	return t.StepsCount - t.SuccessCount - t.FailureCount
}

type PrefixWriter struct {
	prefix string
	buf    []byte
	target io.Writer
}

func (w *PrefixWriter) Write(p []byte) (n int, err error) {
	if w.target == nil {
		w.target = os.Stderr
	}

	w.buf = append(w.buf, p...)

	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i == -1 {
			break
		}

		line := w.buf[:i+1]
		w.buf = w.buf[i+1:]

		fmt.Fprintf(w.target, "%s: %s", w.prefix, line)
	}

	return len(p), nil
}

func parse(path string) (string, []Step, error) {
	name := path
	file, err := os.Open(path)
	if err != nil {
		return name, nil, fmt.Errorf(`failed to open test file at "%s" (%w)`, path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	steps := []Step{}
	for scanner.Scan() {
		line := scanner.Text()
		if name == path && strings.HasPrefix(line, "# ") {
			name = strings.TrimPrefix(line, "# ")
			name = strings.TrimSpace(name)
		}

		if strings.HasPrefix(line, "```") {
			step, err := parseStep(scanner)
			if err != nil {
				return name, nil, err
			}
			if step != nil {
				steps = append(steps, step)
			}
		}
	}

	return name, steps, nil
}

func getTestDirPath(params TestParameters) string {
	if params.WorkingDir != "" {
		return params.WorkingDir
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("mdtest_%s_%s", params.RunID, params.TestID))
}

func prepareTestDir(params *TestParameters) error {
	if params.WorkingDir != "" {
		dir, err := filepath.Abs(params.WorkingDir)
		if err != nil {
			return fmt.Errorf("resolving working directory: %w", err)
		}
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("checking working directory: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("%q is not a directory", dir)
		}
		params.WorkingDir = dir
		return nil
	}

	dirPath := getTestDirPath(*params)
	err := os.MkdirAll(dirPath, 0o750)
	if err != nil {
		return fmt.Errorf(`failed to create temporary directory "%s": "%w`, dirPath, err)
	}

	return nil
}

func removeTestDir(params TestParameters) error {
	if params.WorkingDir != "" {
		return nil
	}
	dirPath := getTestDirPath(params)
	err := os.RemoveAll(dirPath)
	if err != nil {
		return fmt.Errorf(`failed to remove directory "%s": "%w`, dirPath, err)
	}

	return nil
}

func getFailureDetails(test TestResult) string {
	var details strings.Builder
	if test.HasWarnings() {
		details.WriteString(getWarningDetails(test))

		if test.FailureCount > 0 {
			details.WriteString("\n\n")
		}
	}

	if test.FailureCount > 0 {
		details.WriteString("Failures:")
	} else if test.Error != nil {
		details.WriteString("Canceled: ")
		details.WriteString(test.Error.Error())
	}
	for i, res := range test.Results {
		if err := res.Error; err != nil {
			fmt.Fprintf(&details, "\n\nStep %d: %s", i+1, err.Error())

			if res.Output != "" {
				details.WriteString("\n\nOutput:\n\n")
				details.WriteString(res.Output)
			}
		}
	}

	fmt.Fprintf(&details, "\n\n%d of %d test steps failed", test.FailureCount, test.StepsCount)

	skippedCount := test.SkippedCount()
	if skippedCount > 0 {
		fmt.Fprintf(&details, " (%d skipped)", skippedCount)
	}

	return details.String()
}

func getSuccessUpdate(path string, test TestResult) messages.Update {
	status := messages.MessageStatusSuccess
	details := ""
	if test.HasWarnings() {
		status = messages.MessageStatusWarning
		details = getWarningDetails(test)
	}

	return messages.Update{Key: path, Status: status, Details: details}
}

func getWarningDetails(test TestResult) string {
	if !test.HasWarnings() {
		return ""
	}

	var details strings.Builder
	details.WriteString("Warnings:\n")
	for i, res := range test.Results {
		for _, warn := range res.Warnings {
			fmt.Fprintf(&details, "\nStep %d: %s", i+1, warn)
		}
	}
	return details.String()
}

func stepsProgressMessage(path string, i, total int) messages.Update {
	return messages.Update{
		Key:             path,
		ProgressMessage: fmt.Sprintf("(Step %d of %d)", i+1, total),
	}
}

func errorMessage(key string, err error) messages.Update {
	return messages.Update{
		Key:     key,
		Status:  messages.MessageStatusError,
		Details: fmt.Sprintf("Error: %s", err.Error()),
	}
}

func Execute(ctx context.Context, path string, params TestParameters) TestResult {
	testLog := params.TestLog
	started := time.Now()

	_ = testLog.Push(messages.Update{Key: path, Message: fmt.Sprintf("Parsing %s", path), Status: messages.MessageStatusStarted})

	name, steps, err := parse(path)
	if err != nil {
		_ = testLog.Push(errorMessage(path, err))
		return TestResult{Name: name, Error: err}
	}

	_ = testLog.Push(messages.Update{Key: path, Message: fmt.Sprintf("Preparing working directory for %s", path), Status: messages.MessageStatusStarted})

	err = prepareTestDir(&params)
	if err != nil {
		_ = testLog.Push(errorMessage(path, err))
		return TestResult{Name: name, Error: err}
	}

	_ = testLog.Push(messages.Update{Key: path, Message: fmt.Sprintf("Running %s", path)})

	if params.OutputToTerminal {
		// Wait for the progress message to render before starting execution, to ensure step output is logged after the step started message.
		testLog.WaitForRender()

		setParamWriters(&params, path)
	}

	test := TestResult{
		Name:       name,
		Started:    started,
		StepsCount: len(steps),
	}
	status := NewTestStatus(params)
	for i, step := range steps {
		_ = testLog.Push(stepsProgressMessage(path, i, len(steps)))

		if err := ctx.Err(); err != nil {
			test.Error = utils.GetContextError(err)
		}

		if test.FailureCount > 0 && !step.IsCleanup() {
			test.Results = append(test.Results, StepResult{Status: StepStatusSkipped})
			continue
		}

		res := step.Execute(ctx, &status)
		test.Results = append(test.Results, res)

		updateTestStatusCounters(&test, res)
	}

	test.Finished = time.Now()
	test.Success = test.FailureCount == 0 && test.Error == nil && (!params.WarningsAsErrors || !test.HasWarnings())
	if test.Success {
		_ = testLog.Push(getSuccessUpdate(path, test))
		_ = removeTestDir(params)
	} else {
		_ = testLog.Push(messages.Update{Key: path, Status: messages.MessageStatusError, Details: getFailureDetails(test)})
	}
	return test
}

func setParamWriters(params *TestParameters, key string) {
	params.StdoutWriter = &PrefixWriter{
		prefix: "out",
	}
	params.StderrWriter = &PrefixWriter{
		prefix: "err",
	}
}

func updateTestStatusCounters(test *TestResult, stepRes StepResult) {
	switch stepRes.Status {
	case StepStatusSuccess:
		test.SuccessCount++
	case StepStatusFailure:
		test.FailureCount++
	case StepStatusSkipped:
		// No action
	}
}
