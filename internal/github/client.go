package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/K11Arnav/git-knight/internal/calendar"
)

// DefaultEndpoint is the default GitHub GraphQL API endpoint.
const DefaultEndpoint = "https://api.github.com/graphql"

const (
	defaultTimeout    = 15 * time.Second
	defaultMaxRetries = 3
	defaultBaseDelay  = 500 * time.Millisecond
	defaultUserAgent  = "git-knight"
	maxRetryDelay     = 30 * time.Second
	maxResponseBytes  = 10 << 20 // 10 MiB
	maxUsernameLength = 39
	maxSnippetLength  = 200
)

const calendarQuery = `query Calendar($login: String!) {
  user(login: $login) {
    contributionsCollection {
      contributionCalendar {
        totalContributions
        weeks {
          contributionDays {
            date
            weekday
            contributionCount
            contributionLevel
          }
        }
      }
    }
  }
}`

// ClientOptions configures a GitHub GraphQL Client.
type ClientOptions struct {
	Endpoint   string
	Token      string
	HTTPClient *http.Client
	MaxRetries int
	BaseDelay  time.Duration
	UserAgent  string
}

// Client fetches GitHub contribution calendars via the GraphQL API.
type Client struct {
	endpoint   string
	token      string
	httpClient *http.Client
	maxRetries int
	baseDelay  time.Duration
	userAgent  string
}

// NewClient constructs a Client with defaults applied for unset options.
// If MaxRetries is 0 it defaults to 3; if MaxRetries is negative it is treated as 0.
func NewClient(opts ClientOptions) *Client {
	endpoint := strings.TrimSpace(opts.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}

	maxRetries := opts.MaxRetries
	if maxRetries == 0 {
		maxRetries = defaultMaxRetries
	} else if maxRetries < 0 {
		maxRetries = 0
	}

	baseDelay := opts.BaseDelay
	if baseDelay <= 0 {
		baseDelay = defaultBaseDelay
	}

	userAgent := strings.TrimSpace(opts.UserAgent)
	if userAgent == "" {
		userAgent = defaultUserAgent
	}

	return &Client{
		endpoint:   endpoint,
		token:      strings.TrimSpace(opts.Token),
		httpClient: httpClient,
		maxRetries: maxRetries,
		baseDelay:  baseDelay,
		userAgent:  userAgent,
	}
}

// ValidateUsername checks that login conforms to GitHub username rules:
// non-empty, no leading/trailing whitespace, length <= 39, ASCII letters/digits/hyphens only,
// no leading or trailing hyphen, and no consecutive hyphens.
func ValidateUsername(login string) error {
	if login == "" {
		return errors.New("username must not be empty")
	}
	if strings.TrimSpace(login) != login {
		return fmt.Errorf("username %q must not have leading or trailing whitespace", login)
	}
	if len(login) > maxUsernameLength {
		return fmt.Errorf("username %q exceeds maximum length of %d characters", login, maxUsernameLength)
	}
	if login[0] == '-' || login[len(login)-1] == '-' {
		return fmt.Errorf("username %q must not start or end with a hyphen", login)
	}
	if strings.Contains(login, "--") {
		return fmt.Errorf("username %q must not contain consecutive hyphens", login)
	}
	for i := 0; i < len(login); i++ {
		b := login[i]
		isLetter := (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
		isDigit := b >= '0' && b <= '9'
		if !isLetter && !isDigit && b != '-' {
			return fmt.Errorf("username %q contains invalid character %q (only ASCII letters, digits, and hyphens are allowed)", login, rune(b))
		}
	}
	return nil
}

type graphQLRequest struct {
	Query     string            `json:"query"`
	Variables map[string]string `json:"variables"`
}

type graphQLEnvelope struct {
	Data   *graphQLData   `json:"data"`
	Errors []graphQLError `json:"errors"`
}

type graphQLData struct {
	User *graphQLUser `json:"user"`
}

type graphQLUser struct {
	ContributionsCollection *graphQLContributionsCollection `json:"contributionsCollection"`
}

type graphQLContributionsCollection struct {
	ContributionCalendar *calendar.RawCalendar `json:"contributionCalendar"`
}

type graphQLError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

// FetchCalendar queries the GitHub GraphQL API for the given user's contribution calendar.
func (c *Client) FetchCalendar(ctx context.Context, login string) (calendar.RawCalendar, error) {
	if err := ValidateUsername(login); err != nil {
		return calendar.RawCalendar{}, err
	}
	if c == nil || c.token == "" {
		return calendar.RawCalendar{}, errors.New("GITHUB_TOKEN is required to query the GitHub GraphQL API (use --fixture for offline mode)")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	payload, err := json.Marshal(graphQLRequest{
		Query:     calendarQuery,
		Variables: map[string]string{"login": login},
	})
	if err != nil {
		return calendar.RawCalendar{}, fmt.Errorf("marshal GraphQL request: %w", err)
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return calendar.RawCalendar{}, fmt.Errorf("request canceled: %w", err)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
		if err != nil {
			return calendar.RawCalendar{}, fmt.Errorf("create HTTP request: %s", sanitizeToken(err.Error(), c.token))
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", c.userAgent)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return calendar.RawCalendar{}, fmt.Errorf("github API request aborted: %s", sanitizeToken(err.Error(), c.token))
			}
			lastErr = fmt.Errorf("github API transport error: %s", sanitizeToken(err.Error(), c.token))
			if attempt < c.maxRetries {
				if sleepErr := sleepWithContext(ctx, c.backoffDuration(attempt)); sleepErr != nil {
					return calendar.RawCalendar{}, fmt.Errorf("github API retry canceled: %w", sleepErr)
				}
				continue
			}
			return calendar.RawCalendar{}, fmt.Errorf("%s (after %d attempts)", lastErr.Error(), attempt+1)
		}

		body, readErr := readBodyAndClose(resp.Body)
		if readErr != nil {
			if ctx.Err() != nil || errors.Is(readErr, context.Canceled) || errors.Is(readErr, context.DeadlineExceeded) {
				return calendar.RawCalendar{}, fmt.Errorf("read github API response aborted: %s", sanitizeToken(readErr.Error(), c.token))
			}
			lastErr = fmt.Errorf("read github API response: %s", sanitizeToken(readErr.Error(), c.token))
			if attempt < c.maxRetries {
				if sleepErr := sleepWithContext(ctx, c.backoffDuration(attempt)); sleepErr != nil {
					return calendar.RawCalendar{}, fmt.Errorf("github API retry canceled: %w", sleepErr)
				}
				continue
			}
			return calendar.RawCalendar{}, fmt.Errorf("%s (after %d attempts)", lastErr.Error(), attempt+1)
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			snippet := extractErrorSnippet(body, c.token)
			lastErr = formatHTTPError("GitHub API rate limit exceeded", resp.StatusCode, snippet)
			if attempt < c.maxRetries {
				wait, ok := parseRetryAfter(resp.Header.Get("Retry-After"), maxRetryDelay)
				if !ok {
					wait = c.backoffDuration(attempt)
				}
				if sleepErr := sleepWithContext(ctx, wait); sleepErr != nil {
					return calendar.RawCalendar{}, fmt.Errorf("github API retry canceled: %w", sleepErr)
				}
				continue
			}
			return calendar.RawCalendar{}, fmt.Errorf("%s (after %d attempts)", lastErr.Error(), attempt+1)
		}

		if isTransientStatus(resp.StatusCode) {
			snippet := extractErrorSnippet(body, c.token)
			lastErr = formatHTTPError("GitHub API temporary error", resp.StatusCode, snippet)
			if attempt < c.maxRetries {
				if sleepErr := sleepWithContext(ctx, c.backoffDuration(attempt)); sleepErr != nil {
					return calendar.RawCalendar{}, fmt.Errorf("github API retry canceled: %w", sleepErr)
				}
				continue
			}
			return calendar.RawCalendar{}, fmt.Errorf("%s (after %d attempts)", lastErr.Error(), attempt+1)
		}

		if resp.StatusCode == http.StatusForbidden {
			snippet := extractErrorSnippet(body, c.token)
			if isRateLimitForbidden(resp.Header, body) {
				msg := "GitHub API rate limit exceeded"
				if reset := formatRateLimitReset(resp.Header.Get("X-RateLimit-Reset")); reset != "" {
					msg += " (resets at " + reset + ")"
				}
				return calendar.RawCalendar{}, formatHTTPError(msg, resp.StatusCode, snippet)
			}
			return calendar.RawCalendar{}, formatHTTPError("GitHub API access forbidden", resp.StatusCode, snippet)
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			snippet := extractErrorSnippet(body, c.token)
			prefix := "GitHub API error"
			if resp.StatusCode == http.StatusUnauthorized {
				prefix = "GitHub API authentication failed (check GITHUB_TOKEN)"
			}
			return calendar.RawCalendar{}, formatHTTPError(prefix, resp.StatusCode, snippet)
		}

		cal, err := decodeGraphQLEnvelope(body, c.token)
		if err != nil {
			return calendar.RawCalendar{}, err
		}
		cal.Username = login
		return cal, nil
	}

	return calendar.RawCalendar{}, lastErr
}

// LoadFixture reads a contribution calendar JSON fixture from path.
// It supports both a full GitHub GraphQL response envelope and a direct calendar.RawCalendar JSON object.
func LoadFixture(path string) (calendar.RawCalendar, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return calendar.RawCalendar{}, fmt.Errorf("read fixture %q: %w", path, err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return calendar.RawCalendar{}, fmt.Errorf("fixture %q is empty", path)
	}

	var probe struct {
		Data   json.RawMessage `json:"data"`
		Errors []graphQLError  `json:"errors"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return calendar.RawCalendar{}, fmt.Errorf("parse fixture %q as JSON: %w", path, err)
	}

	if len(probe.Errors) > 0 || len(probe.Data) > 0 {
		cal, err := decodeGraphQLEnvelope(data, "")
		if err != nil {
			return calendar.RawCalendar{}, fmt.Errorf("fixture %q: %w", path, err)
		}
		return cal, nil
	}

	var raw calendar.RawCalendar
	if err := json.Unmarshal(data, &raw); err != nil {
		return calendar.RawCalendar{}, fmt.Errorf("parse fixture %q as RawCalendar: %w", path, err)
	}
	if raw.Weeks == nil {
		return calendar.RawCalendar{}, fmt.Errorf("fixture %q: missing contribution calendar data (expected GraphQL envelope or RawCalendar with weeks)", path)
	}
	return raw, nil
}

func decodeGraphQLEnvelope(body []byte, token string) (calendar.RawCalendar, error) {
	var env graphQLEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return calendar.RawCalendar{}, fmt.Errorf("malformed GraphQL JSON response: %s", sanitizeToken(err.Error(), token))
	}
	if len(env.Errors) > 0 {
		parts := make([]string, 0, len(env.Errors))
		for _, e := range env.Errors {
			msg := sanitizeToken(strings.TrimSpace(e.Message), token)
			errType := sanitizeToken(strings.TrimSpace(e.Type), token)
			switch {
			case errType != "" && msg != "":
				parts = append(parts, fmt.Sprintf("%s: %s", errType, msg))
			case errType != "":
				parts = append(parts, errType)
			case msg != "":
				parts = append(parts, msg)
			default:
				parts = append(parts, "unknown GraphQL error")
			}
		}
		return calendar.RawCalendar{}, fmt.Errorf("GraphQL API returned errors: %s", strings.Join(parts, "; "))
	}
	if env.Data == nil {
		return calendar.RawCalendar{}, errors.New("malformed GraphQL response: missing data field")
	}
	if env.Data.User == nil {
		return calendar.RawCalendar{}, errors.New("GitHub user not found")
	}
	if env.Data.User.ContributionsCollection == nil {
		return calendar.RawCalendar{}, errors.New("malformed GraphQL response: missing contributionsCollection")
	}
	if env.Data.User.ContributionsCollection.ContributionCalendar == nil {
		return calendar.RawCalendar{}, errors.New("malformed GraphQL response: missing contributionCalendar")
	}
	cal := *env.Data.User.ContributionsCollection.ContributionCalendar
	if cal.Weeks == nil {
		return calendar.RawCalendar{}, errors.New("malformed GraphQL response: missing contributionCalendar.weeks")
	}
	return cal, nil
}

func readBodyAndClose(r io.ReadCloser) ([]byte, error) {
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("response body exceeds %d bytes", maxResponseBytes)
	}
	return data, nil
}

func isTransientStatus(code int) bool {
	switch code {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

func isRateLimitForbidden(headers http.Header, body []byte) bool {
	if strings.TrimSpace(headers.Get("X-RateLimit-Remaining")) == "0" {
		return true
	}
	lower := strings.ToLower(string(body))
	return strings.Contains(lower, "rate limit")
}

func formatRateLimitReset(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	ts, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.RFC3339)
}

func parseRetryAfter(raw string, capDelay time.Duration) (time.Duration, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	secs, err := strconv.Atoi(raw)
	if err != nil || secs < 0 {
		return 0, false
	}
	if capDelay > 0 && int64(secs) > int64(capDelay/time.Second) {
		return capDelay, true
	}
	return time.Duration(secs) * time.Second, true
}

func (c *Client) backoffDuration(attempt int) time.Duration {
	delay := c.baseDelay
	for i := 0; i < attempt; i++ {
		if delay >= maxRetryDelay/2 {
			return maxRetryDelay
		}
		delay *= 2
	}
	if delay > maxRetryDelay {
		return maxRetryDelay
	}
	return delay
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func extractErrorSnippet(body []byte, token string) string {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return ""
	}
	var msgPayload struct {
		Message string `json:"message"`
	}
	var text string
	if err := json.Unmarshal(trimmed, &msgPayload); err == nil && strings.TrimSpace(msgPayload.Message) != "" {
		text = msgPayload.Message
	} else {
		text = string(trimmed)
	}
	text = strings.Join(strings.Fields(text), " ")
	text = sanitizeToken(text, token)
	if len(text) > maxSnippetLength {
		text = text[:maxSnippetLength] + "..."
	}
	return text
}

func formatHTTPError(prefix string, statusCode int, snippet string) error {
	if snippet != "" {
		return fmt.Errorf("%s (HTTP %d): %s", prefix, statusCode, snippet)
	}
	return fmt.Errorf("%s (HTTP %d)", prefix, statusCode)
}

func sanitizeToken(s, token string) string {
	if token == "" {
		return s
	}
	return strings.ReplaceAll(s, token, "[REDACTED]")
}
