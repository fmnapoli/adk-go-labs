package labkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeEnv writes content to a .env file in a fresh temp dir and chdirs the
// test process into it. t.Chdir restores the original directory afterward,
// which isolates the test from the repo's real .env.
func writeEnv(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Chdir(dir)
}

// clearEnv guarantees the variable is unset during the test AND that the
// original value comes back on cleanup. t.Setenv registers the restoration;
// the Unsetenv right after leaves LoadEnv free to load from the file.
func clearEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
}

func TestLoadEnv_ParsesKeyValue(t *testing.T) {
	writeEnv(t, "ADK_TEST_PLAIN=hello\n")
	clearEnv(t, "ADK_TEST_PLAIN")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_PLAIN"); got != "hello" {
		t.Errorf("ADK_TEST_PLAIN = %q, want %q", got, "hello")
	}
}

func TestLoadEnv_SkipsCommentsAndBlanks(t *testing.T) {
	writeEnv(t, "# comentário\n\n   \nADK_TEST_AFTER=ok\n")
	clearEnv(t, "ADK_TEST_AFTER")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_AFTER"); got != "ok" {
		t.Errorf("ADK_TEST_AFTER = %q, want %q", got, "ok")
	}
}

func TestLoadEnv_StripsQuotesAndExportPrefix(t *testing.T) {
	writeEnv(t, "export ADK_TEST_QUOTED=\"quoted value\"\n")
	clearEnv(t, "ADK_TEST_QUOTED")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_QUOTED"); got != "quoted value" {
		t.Errorf("ADK_TEST_QUOTED = %q, want %q", got, "quoted value")
	}
}

// The process environment takes precedence over the file: this allows
// `GOOGLE_API_KEY=... go run ./labs/01-tools console` to override the .env.
func TestLoadEnv_ProcessEnvWins(t *testing.T) {
	writeEnv(t, "ADK_TEST_PRECEDENCE=from_file\n")
	t.Setenv("ADK_TEST_PRECEDENCE", "from_shell")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_PRECEDENCE"); got != "from_shell" {
		t.Errorf("ADK_TEST_PRECEDENCE = %q, want %q (env must win over the file)", got, "from_shell")
	}
}

func TestLoadEnv_MissingFileIsNotAnError(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() without .env = %v, want nil", err)
	}
}

func TestLoadEnv_MalformedLineIsAnError(t *testing.T) {
	writeEnv(t, "isto nao tem sinal de igual\n")
	if err := LoadEnv(); err == nil {
		t.Fatal("LoadEnv() = nil, want error for line without '='")
	}
}

func TestModel_NoCredentials(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "")

	if _, err := Model(t.Context()); err == nil {
		t.Fatal("Model() = nil error, want error explaining missing credentials")
	}
}

// The underlying genai client treats both "1" and "true" as enabling the
// Vertex AI backend (see ClientConfig in google.golang.org/genai), so Model
// must not reject "1" before genai even gets a chance to.
//
// We can't assert success here: this test environment has no real Vertex AI
// project/location, so genai.NewClient still fails downstream. What we can
// assert is *which* failure we get, to tell "Model rejected the value
// outright" (the bug) apart from "Model accepted it and genai failed for its
// own, unrelated reasons" (the fix). Model's own credential-rejection path
// produces the literal "no credentials: ..." string. If
// GOOGLE_GENAI_USE_VERTEXAI=1 is accepted, the error instead comes from
// gemini.NewModel's "create model %q: %w" wrapper around genai's
// "project/location or API key must be set when using Vertex AI backend"
// error.
func TestModel_VertexAI_AcceptsNumericOne(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "1")
	// Vertex AI would also be satisfied by an API key or a project/location
	// pair, and genai's own env parsing falls back from GOOGLE_API_KEY to
	// GEMINI_API_KEY. These must be truly *absent*, not just set to "": for
	// GOOGLE_GENAI_USE_ENTERPRISE in particular, genai checks os.LookupEnv's
	// ok result, and a present-but-empty value still counts as "set" and
	// conflicts with GOOGLE_GENAI_USE_VERTEXAI, silently flipping the
	// backend back to Gemini API. clearEnv (unlike a bare t.Setenv) unsets
	// the variable so a value from the host running this test (this
	// machine, for instance, exports a real GEMINI_API_KEY and
	// GOOGLE_CLOUD_PROJECT for other tools) can't make this pass for the
	// wrong reason.
	for _, key := range []string{
		"GOOGLE_API_KEY",
		"GEMINI_API_KEY",
		"GOOGLE_CLOUD_PROJECT",
		"GOOGLE_CLOUD_LOCATION",
		"GOOGLE_CLOUD_REGION",
		"GOOGLE_GENAI_USE_ENTERPRISE",
		"GOOGLE_GEMINI_BASE_URL",
		"GOOGLE_VERTEX_BASE_URL",
	} {
		clearEnv(t, key)
	}

	_, err := Model(t.Context())
	if err == nil {
		t.Fatal("Model() = nil error, want error: no real Vertex AI credentials are configured in this test")
	}
	if strings.Contains(err.Error(), "no credentials:") {
		t.Fatalf("Model() = %v, want GOOGLE_GENAI_USE_VERTEXAI=1 to select the Vertex AI path like \"true\" does, not to be rejected as if no credentials were set at all", err)
	}
	if !strings.Contains(err.Error(), "create model") {
		t.Fatalf("Model() = %v, want the error to come from gemini.NewModel (the \"create model %%q\" wrapper), confirming labkit handed the Vertex AI path to genai instead of short-circuiting", err)
	}
}
