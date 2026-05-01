package api

import (
	"errors"
	"testing"
)

func FuzzParseIDPath(f *testing.F) {
	// Seed corpus: valid IDs, missing IDs, malformed IDs, edge cases.
	seeds := []string{
		"/admin/api/users/42",
		"/admin/api/users/",
		"/admin/api/users/abc",
		"/admin/api/users/0",
		"/admin/api/users/-1",
		"/admin/api/users/99999999999999",
		"/admin/api/users/42/groups",
		"/different/path",
		"",
		"/admin/api/users/\x00bad",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	prefix := "/admin/api/users/"
	f.Fuzz(func(t *testing.T, path string) {
		id, tail, err := parseIDPath(path, prefix)
		if err != nil {
			// Must be one of the two sentinel errors — no panics, no other types.
			if !errors.Is(err, ErrPathMissingID) && !errors.Is(err, ErrPathMalformedID) {
				t.Fatalf("unexpected error type: %v", err)
			}
			return
		}
		// On success: id must be a valid int64 (no further constraint), tail is a string.
		_ = id
		_ = tail
	})
}

func FuzzParseGitHubNextLink(f *testing.F) {
	// Seed corpus: valid Link headers, partial headers, garbage.
	seeds := []string{
		`<https://api.github.com/repos/x/y/branches?per_page=100&page=2>; rel="next"`,
		`<https://api.github.com/r?page=2>; rel="next", <https://api.github.com/r?page=10>; rel="last"`,
		`<https://api.github.com/r?page=1>; rel="prev"`,
		``,
		`rel="next"`,
		`<not-a-url>; rel="next"`,
		`<https://example.com/page?x=1&y=2>; rel="next"`,
		`garbage input with no angle brackets`,
		"<\x00>; rel=\"next\"",
		`<https://api.github.com/r>; rel="last"`,
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, header string) {
		got := parseGitHubNextLink(header)
		// Return value must always be a string (no panic). Empty string is valid.
		_ = got
	})
}
