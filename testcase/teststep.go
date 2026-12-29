package testcase

import (
	"bufio"
	"context"
	"fmt"
	"strings"

	"github.com/UpCloudLtd/mdtest/utils"
)

type StepStatus string

const (
	StepStatusSuccess StepStatus = "success"
	StepStatusFailure StepStatus = "failure"
	StepStatusSkipped StepStatus = "skipped"
)

type StepResult struct {
	Status   StepStatus
	Output   string
	Error    error
	Warnings []string
}

type Step interface {
	Execute(context.Context, *testStatus) StepResult
	IsCleanup() bool
}

func parseCodeBlock(lang string, options utils.Options, content string) (Step, error) {
	if options.GetString("filename") != "" {
		return parseFilenameStep(options, content)
	}

	switch lang {
	case "env":
		return parseEnvStep(options, content)
	case "sh":
		return parseShStep(options, content)
	default:
		return nil, nil //nolint:nilnil // "Parsed" non-step code block without errors
	}
}

func parseStep(scanner *bufio.Scanner, fence utils.CodeFence) (Step, error) {
	lang, options := utils.ParseOptions(fence.Info)

	var content strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if fence.Closes(line) {
			return parseCodeBlock(lang, options, content.String())
		}

		for range fence.Indent {
			line = strings.TrimPrefix(line, " ")
		}
		content.WriteString(line)
		content.WriteByte('\n')
	}
	return nil, fmt.Errorf("could not parse test step (unexpected EOF)")
}
