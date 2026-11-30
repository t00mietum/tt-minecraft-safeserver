//	Copyright (c) 2026 Bubbles
//	Licensed under The MIT License (MIT). Full text at:
//		https://mit-license.org/
//	SPDX-License-Identifier: MIT

// Package exitcode is a command's exit status, carried back to main as an
// error so the code that knows what went wrong also picks the status.
package exitcode

import (
	"errors"
	"strconv"
)

// A command line that can't be parsed exits 2, as Go's flag package and getopt
// tools do, so a script can tell a wrong call from a run that failed.
const (
	OK      = 0
	Failure = 1
	Usage   = 2
)

// Code ends a run with that status and no message, for a run that has already
// said what went wrong.
type Code int

func (c Code) Error() string { return "exit status " + strconv.Itoa(int(c)) }

// UsageError is a command line that can't be parsed. It exits with Usage.
type UsageError struct{ Err error }

func (e UsageError) Error() string { return e.Err.Error() }

func (e UsageError) Unwrap() error { return e.Err }

// Of is the status a run that ended with err exits with, and whether err still
// needs printing. A Code anywhere in the chain wins and prints nothing.
func Of(err error) (code int, say bool) {
	if err == nil {
		return OK, false
	}
	var c Code
	if errors.As(err, &c) {
		return int(c), false
	}
	var u UsageError
	if errors.As(err, &u) {
		return Usage, true
	}
	return Failure, true
}
