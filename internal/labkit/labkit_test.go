package labkit

import (
	"os"
	"path/filepath"
	"testing"
)

// chdir move o processo para dir durante o teste. t.Chdir restaura no fim.
func writeEnv(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Chdir(dir)
}

// clearEnv garante que a variável não está setada durante o teste E que o
// valor original volta no cleanup. t.Setenv registra a restauração; o
// Unsetenv logo em seguida deixa LoadEnv livre para carregar do arquivo.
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

// O ambiente do processo tem precedência sobre o arquivo: permite
// `GOOGLE_API_KEY=... go run ./labs/01-tools console` sobrescrever o .env.
func TestLoadEnv_ProcessEnvWins(t *testing.T) {
	writeEnv(t, "ADK_TEST_PRECEDENCE=from_file\n")
	t.Setenv("ADK_TEST_PRECEDENCE", "from_shell")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_PRECEDENCE"); got != "from_shell" {
		t.Errorf("ADK_TEST_PRECEDENCE = %q, want %q (env deve vencer o arquivo)", got, "from_shell")
	}
}

func TestLoadEnv_MissingFileIsNotAnError(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() sem .env = %v, want nil", err)
	}
}

func TestLoadEnv_MalformedLineIsAnError(t *testing.T) {
	writeEnv(t, "isto nao tem sinal de igual\n")
	if err := LoadEnv(); err == nil {
		t.Fatal("LoadEnv() = nil, want erro para linha sem '='")
	}
}

func TestModel_NoCredentials(t *testing.T) {
	t.Chdir(t.TempDir()) // sem .env
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "")

	if _, err := Model(t.Context()); err == nil {
		t.Fatal("Model() = nil erro, want erro explicando credenciais ausentes")
	}
}
