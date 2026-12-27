package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/K11Arnav/git-knight/internal/calendar"
)

func TestValidateUsername(t *testing.T) {
	valid := []string{
		"K11Arnav",
		"a",
		"foo-bar-1",
		"A1",
		strings.Repeat("a", 39),
	}
	for _, login := range valid {
		if err := ValidateUsername(login); err != nil {
			t.Errorf("ValidateUsername(%q) unexpected error: %v", login, err)
		}
	}

	invalid := []struct {
		name  string
		login string
	}{
		{"empty", ""},
		{"whitespace only", "   "},
		{"leading space", " octocat"},
		{"trailing space", "octocat "},
		{"leading tab", "\toctocat"},
		{"trailing newline", "octocat\n"},
		{"too long", strings.Repeat("a", 40)},
		{"leading hyphen", "-octocat"},
		{"trailing hyphen", "octocat-"},
		{"only hyphen", "-"},
		{"consecutive hyphens", "octo--cat"},
		{"underscore", "octo_cat"},
		{"space inside", "octo cat"},
		{"slash", "octo/cat"},
		{"special char", "octo@cat"},
		{"unicode", "octocät"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateUsername(tc.login); err == nil {
				t.Errorf("ValidateUsername(%q) expected error, got nil", tc.login)
			}
		})
	}
}

func TestNewClientDefaults(t *testing.T) {
	c := NewClient(ClientOptions{})
	if c.endpoint != DefaultEndpoint {
		t.Errorf("endpoint = %q, want %q", c.endpoint, DefaultEndpoint)
	}
	if c.httpClient == nil {
		t.Fatal("httpClient is nil")
	}
	if c.httpClient.Timeout != 15*time.Second {
		t.Errorf("timeout = %v, want %v", c.httpClient.Timeout, 15*time.Second)
	}
	if c.maxRetries != 3 {
		t.Errorf("maxRetries = %d, want 3", c.maxRetries)
	}
	if c.baseDelay != 500*time.Millisecond {
		t.Errorf("baseDelay = %v, want %v", c.baseDelay, 500*time.Millisecond)
	}
	if c.userAgent != "git-knight" {
		t.Errorf("userAgent = %q, want %q", c.userAgent, "git-knight")
	}

	cNoRetry := NewClient(ClientOptions{MaxRetries: -1})
	if cNoRetry.maxRetries != 0 {
		t.Errorf("negative MaxRetries resulted in %d, want 0", cNoRetry.maxRetries)
	}
}

func TestFetchCalendarSuccess(t *testing.T) {
	const testToken = "ghp_super_secret_test_token_123"
	var receivedReq graphQLRequest
	var authHeader, contentType, accept, userAgent string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		authHeader = r.Header.Get("Authorization")
		contentType = r.Header.Get("Content-Type")
		accept = r.Header.Get("Accept")
		userAgent = r.Header.Get("User-Agent")

		if err := json.NewDecoder(r.Body).Decode(&receivedReq); err != nil {
			t.Fatalf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"data": {
				"user": {
					"contributionsCollection": {
						"contributionCalendar": {
							"totalContributions": 7,
							"weeks": [
								{
									"contributionDays": [
										{
											"date": "2026-01-04",
											"weekday": 0,
											"contributionCount": 3,
											"contributionLevel": "FIRST_QUARTILE"
										},
										{
											"date": "2026-01-05",
											"weekday": 1,
											"contributionCount": 4,
											"contributionLevel": "SECOND_QUARTILE"
										}
									]
								}
							]
						}
					}
				}
			}
		}`))
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{
		Endpoint:  srv.URL,
		Token:     testToken,
		BaseDelay: time.Millisecond,
	})

	cal, err := client.FetchCalendar(context.Background(), "K11Arnav")
	if err != nil {
		t.Fatalf("FetchCalendar unexpected error: %v", err)
	}

	if authHeader != "Bearer "+testToken {
		t.Errorf("Authorization = %q, want %q", authHeader, "Bearer "+testToken)
	}
	if contentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", contentType)
	}
	if accept != "application/json" {
		t.Errorf("Accept = %q, want application/json", accept)
	}
	if userAgent != "git-knight" {
		t.Errorf("User-Agent = %q, want git-knight", userAgent)
	}
	if receivedReq.Variables["login"] != "K11Arnav" {
		t.Errorf("variables.login = %q, want K11Arnav", receivedReq.Variables["login"])
	}
	if !strings.Contains(receivedReq.Query, "contributionCalendar") {
		t.Errorf("query missing contributionCalendar: %q", receivedReq.Query)
	}

	if cal.Username != "K11Arnav" {
		t.Errorf("cal.Username = %q, want K11Arnav", cal.Username)
	}
	if cal.TotalContributions != 7 {
		t.Errorf("cal.TotalContributions = %d, want 7", cal.TotalContributions)
	}
	if len(cal.Weeks) != 1 || len(cal.Weeks[0].ContributionDays) != 2 {
		t.Fatalf("unexpected weeks payload: %+v", cal.Weeks)
	}
}

func TestFetchCalendarMissingTokenNoRequest(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{
		Endpoint: srv.URL,
		Token:    "   ",
	})

	_, err := client.FetchCalendar(context.Background(), "K11Arnav")
	if err == nil {
		t.Fatal("expected error for missing token, got nil")
	}
	if !strings.Contains(err.Error(), "GITHUB_TOKEN") {
		t.Errorf("error %q should mention GITHUB_TOKEN", err.Error())
	}
	if !strings.Contains(err.Error(), "--fixture") {
		t.Errorf("error %q should suggest --fixture", err.Error())
	}
	if calls.Load() != 0 {
		t.Errorf("expected 0 HTTP calls, got %d", calls.Load())
	}
}

func TestFetchCalendarInvalidUsernameNoRequest(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{
		Endpoint: srv.URL,
		Token:    "ghp_valid_token",
	})

	_, err := client.FetchCalendar(context.Background(), "bad--name")
	if err == nil {
		t.Fatal("expected error for invalid username, got nil")
	}
	if calls.Load() != 0 {
		t.Errorf("expected 0 HTTP calls, got %d", calls.Load())
	}
}

func TestFetchCalendarGraphQLErrorsAndMalformedResponses(t *testing.T) {
	tests := []struct {
		name        string
		body        string
		wantContain string
	}{
		{
			name:        "graphql errors array",
			body:        `{"data":{"user":null},"errors":[{"type":"NOT_FOUND","message":"Could not resolve to a User with the login of 'nope'."}]}`,
			wantContain: "NOT_FOUND",
		},
		{
			name:        "null user",
			body:        `{"data":{"user":null}}`,
			wantContain: "not found",
		},
		{
			name:        "missing contributionsCollection",
			body:        `{"data":{"user":{}}}`,
			wantContain: "contributionsCollection",
		},
		{
			name:        "missing contributionCalendar",
			body:        `{"data":{"user":{"contributionsCollection":{}}}}`,
			wantContain: "contributionCalendar",
		},
		{
			name:        "missing weeks",
			body:        `{"data":{"user":{"contributionsCollection":{"contributionCalendar":{"totalContributions":0}}}}}`,
			wantContain: "weeks",
		},
		{
			name:        "malformed json",
			body:        `{not json`,
			wantContain: "malformed",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewClient(ClientOptions{
				Endpoint:  srv.URL,
				Token:     "ghp_secret",
				BaseDelay: time.Millisecond,
			})
			_, err := client.FetchCalendar(context.Background(), "octocat")
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantContain)
			}
			if !strings.Contains(err.Error(), tc.wantContain) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantContain)
			}
		})
	}
}

func TestFetchCalendarNonTransientErrorsNoRetryAndNoTokenLeak(t *testing.T) {
	const secretToken = "ghp_DO_NOT_LEAK_TOKEN_XYZ987"
	tests := []struct {
		name        string
		status      int
		headers     map[string]string
		body        string
		wantContain string
	}{
		{
			name:        "401 unauthorized",
			status:      http.StatusUnauthorized,
			body:        `{"message":"Bad credentials for ` + secretToken + `"}`,
			wantContain: "401",
		},
		{
			name:        "403 forbidden",
			status:      http.StatusForbidden,
			body:        `{"message":"Resource not accessible by integration (` + secretToken + `)"}`,
			wantContain: "forbidden",
		},
		{
			name:   "403 rate limit header",
			status: http.StatusForbidden,
			headers: map[string]string{
				"X-RateLimit-Remaining": "0",
				"X-RateLimit-Reset":     "1767225600",
			},
			body:        `{"message":"API rate limit exceeded"}`,
			wantContain: "rate limit",
		},
		{
			name:        "403 rate limit body",
			status:      http.StatusForbidden,
			body:        `{"message":"You have exceeded a secondary rate limit"}`,
			wantContain: "rate limit",
		},
		{
			name:        "404 not found",
			status:      http.StatusNotFound,
			body:        `{"message":"Not Found"}`,
			wantContain: "404",
		},
		{
			name:        "400 bad request",
			status:      http.StatusBadRequest,
			body:        `{"message":"Bad Request"}`,
			wantContain: "400",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			client := NewClient(ClientOptions{
				Endpoint:   srv.URL,
				Token:      secretToken,
				MaxRetries: 3,
				BaseDelay:  time.Millisecond,
			})

			_, err := client.FetchCalendar(context.Background(), "octocat")
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if calls.Load() != 1 {
				t.Errorf("expected exactly 1 attempt (no retry), got %d", calls.Load())
			}
			if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(tc.wantContain)) {
				t.Errorf("error = %q, want substring %q", err.Error(), tc.wantContain)
			}
			if strings.Contains(err.Error(), secretToken) {
				t.Errorf("error leaked secret token: %q", err.Error())
			}
		})
	}
}

func TestFetchCalendarRetry429AndExhaustion(t *testing.T) {
	t.Run("recovers on retry with Retry-After", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"message":"rate limited"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"user":{"contributionsCollection":{"contributionCalendar":{"totalContributions":1,"weeks":[]}}}}}`))
		}))
		defer srv.Close()

		client := NewClient(ClientOptions{
			Endpoint:   srv.URL,
			Token:      "ghp_secret",
			MaxRetries: 2,
			BaseDelay:  time.Millisecond,
		})

		cal, err := client.FetchCalendar(context.Background(), "octocat")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cal.TotalContributions != 1 {
			t.Errorf("TotalContributions = %d, want 1", cal.TotalContributions)
		}
		if calls.Load() != 2 {
			t.Errorf("expected 2 attempts, got %d", calls.Load())
		}
	})

	t.Run("honors Retry-After seconds delay", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		client := NewClient(ClientOptions{
			Endpoint:   srv.URL,
			Token:      "ghp_secret",
			MaxRetries: 2,
			BaseDelay:  time.Millisecond,
		})

		start := time.Now()
		_, err := client.FetchCalendar(ctx, "octocat")
		elapsed := time.Since(start)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context deadline exceeded, got %v", err)
		}
		if calls.Load() != 1 {
			t.Errorf("expected 1 attempt before Retry-After wait canceled, got %d", calls.Load())
		}
		if elapsed > 500*time.Millisecond {
			t.Errorf("cancel took too long: %v", elapsed)
		}
	})

	t.Run("exhausts bounded retries on 429", func(t *testing.T) {
		var calls atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer srv.Close()

		client := NewClient(ClientOptions{
			Endpoint:   srv.URL,
			Token:      "ghp_secret",
			MaxRetries: 2,
			BaseDelay:  time.Millisecond,
		})

		_, err := client.FetchCalendar(context.Background(), "octocat")
		if err == nil {
			t.Fatal("expected error after exhausting retries, got nil")
		}
		if !strings.Contains(err.Error(), "429") {
			t.Errorf("error = %q, want 429", err.Error())
		}
		if calls.Load() != 3 {
			t.Errorf("expected 3 total attempts (1 + 2 retries), got %d", calls.Load())
		}
	})
}

func TestFetchCalendarTransient5xxRecovery(t *testing.T) {
	for _, status := range []int{http.StatusBadGateway, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.WriteHeader(status)
					_, _ = w.Write([]byte("temporary outage"))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"data":{"user":{"contributionsCollection":{"contributionCalendar":{"totalContributions":5,"weeks":[]}}}}}`))
			}))
			defer srv.Close()

			client := NewClient(ClientOptions{
				Endpoint:   srv.URL,
				Token:      "ghp_secret",
				MaxRetries: 2,
				BaseDelay:  time.Millisecond,
			})

			cal, err := client.FetchCalendar(context.Background(), "octocat")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cal.TotalContributions != 5 {
				t.Errorf("TotalContributions = %d, want 5", cal.TotalContributions)
			}
			if calls.Load() != 2 {
				t.Errorf("expected 2 attempts, got %d", calls.Load())
			}
		})
	}
}

func TestFetchCalendarContextCancellationStopsRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()

	client := NewClient(ClientOptions{
		Endpoint:   srv.URL,
		Token:      "ghp_secret",
		MaxRetries: 5,
		BaseDelay:  5 * time.Second,
	})

	start := time.Now()
	_, err := client.FetchCalendar(ctx, "octocat")
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if calls.Load() != 1 {
		t.Errorf("expected 1 attempt, got %d", calls.Load())
	}
	if elapsed > 500*time.Millisecond {
		t.Errorf("expected prompt cancellation, took %v", elapsed)
	}
}

func TestLoadFixture(t *testing.T) {
	t.Run("real GraphQL envelope fixture and NewBoard", func(t *testing.T) {
		cal, err := LoadFixture(filepath.Join("..", "..", "testdata", "calendar.json"))
		if err != nil {
			t.Fatalf("LoadFixture real fixture failed: %v", err)
		}
		if cal.TotalContributions <= 0 {
			t.Errorf("expected positive TotalContributions, got %d", cal.TotalContributions)
		}
		if len(cal.Weeks) == 0 {
			t.Fatal("expected non-empty Weeks")
		}

		board, err := calendar.NewBoard(cal)
		if err != nil {
			t.Fatalf("calendar.NewBoard failed on loaded fixture: %v", err)
		}
		if board.ValidCount == 0 {
			t.Error("expected board.ValidCount > 0")
		}
		if board.TotalContributions != cal.TotalContributions {
			t.Errorf("board.TotalContributions = %d, want %d", board.TotalContributions, cal.TotalContributions)
		}
	})

	t.Run("direct RawCalendar JSON", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "raw.json")
		content := `{
			"username": "fixture-user",
			"totalContributions": 4,
			"weeks": [
				{
					"contributionDays": [
						{
							"date": "2026-01-04",
							"weekday": 0,
							"contributionCount": 4,
							"contributionLevel": "SECOND_QUARTILE"
						}
					]
				}
			]
		}`
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatalf("write temp fixture: %v", err)
		}

		cal, err := LoadFixture(p)
		if err != nil {
			t.Fatalf("LoadFixture direct RawCalendar failed: %v", err)
		}
		if cal.Username != "fixture-user" {
			t.Errorf("Username = %q, want fixture-user", cal.Username)
		}
		if cal.TotalContributions != 4 {
			t.Errorf("TotalContributions = %d, want 4", cal.TotalContributions)
		}
		if _, err := calendar.NewBoard(cal); err != nil {
			t.Fatalf("calendar.NewBoard failed on direct fixture: %v", err)
		}
	})

	t.Run("error cases", func(t *testing.T) {
		dir := t.TempDir()
		write := func(name, content string) string {
			p := filepath.Join(dir, name)
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
			return p
		}

		cases := []struct {
			name string
			path string
		}{
			{"missing file", filepath.Join(dir, "does-not-exist.json")},
			{"empty file", write("empty.json", "   \n")},
			{"malformed json", write("bad.json", "{not valid")},
			{"graphql errors", write("gql_err.json", `{"errors":[{"type":"NOT_FOUND","message":"nope"}]}`)},
			{"graphql null user", write("null_user.json", `{"data":{"user":null}}`)},
			{"missing calendar", write("no_cal.json", `{"data":{"user":{"contributionsCollection":{}}}}`)},
			{"missing weeks", write("no_weeks.json", `{"totalContributions":0}`)},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := LoadFixture(tc.path); err == nil {
					t.Errorf("LoadFixture(%s) expected error, got nil", tc.name)
				}
			})
		}
	})
}
