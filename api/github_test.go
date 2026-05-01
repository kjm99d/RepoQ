package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestParseGitHubNextLink(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty header",
			in:   "",
			want: "",
		},
		{
			name: "single next link",
			in:   `<https://api.github.com/repos/x/y/branches?per_page=100&page=2>; rel="next"`,
			want: "https://api.github.com/repos/x/y/branches?per_page=100&page=2",
		},
		{
			name: "next first then last",
			in:   `<https://api.github.com/r?page=2>; rel="next", <https://api.github.com/r?page=10>; rel="last"`,
			want: "https://api.github.com/r?page=2",
		},
		{
			name: "prev and next mixed",
			in:   `<https://api.github.com/r?page=1>; rel="prev", <https://api.github.com/r?page=3>; rel="next"`,
			want: "https://api.github.com/r?page=3",
		},
		{
			name: "no next rel",
			in:   `<https://api.github.com/r?page=1>; rel="prev", <https://api.github.com/r?page=10>; rel="last"`,
			want: "",
		},
		{
			name: "missing angle brackets",
			in:   `https://api.github.com/r?page=2; rel="next"`,
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseGitHubNextLink(tc.in)
			if got != tc.want {
				t.Fatalf("parseGitHubNextLink(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestGitHub429RetriesWithBackoff(t *testing.T) {
	callCount := 0
	client := NewGitHubClient("owner", "token")
	client.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			h := make(http.Header)
			h.Set("Retry-After", "1")
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Status:     "429 Too Many Requests",
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(`{"message":"rate limited"}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`[]`)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.ListBranches(ctx, "owner/repo")
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls (1 retry), got %d", callCount)
	}
}

func TestGitHub5xxRetries(t *testing.T) {
	callCount := 0
	client := NewGitHubClient("owner", "token")
	client.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		callCount++
		if callCount == 1 {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Status:     "503 Service Unavailable",
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"message":"unavailable"}`)),
			}, nil
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`[]`)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.ListBranches(ctx, "owner/repo")
	if err != nil {
		t.Fatalf("expected retry to succeed after 503, got: %v", err)
	}
	if callCount < 2 {
		t.Fatalf("expected at least 2 calls (1 retry), got %d", callCount)
	}
}

func TestGitHubCtxCancellation(t *testing.T) {
	client := NewGitHubClient("owner", "token")
	client.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		// Return 503 so doWithRetry enters the backoff select, where ctx cancellation is checked.
		return &http.Response{
			StatusCode: http.StatusServiceUnavailable,
			Status:     "503 Service Unavailable",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{}`)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := client.ListBranches(ctx, "owner/repo")
	if err == nil {
		t.Fatal("expected error from cancelled context, got nil")
	}
	if err != context.DeadlineExceeded && err != context.Canceled {
		t.Logf("got error: %v (may be wrapped context error)", err)
	}
}
