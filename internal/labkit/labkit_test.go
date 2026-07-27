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

// clearGenaiEnv unsets every variable genai's env provider reads, so a value
// exported on the host running these tests cannot make one pass for the wrong
// reason. See the comment in TestModel_VertexAI_AcceptsNumericOne.
func clearGenaiEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GOOGLE_API_KEY",
		"GEMINI_API_KEY",
		"GOOGLE_CLOUD_PROJECT",
		"GOOGLE_CLOUD_LOCATION",
		"GOOGLE_CLOUD_REGION",
		"GOOGLE_GENAI_USE_ENTERPRISE",
		"GOOGLE_GEMINI_BASE_URL",
		"GOOGLE_VERTEX_BASE_URL",
		"ADK_LAB_MODEL",
		"GOOGLE_GENAI_USE_VERTEXAI",
	} {
		clearEnv(t, key)
	}
}

// The default model name depends on the backend. Vertex AI does not publish
// the "-latest" aliases, so defaulting to DefaultModel there makes every lab
// fail with "404 ... Publisher model ... was not found" — observed for real
// against a live Vertex project before this was fixed.
//
// Model() cannot succeed in a test (no real credentials), so these assert on
// the model name echoed back in gemini.NewModel's "create model %q" wrapper.
func TestModel_DefaultModelDependsOnBackend(t *testing.T) {
	tests := []struct {
		name      string
		vertexAI  string
		labModel  string
		wantModel string
	}{
		{
			name:      "vertex ai defaults to a versioned model",
			vertexAI:  "true",
			wantModel: DefaultVertexModel,
		},
		{
			name:      "vertex ai via numeric one also defaults to versioned",
			vertexAI:  "1",
			wantModel: DefaultVertexModel,
		},
		{
			name:      "explicit ADK_LAB_MODEL wins on vertex ai",
			vertexAI:  "true",
			labModel:  "gemini-2.0-flash",
			wantModel: "gemini-2.0-flash",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir()) // no .env
			clearGenaiEnv(t)
			t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", tc.vertexAI)
			if tc.labModel != "" {
				t.Setenv("ADK_LAB_MODEL", tc.labModel)
			}

			_, err := Model(t.Context())
			if err == nil {
				t.Fatal("Model() = nil error, want error: no real Vertex AI credentials in this test")
			}
			if !strings.Contains(err.Error(), tc.wantModel) {
				t.Errorf("Model() = %v, want the error to name model %q", err, tc.wantModel)
			}
		})
	}
}

// The Gemini API keeps the "-latest" alias, which only it resolves.
func TestModel_GeminiAPIDefaultsToAlias(t *testing.T) {
	t.Chdir(t.TempDir()) // no .env
	clearGenaiEnv(t)
	t.Setenv("GOOGLE_API_KEY", "not-a-real-key-just-selects-the-branch")

	m, err := Model(t.Context())
	if err != nil {
		t.Fatalf("Model() = %v, want nil: an API key selects the Gemini API branch and gemini.NewModel does not validate the key", err)
	}
	if got := m.Name(); got != DefaultModel {
		t.Errorf("model name = %q, want %q", got, DefaultModel)
	}
}
