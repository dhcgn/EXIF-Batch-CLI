// Package exif wraps the external exiftool binary for reading and writing
// EXIF/XMP metadata (docs/ARCHITECTURE.md "EXIF Engine").
package exif

import (
	"bytes"
	"fmt"
	"os/exec"
)

// Runner abstracts invoking the exiftool binary, so Reader/Writer can be
// unit-tested against a fake without a real exiftool installation.
type Runner interface {
	Run(args []string) ([]byte, error)
}

type execRunner struct {
	path string
}

// NewExecRunner returns a Runner that shells out to the exiftool binary at
// path. Arguments are always passed as a slice to exec.Command (never
// assembled into a shell string), so file names can never be interpreted
// as shell syntax.
func NewExecRunner(path string) Runner {
	return &execRunner{path: path}
}

func (r *execRunner) Run(args []string) ([]byte, error) {
	cmd := exec.Command(r.path, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("running %s %v: %w: %s", r.path, args, err, stderr.String())
	}
	return out, nil
}
