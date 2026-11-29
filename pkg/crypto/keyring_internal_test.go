package crypto

import (
	"encoding/base64"
	"errors"
	"testing"
)

func TestResolveLocalCredentialsJSON(t *testing.T) {
	validJSON := `{"type":"service_account","project_id":"ceibuenvivir"}`
	firebaseJSON := `{"type":"service_account","project_id":"firebase-only"}`
	validB64 := base64.StdEncoding.EncodeToString([]byte(validJSON))
	firebaseB64 := base64.StdEncoding.EncodeToString([]byte(firebaseJSON))
	emptyRead := func(string) ([]byte, error) {
		return nil, errors.New("unexpected file read")
	}

	t.Run("prefers explicit GOOGLE_APPLICATION_CREDENTIALS file over base64", func(t *testing.T) {
		env := map[string]string{
			"GOOGLE_APPLICATION_CREDENTIALS":        "/var/secrets/sa.json",
			"GOOGLE_APPLICATION_CREDENTIALS_BASE64": firebaseB64,
		}
		got, ok := resolveLocalCredentialsJSON(
			func(k string) string { return env[k] },
			func(path string) ([]byte, error) {
				if path != "/var/secrets/sa.json" {
					return nil, errors.New("wrong path")
				}
				return []byte(validJSON), nil
			},
		)
		if !ok || string(got) != validJSON {
			t.Fatalf("expected file read json %q, got ok=%v data=%q", validJSON, ok, string(got))
		}
	})

	t.Run("ignores corrupted GAC and falls back to base64 then firebase JSON", func(t *testing.T) {
		env := map[string]string{
			"GOOGLE_APPLICATION_CREDENTIALS":        `{"type":"service_account"`,
			"GOOGLE_APPLICATION_CREDENTIALS_BASE64": validB64,
		}
		got, ok := resolveLocalCredentialsJSON(func(k string) string { return env[k] }, emptyRead)
		if !ok || string(got) != validJSON {
			t.Fatalf("expected base64 fallback %q, got ok=%v data=%q", validJSON, ok, string(got))
		}

		env = map[string]string{
			"FIREBASE_CREDENTIALS_BASE64": firebaseB64,
		}
		got, ok = resolveLocalCredentialsJSON(func(k string) string { return env[k] }, emptyRead)
		if !ok || string(got) != firebaseJSON {
			t.Fatalf("expected firebase base64 match, got ok=%v", ok)
		}

		env = map[string]string{
			"FIREBASE_CREDENTIALS_JSON": firebaseJSON,
		}
		got, ok = resolveLocalCredentialsJSON(func(k string) string { return env[k] }, emptyRead)
		if !ok || string(got) != firebaseJSON {
			t.Fatalf("expected firebase raw json match, got ok=%v", ok)
		}

		env = map[string]string{
			"GOOGLE_APPLICATION_CREDENTIALS": `{"type":"service_account"`,
		}
		if _, ok := resolveLocalCredentialsJSON(func(k string) string { return env[k] }, emptyRead); ok {
			t.Fatal("expected corrupted GOOGLE_APPLICATION_CREDENTIALS to be ignored")
		}
	})

	t.Run("detects Cloud Run runtime via K_SERVICE", func(t *testing.T) {
		if !isCloudRunRuntime(func(k string) string {
			if k == "K_SERVICE" {
				return "auth-testing"
			}
			return ""
		}) {
			t.Fatal("expected Cloud Run runtime detection when K_SERVICE is set")
		}
		if isCloudRunRuntime(func(string) string { return "" }) {
			t.Fatal("expected non-Cloud-Run when K_SERVICE is empty")
		}
	})
}
