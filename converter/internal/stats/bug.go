// SPDX-License-Identifier: GPL-2.0-or-later

package stats

import (
	"fmt"
	"path"
	"runtime"
	"strings"
)

// Bug is a mistake in this program: what the computer says about it, and the line where it happened.
type Bug string

// Caught turns what recover returned into a Bug. It must be called by the function that called recover.
func Caught(v any) Bug {
	if b, ok := v.(Bug); ok { // from another goroutine
		return b
	}
	stack := make([]uintptr, 64)
	frames := runtime.CallersFrames(stack[:runtime.Callers(2, stack)])
	for panicked := false; ; {
		f, more := frames.Next()
		inside := strings.HasPrefix(f.Function, "runtime.")
		if panicked && !inside && f.File != "" {
			return Bug(fmt.Sprintf("%v, %s:%d", v, path.Join(path.Base(path.Dir(f.File)), path.Base(f.File)), f.Line))
		}
		panicked = panicked || f.Function == "runtime.gopanic"
		if !more {
			return Bug(fmt.Sprint(v))
		}
	}
}
