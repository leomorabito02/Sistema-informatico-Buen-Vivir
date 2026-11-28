package crypto

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestResolveGoogleCredentialsJSON(t *testing.T) {
	validJSON := `{"type":"service_account","project_id":"ceibuenvivir"}`
	validB64 := base64.StdEncoding.EncodeToString([]byte(validJSON))
	emptyRead := func(string) ([]byte, error) {
		return nil, errors.New("unexpected file read")
	}
	fileRead := func(path string) ([]byte, error) {
		if path != "/var/secrets/sa.json" {
			return nil, errors.New("wrong path")
		}
		return []byte(validJSON), nil
	}

	cases := []struct {
		name     string
		env      map[string]string
		readFile func(string) ([]byte, error)
		wantOK   bool
	}{
		{
			name: "prefers GOOGLE_APPLICATION_CREDENTIALS_BASE64 over malformed GAC",
			env: map[string]string{
				"GOOGLE_APPLICATION_CREDENTIALS":        `{"type":"service_account"`,
				"GOOGLE_APPLICATION_CREDENTIALS_BASE64": validB64,
			},
			readFile: emptyRead,
			wantOK:   true,
		},
		{
			name:     "falls back to FIREBASE_CREDENTIALS_BASE64",
			env:      map[string]string{"FIREBASE_CREDENTIALS_BASE64": validB64},
			readFile: emptyRead,
			wantOK:   true,
		},
		{
			name:     "falls back to FIREBASE_CREDENTIALS_JSON",
			env:      map[string]string{"FIREBASE_CREDENTIALS_JSON": validJSON},
			readFile: emptyRead,
			wantOK:   true,
		},
		{
			name:     "supports file path GAC",
			env:      map[string]string{"GOOGLE_APPLICATION_CREDENTIALS": "/var/secrets/sa.json"},
			readFile: fileRead,
			wantOK:   true,
		},
		{
			name:     "ignores corrupted GAC string",
			env:      map[string]string{"GOOGLE_APPLICATION_CREDENTIALS": `{"type":"service_account"`},
			readFile: emptyRead,
			wantOK:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			getenv := func(k string) string { return tc.env[k] }

			// Act
			got, ok := resolveGoogleCredentialsJSON(getenv, tc.readFile)

			// Assert
			if ok != tc.wantOK {
				t.Fatalf("expected ok=%v, got ok=%v (data=%q)", tc.wantOK, ok, string(got))
			}
			if tc.wantOK && string(got) != validJSON {
				t.Fatalf("expected %q, got %q", validJSON, string(got))
			}
		})
	}
}
