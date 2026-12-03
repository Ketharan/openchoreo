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

// WithSurface marks every request passing through it as arriving on the given surface. It
// must sit outside the JWT middleware. Requests without a mark are logged as "unknown".
func WithSurface(s audit.Surface) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), surfaceKey{}, s)))
		})
	}
}

const SurfaceUnknown audit.Surface = "unknown"

// SurfaceFromContext returns the mark set by WithSurface, or SurfaceUnknown.
func SurfaceFromContext(ctx context.Context) audit.Surface {
	if s, ok := ctx.Value(surfaceKey{}).(audit.Surface); ok && s != "" {
		return s
	}
	return SurfaceUnknown
}

type Logger struct {
	base         *slog.Logger
	producer     string
	actorIDClaim string
}

var _ auth.SubjectObserver = (*Logger)(nil)

// New takes the same actor id claim the audit middleware is configured with, so actor_id is
// computed by the audit rule and the two streams agree.
func New(base *slog.Logger, producer, actorIDClaim string) *Logger {
	if base == nil {
		base = slog.Default()
	}
	return &Logger{base: base, producer: producer, actorIDClaim: actorIDClaim}
}

// Observe writes the line. The stable identity is the pair actor_issuer + actor_subject;
// actor_id is the audit trail's display id for joining the two streams and is not unique.
// A token without sub still gets a line, named by actor_id alone, as in the audit trail.
func (l *Logger) Observe(ctx context.Context, subject *auth.SubjectContext) {
	if subject == nil {
		return
	}
	actorID := subject.ID
	if _, ok := auth.GetSubjectContextFromContext(ctx); ok {
		actorID = audit.ExtractActor(ctx, l.actorIDClaim).ID
	} else if actorID == "" {
		actorID = subject.ReadableID
	}
	if actorID == "" || actorID == "unknown" {
		return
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
		slog.String("surface", string(SurfaceFromContext(ctx))),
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
