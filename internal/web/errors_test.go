package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestServerErrorCanceledRequestWritesNothing(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/wines/4/panel", nil)
	serverError(rec, r, fmt.Errorf("list wines: %w", context.Canceled))
	if rec.Body.Len() != 0 || rec.Code != http.StatusOK {
		t.Fatalf("canceled request got a response: %d %q", rec.Code, rec.Body.String())
	}
}

func TestServerErrorOtherErrorsAre500(t *testing.T) {
	rec := httptest.NewRecorder()
	serverError(rec, httptest.NewRequest(http.MethodGet, "/", nil), errors.New("boom"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code = %d, want 500", rec.Code)
	}
}
