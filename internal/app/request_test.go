package app

import (
	"context"
	"testing"
	"time"

	"github.com/cruxstack/aws-rds-maintenance-machine/internal/config"
	"github.com/cruxstack/aws-rds-maintenance-machine/internal/machine"
	"github.com/cruxstack/aws-rds-maintenance-machine/internal/notifiers"
	"github.com/cruxstack/aws-rds-maintenance-machine/internal/storage"
)

// testApp creates a minimal App for testing HTTP routing.
func testApp(t *testing.T) *App {
	t.Helper()

	cfg := &config.Config{
		AWSRegion:  "us-east-1",
		DemoMode:   true,
		AdminToken: "test-admin-token",
	}

	engine := machine.NewEngine(machine.EngineConfig{
		Store:               &storage.NullStore{},
		DefaultRegion:       "us-east-1",
		DefaultWaitTimeout:  5 * time.Minute,
		DefaultPollInterval: 1 * time.Second,
	})

	return NewWithEngine(cfg, engine, &notifiers.NullNotifier{})
}

func TestHandleRequest_HTTPRouting(t *testing.T) {
	app := testApp(t)
	ctx := context.Background()

	tests := []struct {
		name           string
		method         string
		path           string
		body           []byte
		wantStatus     int
		wantBodySubstr string
	}{
		{
			name:       "GET / returns HTML",
			method:     "GET",
			path:       "/",
			wantStatus: 200,
		},
		{
			name:       "GET /api/operations returns list",
			method:     "GET",
			path:       "/api/operations",
			wantStatus: 200,
		},
		{
			name:       "GET unknown path returns 404",
			method:     "GET",
			path:       "/api/unknown",
			wantStatus: 404,
		},
		{
			name:       "POST /api/operations without body returns error",
			method:     "POST",
			path:       "/api/operations",
			body:       []byte("not json"),
			wantStatus: 400,
		},
		{
			name:       "GET /server/status returns 200",
			method:     "GET",
			path:       "/server/status",
			wantStatus: 200,
		},
		{
			name:       "GET /server/config returns 200",
			method:     "GET",
			path:       "/server/config",
			wantStatus: 200,
		},
		{
			name:           "GET nonexistent operation returns 404",
			method:         "GET",
			path:           "/api/operations/nonexistent-id",
			wantStatus:     404,
			wantBodySubstr: "not found",
		},
		{
			name:       "DELETE nonexistent operation returns 404",
			method:     "DELETE",
			path:       "/api/operations/nonexistent-id",
			wantStatus: 404,
		},
		{
			name:       "GET /static/styles.css returns CSS",
			method:     "GET",
			path:       "/static/styles.css",
			wantStatus: 200,
		},
		{
			name:       "GET /static/main.js returns JS",
			method:     "GET",
			path:       "/static/main.js",
			wantStatus: 200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := Request{
				Method:  tt.method,
				Path:    tt.path,
				Body:    tt.body,
				Headers: map[string]string{"authorization": "Bearer test-admin-token"},
			}

			resp := app.HandleRequest(ctx, req)

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("got status %d, want %d. Body: %s", resp.StatusCode, tt.wantStatus, string(resp.Body))
			}

			if tt.wantBodySubstr != "" && len(resp.Body) > 0 {
				body := string(resp.Body)
				if !contains(body, tt.wantBodySubstr) {
					t.Errorf("body %q does not contain %q", body, tt.wantBodySubstr)
				}
			}
		})
	}
}

func TestHandleRequest_Auth(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name       string
		token      string
		method     string
		path       string
		auth       string
		wantStatus int
	}{
		{"api without token", "test-admin-token", "GET", "/api/operations", "", 401},
		{"api with wrong token", "test-admin-token", "GET", "/api/operations", "Bearer nope", 401},
		{"api with wrong scheme", "test-admin-token", "GET", "/api/operations", "Basic test-admin-token", 401},
		{"api with token", "test-admin-token", "GET", "/api/operations", "Bearer test-admin-token", 200},
		{"api with lowercase scheme", "test-admin-token", "GET", "/api/operations", "bearer test-admin-token", 200},
		{"api config without token", "test-admin-token", "GET", "/api/config", "", 401},
		{"create without token", "test-admin-token", "POST", "/api/operations", "", 401},
		{"start without token", "test-admin-token", "POST", "/api/operations/x/start", "", 401},
		{"delete without token", "test-admin-token", "DELETE", "/api/operations/x", "", 401},
		{"server status without token", "test-admin-token", "GET", "/server/status", "", 401},
		{"server status with token", "test-admin-token", "GET", "/server/status", "Bearer test-admin-token", 200},
		{"mock proxy without token", "test-admin-token", "GET", "/mock/state", "", 401},
		{"unknown path without token", "test-admin-token", "GET", "/api/unknown", "", 401},
		{"ui without token", "test-admin-token", "GET", "/", "", 200},
		{"ui asset without token", "test-admin-token", "GET", "/assets/missing.js", "", 404},
		{"favicon without token", "test-admin-token", "GET", "/favicon.svg", "", 200},
		{"legacy static without token", "test-admin-token", "GET", "/static/main.js", "", 200},
		{"api open when token unset", "", "GET", "/api/operations", "", 200},
		{"server status open when token unset", "", "GET", "/server/status", "", 200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := testApp(t)
			app.Config.AdminToken = tt.token

			req := Request{Method: tt.method, Path: tt.path, Headers: map[string]string{}}
			if tt.auth != "" {
				req.Headers["authorization"] = tt.auth
			}

			resp := app.HandleRequest(ctx, req)
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("got status %d, want %d. Body: %s", resp.StatusCode, tt.wantStatus, string(resp.Body))
			}
			if resp.StatusCode == 401 && resp.Headers["WWW-Authenticate"] != "Bearer" {
				t.Errorf("401 without WWW-Authenticate: Bearer header")
			}
		})
	}
}

func TestHandleRequest_AuthWithBasePath(t *testing.T) {
	app := testApp(t)
	app.Config.BasePath = "/rds-maint"

	resp := app.HandleRequest(context.Background(), Request{Method: "GET", Path: "/rds-maint/api/operations"})
	if resp.StatusCode != 401 {
		t.Errorf("got status %d, want 401", resp.StatusCode)
	}

	resp = app.HandleRequest(context.Background(), Request{Method: "GET", Path: "/rds-maint/"})
	if resp.StatusCode != 200 {
		t.Errorf("got status %d, want 200", resp.StatusCode)
	}
}

func TestHandleRequest_BasePath(t *testing.T) {
	cfg := &config.Config{
		AWSRegion: "us-east-1",
		DemoMode:  true,
		BasePath:  "/rds-maint",
	}

	engine := machine.NewEngine(machine.EngineConfig{
		Store:         &storage.NullStore{},
		DefaultRegion: "us-east-1",
	})

	app := NewWithEngine(cfg, engine, &notifiers.NullNotifier{})
	ctx := context.Background()

	tests := []struct {
		name       string
		path       string
		wantStatus int
	}{
		{
			name:       "base path stripped - root",
			path:       "/rds-maint/",
			wantStatus: 200,
		},
		{
			name:       "base path stripped - api",
			path:       "/rds-maint/api/operations",
			wantStatus: 200,
		},
		{
			name:       "base path stripped - static",
			path:       "/rds-maint/static/styles.css",
			wantStatus: 200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := Request{
				Method: "GET",
				Path:   tt.path,
			}

			resp := app.HandleRequest(ctx, req)

			if resp.StatusCode != tt.wantStatus {
				t.Errorf("got status %d, want %d", resp.StatusCode, tt.wantStatus)
			}
		})
	}
}

func TestIsStaticPath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/", true},
		{"/static/main.js", true},
		{"/static/styles.css", true},
		{"/favicon.svg", true},
		{"/favicon-demo.svg", true},
		{"/api/operations", false},
		{"/api/regions", false},
		{"/server/status", false},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := isStaticPath(tt.path)
			if got != tt.want {
				t.Errorf("isStaticPath(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 ||
		(len(s) > 0 && len(substr) > 0 && stringContains(s, substr)))
}

func stringContains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
