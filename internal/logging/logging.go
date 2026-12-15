// Copyright 2021 The authors. All rights reserved.
// Use of this source code is governed by a MIT
// license that can be found in the LICENSE file.

package logging

import (
	"context"
	"maps"
	"os"
	"sync"

	"github.com/thalesfsp/httpclient/v3/internal/shared"
	"github.com/thalesfsp/httpclient/v3/tracing"
	"github.com/thalesfsp/sypl/v2"
	"github.com/thalesfsp/sypl/v2/fields"
	"github.com/thalesfsp/sypl/v2/level"
	"github.com/thalesfsp/sypl/v2/processor"
)

//////
// Vars, consts, and types.
//////

// Singleton.
var (
	once            sync.Once
	singletonLogger *Logger
)

// Logger is the application logger.
type Logger struct {
	*sypl.Sypl
}

//////
// Exported functionalities.
//////

// ToAPM adds log-correlation fields from the installed tracing.Tracer to f.
// With the default no-op tracer it adds no APM fields and links no APM tracer.
func ToAPM(ctx context.Context, f fields.Fields) fields.Fields {
	if f == nil {
		f = fields.Fields{}
	}

	maps.Copy(f, tracing.Get().LogFields(ctx))

	return f
}

// DebugEnabled reports whether the shared logger may emit debug-level or higher
// messages, allowing callers to skip expensive formatting when disabled.
func DebugEnabled() bool {
	if os.Getenv("SYPL_LEVEL") != "" || os.Getenv("SYPL_FILTER") != "" {
		return true
	}

	for _, lvl := range Get().GetMaxLevel() {
		if lvl >= level.Debug {
			return true
		}
	}

	return false
}

// Get returns a setup logger, or set it up. Default level is `ERROR`.
//
// All messages will be directed to StdOut unless in case of ERROR level, which
// will be directed to StdErr.
//
// NOTE: Use `SYPL_LEVEL` env var to overwrite the max level.
func Get() *Logger {
	once.Do(func() {
		// Setup logger with default sane values. Default outputs: stdout, and
		// stderr.
		l := sypl.NewDefault(shared.PackageName, level.Error).SetFastGate(true)

		//////
		// Default outputs' processors.
		//////

		// Add secret redaction and the lowercase processor to all outputs.
		for _, o := range l.GetOutputs() {
			o.AddProcessors(
				processor.Redact(),
				processor.ChangeFirstCharCase(processor.Lowercase),
			)
		}

		//////
		// Set singleton.
		//////

		singletonLogger = &Logger{l}

		//////
		// Notify end of logger setup.
		//////

		l.Debuglnf("global logger setup, outputs: %s", l.GetOutputs())
	})

	return singletonLogger
}
