// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

// Package usagelog writes one USAGE-LOG line per authenticated request so that the
// distinct users of an installation can be counted from the component logs.
package usagelog

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/openchoreo/openchoreo/internal/server/middleware/audit"
	"github.com/openchoreo/openchoreo/internal/server/middleware/auth"
	apilogger "github.com/openchoreo/openchoreo/internal/server/middleware/logger"
)

const Message = "USAGE-LOG"

type surfaceKey struct{}

// WithSurface marks every request passing through it as arriving on the given surface.
// Requests without a mark are logged as REST.
func WithSurface(s audit.Surface) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), surfaceKey{}, s)))
		})
	}
}

func surfaceFrom(ctx context.Context) audit.Surface {
	if s, ok := ctx.Value(surfaceKey{}).(audit.Surface); ok && s != "" {
		return s
	}
	return audit.SurfaceREST
}

type Logger struct {
	base     *slog.Logger
	producer string
}

var _ auth.SubjectObserver = (*Logger)(nil)

func New(base *slog.Logger, producer string) *Logger {
	if base == nil {
		base = slog.Default()
	}
	return &Logger{base: base, producer: producer}
}

// Observe writes the line. actor_id follows the audit trail's rule (the readable id when the
// subject mechanism configures one, else the token subject) so the two streams can be joined;
// actor_subject is always the raw subject, unique only within actor_issuer.
func (l *Logger) Observe(ctx context.Context, subject *auth.SubjectContext) {
	if subject == nil || subject.ID == "" {
		return
	}
	actorID := subject.ReadableID
	if actorID == "" {
		actorID = subject.ID
	}
	actorType := subject.Type
	if actorType == "" {
		actorType = "unknown"
	}
	l.loggerFor(ctx).LogAttrs(ctx, slog.LevelInfo, Message,
		slog.String("actor_id", actorID),
		slog.String("actor_subject", subject.ID),
		slog.String("actor_issuer", subject.Issuer),
		slog.String("actor_type", actorType),
		slog.String("surface", string(surfaceFrom(ctx))),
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
