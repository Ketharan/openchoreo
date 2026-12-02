// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

// Package usagelog writes one USAGE-LOG line per authenticated request so that the
// distinct users of an installation can be counted from the component logs.
package usagelog

import (
	"context"
	"log/slog"

	"github.com/openchoreo/openchoreo/internal/server/middleware/auth"
	apilogger "github.com/openchoreo/openchoreo/internal/server/middleware/logger"
)

const Message = "USAGE-LOG"

type Logger struct {
	base     *slog.Logger
	producer string
	surface  string
}

var _ auth.SubjectObserver = (*Logger)(nil)

func New(base *slog.Logger, producer, surface string) *Logger {
	if base == nil {
		base = slog.Default()
	}
	return &Logger{base: base, producer: producer, surface: surface}
}

func (l *Logger) Observe(ctx context.Context, subject *auth.SubjectContext) {
	if subject == nil || subject.ID == "" {
		return
	}
	l.loggerFor(ctx).LogAttrs(ctx, slog.LevelInfo, Message,
		slog.String("actor_id", subject.ID),
		slog.String("actor_issuer", subject.Issuer),
		slog.String("actor_type", subject.Type),
		slog.String("surface", l.surface),
		slog.String("producer", l.producer),
	)
}

// The request logger middleware puts a logger carrying request_id in the context; using it
// keeps the usage line correlated with the access log line of the same request.
func (l *Logger) loggerFor(ctx context.Context) *slog.Logger {
	if ctxLogger := apilogger.GetLogger(ctx); ctxLogger != slog.Default() {
		return ctxLogger
	}
	return l.base
}
