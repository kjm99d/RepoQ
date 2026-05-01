package api

import "testing"

func FuzzMeaningfulTerms(f *testing.F) {
	// Seed corpus: normal questions, edge cases, unicode, empty, whitespace-only.
	seeds := []string{
		"what is the version number",
		"지금 버전 정보 확인해",
		"",
		"   ",
		"foo bar baz",
		"SELECT * FROM users WHERE id=1",
		"a",
		"ab",
		"hello-world/foo_bar.go",
		"!!!???###",
		"한국어 테스트 문자열",
		"\x00\x01\x02",
		"version release 1.0 changelog",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, question string) {
		got := meaningfulTerms(question)
		// Must return a slice (possibly nil/empty) without panicking.
		_ = got
	})
}
