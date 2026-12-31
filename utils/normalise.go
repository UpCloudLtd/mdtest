package utils

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/UpCloudLtd/progress"
	"github.com/UpCloudLtd/progress/messages"
)

type NormalizeParameters struct {
	OutputPath string
	Transforms []string
}

func Normalize(rawPaths []string, params NormalizeParameters, quoteValues string) error {
	paths, warnings := ParseFilePaths(rawPaths, 1)

	info, err := os.Stat(params.OutputPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.MkdirAll(params.OutputPath, 0o755); err != nil {
				return fmt.Errorf("failed to create directory: %w", err)
			}
		}
		return fmt.Errorf(`failed to stat output path "%s" (%w)`, params.OutputPath, err)
	}
	if info != nil && !info.IsDir() {
		return fmt.Errorf(`output directory "%s" must be a directory`, params.OutputPath)
	}

	normLog := progress.NewProgress(nil)
	normLog.Start()

	for _, warning := range warnings {
		_ = normLog.Push(warning.Message())
	}

	transformMap := make(map[string]string)
	for _, s := range params.Transforms {
		parts := strings.SplitN(s, "=", 2)
		if len(parts) > 1 {
			transformMap[parts[0]] = parts[1]
		}
	}

	for _, path := range paths {
		_ = normLog.Push(messages.Update{
			Key:     path,
			Message: fmt.Sprintf("Normalising %s", path),
			Status:  messages.MessageStatusStarted,
		})
		err := normalize(path, params.OutputPath, transformMap, quoteValues)
		if err != nil {
			_ = normLog.Push(messages.Update{
				Key:     path,
				Details: fmt.Sprintf("Error: %s", err.Error()),
				Status:  messages.MessageStatusError,
			})
		} else {
			_ = normLog.Push(messages.Update{
				Key:    path,
				Status: messages.MessageStatusSuccess,
			})
		}
	}

	normLog.Stop()
	return nil
}

func quoteValue(value, quoteValues string) string {
	if quoteValues == "always" {
		return fmt.Sprintf(`"%s"`, value)
	}
	return value
}

func transformOptions(options Options, transforms map[string]string, quoteValues string) string {
	var output strings.Builder
	for key, value := range options {
		if newKey := transforms[key]; newKey != "" {
			if value != nil {
				fmt.Fprintf(&output, " %s=%s", newKey, quoteValue(*value, quoteValues))
			} else {
				fmt.Fprintf(&output, " %s", newKey)
			}
		}
	}

	return output.String()
}

func normalizeOpening(fence CodeFence, transforms map[string]string, quoteValues string) string {
	lang, options := ParseOptions(fence.Info)
	// Keep a leading tilde in the language from extending the fence.
	if lang != "" && lang[0] == fence.Marker[0] {
		lang = " " + lang
	}
	return fence.Indent + fence.Marker + lang + transformOptions(options, transforms, quoteValues)
}

func normalize(path, outputDir string, transforms map[string]string, quoteValues string) error {
	input, err := os.Open(path)
	if err != nil {
		return fmt.Errorf(`failed to open input file at "%s" (%w)`, path, err)
	}
	defer input.Close()

	output, err := os.Create(filepath.Join(outputDir, filepath.Base(path)))
	if err != nil {
		return fmt.Errorf(`failed to open output file at "%s" (%w)`, path, err)
	}
	defer output.Close()

	scanner := bufio.NewScanner(input)
	var fence CodeFence
	for scanner.Scan() {
		line := scanner.Text()
		if fence.Marker != "" {
			if fence.Closes(line) {
				fence = CodeFence{}
			}
		} else if opening, ok := ParseCodeFence(line); ok {
			fence = opening
			if fence.Info != "" {
				line = normalizeOpening(fence, transforms, quoteValues)
			}
		}
		_, err = output.WriteString(line + "\n")
		if err != nil {
			return fmt.Errorf(`failed to write to output file "%s" (%w)`, output.Name(), err)
		}
	}

	return nil
}
