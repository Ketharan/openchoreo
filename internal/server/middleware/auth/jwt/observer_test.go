// Copyright 2026 The OpenChoreo Authors
// SPDX-License-Identifier: Apache-2.0

package jwt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/openchoreo/openchoreo/internal/server/middleware/auth"
	"github.com/openchoreo/openchoreo/internal/server/middleware/auth/subject"
)

type recordingObserver struct {
	seen  []*auth.SubjectContext
	panic bool
}

func (o *recordingObserver) Observe(_ context.Context, s *auth.SubjectContext) {
	if o.panic {
		panic("observer failure")
	}
	o.seen = append(o.seen, s)
}

func observerTestResolver(t *testing.T) *Resolver {
	t.Helper()
	r, err := NewResolver([]subject.UserTypeConfig{{
		Type:     "user",
		Priority: 1,
		AuthMechanisms: []subject.AuthMechanismConfig{{
			Type:        "jwt",
			Entitlement: subject.EntitlementConfig{Claim: "groups"},
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func observerRequest(token string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/namespaces", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func observerClaims() jwt.MapClaims {
	return jwt.MapClaims{
		"sub":    "user-42",
		"iss":    "test-issuer",
		"groups": []string{"dev"},
		"exp":    time.Now().Add(time.Hour).Unix(),
	}
}

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
}

func TestObserverCalledOncePerAuthenticatedRequest(t *testing.T) {
	obs := &recordingObserver{}
	mw := Middleware(Config{
		SigningKey: []byte(testSecret), ValidateIssuer: "test-issuer", Detector: observerTestResolver(t), Observer: obs,
	})
	rec := httptest.NewRecorder()
	mw(okHandler()).ServeHTTP(rec, observerRequest(createTestToken(observerClaims())))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(obs.seen) != 1 {
		t.Fatalf("observer calls = %d, want 1", len(obs.seen))
	}
	if obs.seen[0].ID != "user-42" || obs.seen[0].Issuer != "test-issuer" || obs.seen[0].Type != "user" {
		t.Errorf("observed subject = %+v", obs.seen[0])
	}
}

func TestObserverNotCalledOnRejectedRequest(t *testing.T) {
	obs := &recordingObserver{}
	mw := Middleware(Config{
		SigningKey: []byte(testSecret), ValidateIssuer: "test-issuer", Detector: observerTestResolver(t), Observer: obs,
	})
	handler := mw(okHandler())

	handler.ServeHTTP(httptest.NewRecorder(), observerRequest(""))
	handler.ServeHTTP(httptest.NewRecorder(), observerRequest("not-a-token"))
	expired := observerClaims()
	expired["exp"] = time.Now().Add(-time.Hour).Unix()
	handler.ServeHTTP(httptest.NewRecorder(), observerRequest(createTestToken(expired)))

	if len(obs.seen) != 0 {
		t.Fatalf("observer calls = %d, want 0", len(obs.seen))
	}
}

func TestObserverCalledWithClaimsOnlyWithoutDetector(t *testing.T) {
	obs := &recordingObserver{}
	mw := Middleware(Config{SigningKey: []byte(testSecret), ValidateIssuer: "test-issuer", Observer: obs})
	rec := httptest.NewRecorder()
	mw(okHandler()).ServeHTTP(rec, observerRequest(createTestToken(observerClaims())))

	if rec.Code != http.StatusOK || len(obs.seen) != 1 {
		t.Fatalf("status = %d, observer calls = %d", rec.Code, len(obs.seen))
	}
	if obs.seen[0].ID != "user-42" || obs.seen[0].Issuer != "test-issuer" || obs.seen[0].Type != "" {
		t.Errorf("observed subject = %+v", obs.seen[0])
	}
}

func TestObserverPanicDoesNotFailRequest(t *testing.T) {
	mw := Middleware(Config{
		SigningKey: []byte(testSecret), ValidateIssuer: "test-issuer",
		Detector: observerTestResolver(t), Observer: &recordingObserver{panic: true},
	})
	rec := httptest.NewRecorder()
	mw(okHandler()).ServeHTTP(rec, observerRequest(createTestToken(observerClaims())))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 despite the observer panic", rec.Code)
	}
}
