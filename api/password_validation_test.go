package api

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"too short", "short", true},
		{"exactly 8 below floor", "abcdefgh", true},
		{"exactly 11 below floor", "abcdefghijk", true},
		{"exactly 12 at floor", "abcdefghijkl", false},
		{"empty", "", true},
		{"common admin", "admin", true},
		{"common password", "password", true},
		{"common 12345678", "12345678", true},
		{"common qwerty mixed case", "QwErTy", true},
		{"good 12 chars", "correct horse", false},
		{"73 bytes (over bcrypt cap)", strings.Repeat("a", 73), true},
		{"72 bytes (at bcrypt cap)", strings.Repeat("a", 72), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validatePassword(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("validatePassword(%q): want error, got nil", tc.input)
				}
				if !errors.Is(err, ErrWeakPassword) {
					t.Fatalf("validatePassword(%q): want ErrWeakPassword, got %v", tc.input, err)
				}
			} else if err != nil {
				t.Fatalf("validatePassword(%q): unexpected error %v", tc.input, err)
			}
		})
	}
}
