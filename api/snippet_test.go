package api

import (
	"strings"
	"testing"
)

func TestSecretPatternMasksAdditionalShapes(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string // substring that must appear in the masked output
	}{
		{
			name:  "classic password assignment",
			input: `password=supersecret123`,
			want:  "[REDACTED]",
		},
		{
			name:  "JWT token",
			input: `eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c`,
			want:  "[REDACTED]",
		},
		{
			name:  "AWS access key",
			input: `AKIAIOSFODNN7EXAMPLE`,
			want:  "[REDACTED]",
		},
		{
			name:  "PEM private key block",
			input: "-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAK...\n-----END RSA PRIVATE KEY-----",
			want:  "[REDACTED]",
		},
		{
			name:  "EC private key block",
			input: "-----BEGIN EC PRIVATE KEY-----\nMHQCAQEEIBkg...\n-----END EC PRIVATE KEY-----",
			want:  "[REDACTED]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := maskSecrets(tc.input)
			if !strings.Contains(got, tc.want) {
				t.Errorf("maskSecrets(%q) = %q; want it to contain %q", tc.input, got, tc.want)
			}
		})
	}
}
