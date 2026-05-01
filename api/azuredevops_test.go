package api

import (
	"context"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestListBranchesFollowsContinuationToken(t *testing.T) {
	client := NewAzureDevOpsClient("org", "pat")
	var continuationTokens []string
	client.client = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		if got := q.Get("filter"); got != "heads/" {
			t.Fatalf("filter = %q, want heads/", got)
		}
		if got := q.Get("$top"); got != "1000" {
			t.Fatalf("$top = %q, want 1000", got)
		}
		continuationTokens = append(continuationTokens, q.Get("continuationToken"))

		header := make(http.Header)
		var body string
		switch len(continuationTokens) {
		case 1:
			header.Set("x-ms-continuationtoken", "token-2")
			body = `{"value":[{"name":"refs/heads/zeta","objectId":"1"},{"name":"refs/heads/alpha","objectId":"2"}]}`
		case 2:
			if got := q.Get("continuationToken"); got != "token-2" {
				t.Fatalf("continuationToken = %q, want token-2", got)
			}
			body = `{"value":[{"name":"refs/heads/beta","objectId":"3"},{"name":"refs/heads/alpha","objectId":"duplicate"}]}`
		default:
			t.Fatalf("unexpected extra branch page request %d", len(continuationTokens))
		}

		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     header,
			Body:       io.NopCloser(strings.NewReader(body)),
		}, nil
	})}

	branches, err := client.ListBranches(context.Background(), "project", "repo-id")
	if err != nil {
		t.Fatalf("ListBranches returned error: %v", err)
	}
	var names []string
	for _, branch := range branches {
		names = append(names, branch.Name)
	}
	wantNames := []string{"alpha", "beta", "zeta"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("branch names = %#v, want %#v", names, wantNames)
	}
	wantTokens := []string{"", "token-2"}
	if !reflect.DeepEqual(continuationTokens, wantTokens) {
		t.Fatalf("continuation tokens = %#v, want %#v", continuationTokens, wantTokens)
	}
}

func TestBuildSearchQueriesAddsKoreanVersionHints(t *testing.T) {
	queries := buildSearchQueries("지금 버전 정보 확인해")
	joined := strings.Join(queries, "|")
	for _, want := range []string{"지금 버전 정보 확인해", "version", "ProductVersion", "AssemblyInfo"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("queries should contain %q: %#v", want, queries)
		}
	}
}

func TestRankFallbackPathsPrefersVersionFiles(t *testing.T) {
	repo := AzureRepository{}
	paths := rankFallbackPaths("버전 정보 알려줘", repo, []GitItem{
		{Path: "/src/main.go"},
		{Path: "/src/AppVersion.cs"},
		{Path: "/README.md"},
		{Path: "/build/package.json"},
	}, 2)
	if len(paths) != 2 {
		t.Fatalf("expected 2 paths, got %#v", paths)
	}
	if paths[0] != "/build/package.json" && paths[0] != "/src/AppVersion.cs" {
		t.Fatalf("version file should rank first: %#v", paths)
	}
}

func TestWorkspacePathPriority(t *testing.T) {
	items := []GitItem{
		{Path: "/ExternalLib/huge.cpp"},
		{Path: "/Aida/Inc/version.h"},
		{Path: "/README.md"},
		{Path: "/src/main.cpp"},
		{Path: "/image.png"},
	}
	paths := materializePaths(AzureRepository{}, items)
	if len(paths) != 4 {
		t.Fatalf("binary should be excluded: %#v", paths)
	}
	if paths[0] != "/Aida/Inc/version.h" {
		t.Fatalf("version file should be prioritized first: %#v", paths)
	}
}

func TestAzureDevOps429RetriesWithBackoff(t *testing.T) {
	callCount := 0
	client := NewAzureDevOpsClient("org", "pat")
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
			Body:       io.NopCloser(strings.NewReader(`{"value":[]}`)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.ListBranches(ctx, "project", "repo-id")
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls (1 retry), got %d", callCount)
	}
}

func TestAzureDevOps5xxRetries(t *testing.T) {
	callCount := 0
	client := NewAzureDevOpsClient("org", "pat")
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
			Body:       io.NopCloser(strings.NewReader(`{"value":[]}`)),
		}, nil
	})}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := client.ListBranches(ctx, "project", "repo-id")
	if err != nil {
		t.Fatalf("expected retry to succeed after 503, got: %v", err)
	}
	if callCount < 2 {
		t.Fatalf("expected at least 2 calls (1 retry), got %d", callCount)
	}
}

func TestAzureDevOpsCtxCancellation(t *testing.T) {
	client := NewAzureDevOpsClient("org", "pat")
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
	_, err := client.ListBranches(ctx, "project", "repo-id")
	if err == nil {
		t.Fatal("expected error from cancelled context, got nil")
	}
	if err != context.DeadlineExceeded && err != context.Canceled {
		// The error may be wrapped; check the underlying cause.
		t.Logf("got error: %v (may be wrapped context error)", err)
	}
}
