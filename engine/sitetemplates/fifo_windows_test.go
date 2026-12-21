//go:build windows

package sitetemplates

import "errors"

// Windows has no FIFOs in the file system: the test that wants one is skipped by its error.
func mkfifo(string) error { return errors.New("no FIFOs on Windows") }
