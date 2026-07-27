// Package labkit holds the small amount of setup that every lab from 01
// onward repeats: finding and loading the repo's .env file, and building the
// Gemini model the labs talk to.
//
// It exists so each lab's main.go shows only the ADK concept it teaches.
// Lab 00 deliberately does NOT use this package — its whole point is to show
// the wiring by hand.
//
// There are no third-party dependencies here on purpose: the .env parser is
// ~40 lines and reading it is part of understanding what the labs assume
// about the environment.
package labkit

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
)

// DefaultModel is used when ADK_LAB_MODEL is not set. It matches the model
// used across the official adk-go examples.
const DefaultModel = "gemini-flash-latest"

// LoadEnv walks up from the current working directory looking for a .env file
// and loads it into the process environment.
//
// Variables already present in the environment win: an explicit
// `GOOGLE_API_KEY=... go run ./labs/01-tools console` overrides the file.
// A missing .env is not an error — the labs also run with everything exported
// from the shell.
func LoadEnv() error {
	path, err := findUp(".env")
	if err != nil {
		return nil // no .env anywhere up the tree; rely on the shell environment
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	// Read-only file: the data has already been read by the time this runs,
	// and there is nothing to flush, so a Close error here is not actionable.
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected KEY=VALUE, got %q", path, line, text)
		}
		key = strings.TrimSpace(strings.TrimPrefix(key, "export "))
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("%s:%d: setenv %s: %w", path, line, key, err)
		}
	}
	return sc.Err()
}

// Model builds the Gemini model the labs use, after loading .env.
//
// It supports both credential paths the ADK understands:
//   - GOOGLE_API_KEY set (AI Studio) — passed explicitly to the genai client;
//   - GOOGLE_GENAI_USE_VERTEXAI=1 or "true" — the genai client reads
//     GOOGLE_CLOUD_PROJECT / GOOGLE_CLOUD_LOCATION and Application Default
//     Credentials itself, so we hand it a nil config.
func Model(ctx context.Context) (model.LLM, error) {
	if err := LoadEnv(); err != nil {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	name := os.Getenv("ADK_LAB_MODEL")
	if name == "" {
		name = DefaultModel
	}

	// genai itself treats both "1" and "true" as enabling the Vertex AI
	// backend; match that here so we don't reject a value it would accept.
	useVertexAI := os.Getenv("GOOGLE_GENAI_USE_VERTEXAI")

	var cfg *genai.ClientConfig
	switch {
	case useVertexAI == "true" || useVertexAI == "1":
		cfg = nil // genai reads project/location/ADC from the environment
	case os.Getenv("GOOGLE_API_KEY") != "":
		cfg = &genai.ClientConfig{APIKey: os.Getenv("GOOGLE_API_KEY")}
	default:
		return nil, fmt.Errorf("no credentials: set GOOGLE_API_KEY in .env " +
			"(see .env.example) or export GOOGLE_GENAI_USE_VERTEXAI=true")
	}

	m, err := gemini.NewModel(ctx, name, cfg)
	if err != nil {
		return nil, fmt.Errorf("create model %q: %w", name, err)
	}
	return m, nil
}

// MustModel is Model, but fatal on error. Labs are throwaway programs; a
// missing API key should stop the process with a readable message rather than
// propagate through five call frames.
func MustModel(ctx context.Context) model.LLM {
	m, err := Model(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "labkit: %v\n", err)
		os.Exit(1)
	}
	return m
}

// RepoRoot returns the directory containing this repo's go.mod. Labs that ship
// data files (the SRE corpus in Lab 05, for example) use it so they work no
// matter which directory `go run` was invoked from.
func RepoRoot() (string, error) {
	gomod, err := findUp("go.mod")
	if err != nil {
		return "", err
	}
	return filepath.Dir(gomod), nil
}

// findUp searches for name in the working directory and each ancestor.
func findUp(name string) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		candidate := filepath.Join(dir, name)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("%s not found in %s or any parent", name, dir)
		}
		dir = parent
	}
}
