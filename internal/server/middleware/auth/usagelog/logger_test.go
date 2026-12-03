// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package usagelog

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jwtlib "github.com/golang-jwt/jwt/v5"

	"github.com/openchoreo/openchoreo/internal/server/middleware/audit"
	"github.com/openchoreo/openchoreo/internal/server/middleware/auth"
	"github.com/openchoreo/openchoreo/internal/server/middleware/auth/jwt"
	apilogger "github.com/openchoreo/openchoreo/internal/server/middleware/logger"
)

func newBufferLogger() (*slog.Logger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	return slog.New(slog.NewJSONHandler(buf, nil)), buf
}

func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func TestObserveWritesOneLineWithActorFields(t *testing.T) {
	base, buf := newBufferLogger()
	subject := &auth.SubjectContext{ID: "sub-1", ReadableID: "alice", Issuer: "https://idp", Type: "user"}
	ctx := auth.SetSubjectContext(context.Background(), subject)
	var seen context.Context
	WithSurface(audit.SurfaceREST)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Context() })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
	New(base, "openchoreo-api", "sub").Observe(seen, subject)

	got := lines(t, buf)
	if len(got) != 1 {
		t.Fatalf("lines = %d, want 1", len(got))
	}
	want := map[string]string{
		"msg": Message, "actor_id": "alice", "actor_subject": "sub-1", "actor_issuer": "https://idp",
		"actor_type": "user", "surface": "rest", "producer": "openchoreo-api",
	}
	for k, v := range want {
		if got[0][k] != v {
			t.Errorf("%s = %v, want %v", k, got[0][k], v)
		}
	}
}

func TestObserveWithoutResolverOrMarkLogsUnknowns(t *testing.T) {
	base, buf := newBufferLogger()
	New(base, "openchoreo-api", "sub").Observe(context.Background(), &auth.SubjectContext{ID: "sub-1", Issuer: "https://idp"})

	got := lines(t, buf)
	if len(got) != 1 || got[0]["actor_id"] != "sub-1" || got[0]["actor_type"] != "unknown" || got[0]["surface"] != "unknown" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveUsesRequestLoggerAndSurfaceFromContext(t *testing.T) {
	base, baseBuf := newBufferLogger()
	reqLogger, reqBuf := newBufferLogger()
	ctx := apilogger.WithLogger(context.Background(), reqLogger.With("request_id", "req-123"))

	var seen context.Context
	WithSurface(audit.SurfaceMCP)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.Context()
	})).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/mcp", nil).WithContext(ctx))

	New(base, "observer", "sub").Observe(seen, &auth.SubjectContext{ID: "u", Type: "user"})

	if baseBuf.Len() != 0 {
		t.Fatal("line must go to the request logger, not the base logger")
	}
	got := lines(t, reqBuf)
	if len(got) != 1 || got[0]["request_id"] != "req-123" || got[0]["surface"] != "mcp" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveUsesConfiguredActorIDClaim(t *testing.T) {
	base, buf := newBufferLogger()
	subject := &auth.SubjectContext{ID: "sub-1", Issuer: "https://idp", Type: "user"}
	ctx := auth.SetSubjectContext(context.Background(), subject)
	ctx = jwt.ContextWithClaims(ctx, jwtlib.MapClaims{"sub": "sub-1", "username": "alice"})

	New(base, "openchoreo-api", "username").Observe(ctx, subject)

	got := lines(t, buf)
	if len(got) != 1 || got[0]["actor_id"] != "alice" || got[0]["actor_subject"] != "sub-1" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveLogsSubjectWithoutSubByReadableID(t *testing.T) {
	base, buf := newBufferLogger()
	subject := &auth.SubjectContext{ReadableID: "svc-client-7", Issuer: "https://idp", Type: "service_account"}
	ctx := auth.SetSubjectContext(context.Background(), subject)

	New(base, "openchoreo-api", "sub").Observe(ctx, subject)

	got := lines(t, buf)
	if len(got) != 1 || got[0]["actor_id"] != "svc-client-7" || got[0]["actor_subject"] != "" || got[0]["actor_type"] != "service_account" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveIgnoresUnidentifiableSubject(t *testing.T) {
	base, buf := newBufferLogger()
	l := New(base, "openchoreo-api", "sub")

	l.Observe(context.Background(), nil)
	l.Observe(context.Background(), &auth.SubjectContext{Issuer: "https://idp"})
	l.Observe(auth.SetSubjectContext(context.Background(), &auth.SubjectContext{Issuer: "https://idp"}),
		&auth.SubjectContext{Issuer: "https://idp"})

	if buf.Len() != 0 {
		t.Fatalf("expected no output, got %s", buf.String())
	}
}
