package api

import "testing"

func FuzzCleanBranch(f *testing.F) {
	// Seed corpus: typical branch names, refs/heads/ prefixed, empty, edge cases.
	seeds := []string{
		"main",
		"refs/heads/main",
		"refs/heads/release/1.0",
		"develop",
		"feature/my-feature",
		"",
		"   ",
		"refs/heads/",
		"refs/heads/feature/nested/deep",
		"\x00\x01",
		"release/2024.01.01",
		"hotfix/TICKET-1234",
		"refs/heads/\x00bad",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, branch string) {
		got := cleanBranch(branch)
		// Must return a non-empty string without panicking.
		if got == "" {
			t.Fatalf("cleanBranch(%q) returned empty string", branch)
		}
	})
}
