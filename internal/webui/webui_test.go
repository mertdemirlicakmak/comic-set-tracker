package webui_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mertdemirlicakmak/comic-set-tracker/internal/webui"
)

func TestHandler(t *testing.T) {
	t.Parallel()

	handler := webui.Handler()

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantInBody string
	}{
		{
			name:       "root serves index",
			method:     http.MethodGet,
			path:       "/",
			wantStatus: http.StatusOK,
			wantInBody: "frontend is not built",
		},
		{
			name:       "unknown path falls back to index",
			method:     http.MethodGet,
			path:       "/setlists/123/builder",
			wantStatus: http.StatusOK,
			wantInBody: "frontend is not built",
		},
		{
			// net/http canonicalizes explicit /index.html requests to "./"
			// — the file is still served, one redirect later.
			name:       "explicit index.html gets canonical redirect",
			method:     http.MethodGet,
			path:       "/index.html",
			wantStatus: http.StatusMovedPermanently,
			wantInBody: "",
		},
		{
			name:       "non-GET rejected",
			method:     http.MethodPost,
			path:       "/",
			wantStatus: http.StatusMethodNotAllowed,
			wantInBody: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(tt.method, tt.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("%s %s status = %d, want %d", tt.method, tt.path, rec.Code, tt.wantStatus)
			}
			if tt.wantInBody != "" && !strings.Contains(rec.Body.String(), tt.wantInBody) {
				t.Errorf("%s %s body does not contain %q", tt.method, tt.path, tt.wantInBody)
			}
		})
	}
}
