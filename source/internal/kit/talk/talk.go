//	Copyright (c) 2026 Bubbles
//	Licensed under The MIT License (MIT). Full text at:
//		https://mit-license.org/
//	SPDX-License-Identifier: MIT

// Package talk has the small pieces of talking to a person at a terminal: a
// yes or no question, and a count with the right word after it.
package talk

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// Plural is one when n is 1, and many for any other n, 0 included.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Confirm prints prompt to out and reads one line. Only y or yes, in any case,
// is a yes. Anything else is a no, an empty line and the end of input
// included, so a run with nobody there changes nothing.
func Confirm(in *bufio.Scanner, out io.Writer, prompt string) bool {
	_, _ = fmt.Fprint(out, prompt) // nowhere to report a prompt that didn't show
	return in.Scan() && yes(in.Text())
}

// YesNo asks until the answer is y, yes, n, or no, in any case. At the end of
// input it ends the prompt's line and says no.
func YesNo(in *bufio.Scanner, out io.Writer, prompt string) bool {
	for {
		_, _ = fmt.Fprint(out, prompt) // as in Confirm
		if !in.Scan() {
			_, _ = fmt.Fprintln(out)
			return false
		}
		switch strings.ToLower(strings.TrimSpace(in.Text())) {
		case "y", "yes":
			return true
		case "n", "no":
			return false
		}
	}
}

func yes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}
