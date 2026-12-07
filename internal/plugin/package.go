// Package plugin parses and checks external plugin packages
// (navidock-plugin.json, ADR 0021): their GitHub source, their version and
// the manifest inside. It never fetches or runs anything.
package plugin

import (
	"strings"

	"github.com/juanfranem/navidock/internal/integration"
)

// Problem is one thing wrong with a package: a JSON path and a stable code.
type Problem = integration.Problem

// Error lists every problem found; its first problem's code is the main one.
type Error struct {
	Problems []Problem
}

func fail(path, code string) *Error {
	return &Error{Problems: []Problem{{Path: path, Code: code}}}
}

func (e *Error) Error() string {
	parts := make([]string, len(e.Problems))
	for i, p := range e.Problems {
		parts[i] = p.Code
		if p.Path != "" {
			parts[i] = p.Path + ": " + p.Code
		}
	}
	return "plugin: " + strings.Join(parts, "; ")
}

// Code is the code of the first problem.
func (e *Error) Code() string {
	if len(e.Problems) == 0 {
		return ""
	}
	return e.Problems[0].Code
}
