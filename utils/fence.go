package utils

import (
	"regexp"
	"strings"
)

var codeFencePattern = regexp.MustCompile("^( {0,3})(`{3,}|~{3,})(.*)$")

// CodeFence describes the opening line of a fenced Markdown code block.
type CodeFence struct {
	Indent string
	Marker string
	Info   string
}

// ParseCodeFence recognizes backtick and tilde fences with up to three leading spaces.
func ParseCodeFence(line string) (CodeFence, bool) {
	parts := codeFencePattern.FindStringSubmatch(line)
	if parts == nil || (parts[2][0] == '`' && strings.ContainsRune(parts[3], '`')) {
		return CodeFence{}, false
	}
	return CodeFence{Indent: parts[1], Marker: parts[2], Info: strings.Trim(parts[3], " \t")}, true
}

// Closes reports whether line ends this block with at least as many matching markers.
func (f CodeFence) Closes(line string) bool {
	end, ok := ParseCodeFence(line)
	return ok && end.Info == "" && strings.HasPrefix(end.Marker, f.Marker)
}
