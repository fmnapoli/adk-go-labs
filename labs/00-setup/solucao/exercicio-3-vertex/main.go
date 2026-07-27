// Solução do Exercício 3 do Lab 00 — mesmo agente servido via Vertex AI.
//
// Só leia depois de tentar o exercício sozinho (ver labs/00-setup/solucao/README.md).
// Único ponto que muda em relação a labs/00-setup/main.go: a escolha do
// *genai.ClientConfig passa a depender de GOOGLE_GENAI_USE_VERTEXAI. O resto
// do arquivo é a mesma configuração, duplicada de propósito para que este
// programa rode isolado (go run desta pasta).
//
//	export GOOGLE_GENAI_USE_VERTEXAI=true
//	export GOOGLE_CLOUD_PROJECT=seu-projeto
//	export GOOGLE_CLOUD_LOCATION=us-central1
//	gcloud auth application-default login
//	go run ./labs/00-setup/solucao/exercicio-3-vertex console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model/gemini"
)

func main() {
	ctx := context.Background()

	// Diferença do exercício: em vez de exigir GOOGLE_API_KEY sempre, o cfg
	// passado a gemini.NewModel depende do backend escolhido.
	var cfg *genai.ClientConfig
	if os.Getenv("GOOGLE_GENAI_USE_VERTEXAI") == "true" {
		// Nil: o genai.Client lê GOOGLE_CLOUD_PROJECT, GOOGLE_CLOUD_LOCATION
		// e as Application Default Credentials do ambiente sozinho.
		cfg = nil
	} else {
		cfg = &genai.ClientConfig{APIKey: os.Getenv("GOOGLE_API_KEY")}
	}

	model, err := gemini.NewModel(ctx, "gemini-flash-latest", cfg)
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	a, err := llmagent.New(llmagent.Config{
		Name:        "adk_tutor",
		Model:       model,
		Description: "Explains Google ADK for Go concepts to a senior platform engineer.",
		Instruction: "You are a concise tutor for the Google Agent Development Kit (ADK) for Go v2. " +
			"The user is a senior platform engineer fluent in Go and Kubernetes: never explain Go itself. " +
			"Answer in Brazilian Portuguese. Prefer naming the exact ADK package and symbol over prose. " +
			"If you are not sure an API exists in adk/v2, say so instead of guessing.",
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(a),
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
