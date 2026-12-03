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

	"github.com/openchoreo/openchoreo/internal/server/middleware/audit"
	"github.com/openchoreo/openchoreo/internal/server/middleware/auth"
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

func markedContext(t *testing.T, ctx context.Context, s audit.Surface) context.Context {
	t.Helper()
	var seen context.Context
	WithSurface(s)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Context() })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))
	return seen
}

func TestObserveWritesOneLineWithoutReadableIdentity(t *testing.T) {
	base, buf := newBufferLogger()
	subject := &auth.SubjectContext{ID: "sub-1", ReadableID: "alice@example.com", Issuer: "https://idp", Type: "user"}

	New(base, "openchoreo-api").Observe(markedContext(t, context.Background(), audit.SurfaceREST), subject)

	got := lines(t, buf)
	if len(got) != 1 {
		t.Fatalf("lines = %d, want 1", len(got))
	}
	want := map[string]string{
		"msg": Message, "actor_subject": "sub-1", "actor_issuer": "https://idp",
		"actor_type": "user", "surface": "rest", "producer": "openchoreo-api",
	}
	for k, v := range want {
		if got[0][k] != v {
			t.Errorf("%s = %v, want %v", k, got[0][k], v)
		}
	}
	if _, present := got[0]["actor_id"]; present {
		t.Error("actor_id must not be logged")
	}
	if strings.Contains(buf.String(), "alice@example.com") {
		t.Error("the readable identity must not appear anywhere in the line")
	}
}

func TestObserveWithoutResolverOrMarkLogsUnknowns(t *testing.T) {
	base, buf := newBufferLogger()
	New(base, "openchoreo-api").Observe(context.Background(), &auth.SubjectContext{ID: "sub-1", Issuer: "https://idp"})

	got := lines(t, buf)
	if len(got) != 1 || got[0]["actor_type"] != "unknown" || got[0]["surface"] != "unknown" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveUsesRequestLoggerAndSurfaceFromContext(t *testing.T) {
	base, baseBuf := newBufferLogger()
	reqLogger, reqBuf := newBufferLogger()
	ctx := apilogger.WithLogger(context.Background(), reqLogger.With("request_id", "req-123"))

	New(base, "observer").Observe(markedContext(t, ctx, audit.SurfaceMCP), &auth.SubjectContext{ID: "u", Type: "user"})

	if baseBuf.Len() != 0 {
		t.Fatal("line must go to the request logger, not the base logger")
	}
	got := lines(t, reqBuf)
	if len(got) != 1 || got[0]["request_id"] != "req-123" || got[0]["surface"] != "mcp" {
		t.Fatalf("unexpected line: %v", got)
	}
}

func TestObserveIgnoresSubjectWithoutSub(t *testing.T) {
	base, buf := newBufferLogger()
	l := New(base, "openchoreo-api")

	l.Observe(context.Background(), nil)
	l.Observe(context.Background(), &auth.SubjectContext{ReadableID: "svc-client-7", Issuer: "https://idp", Type: "service_account"})

	if buf.Len() != 0 {
		t.Fatalf("expected no output, got %s", buf.String())
	}
}
