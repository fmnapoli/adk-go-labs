// Solução do Exercício 1 do Lab 00 — persona que recusa perguntas fora de escopo.
//
// Só leia depois de tentar o exercício sozinho (ver labs/00-setup/solucao/README.md).
// Único ponto que muda em relação a labs/00-setup/main.go: a Instruction do
// agente ganha uma frase de recusa explícita para qualquer assunto que não
// seja ADK for Go. O resto do arquivo é a mesma configuração, duplicada de
// propósito para que este programa rode isolado (go run desta pasta).
//
//	go run ./labs/00-setup/solucao/exercicio-1-persona console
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

	apiKey := os.Getenv("GOOGLE_API_KEY")
	if apiKey == "" {
		log.Fatal("GOOGLE_API_KEY não definida.\n" +
			"  cp .env.example .env  # e preencha a chave do AI Studio\n" +
			"  make run-00           # o Makefile exporta o .env por você")
	}

	model, err := gemini.NewModel(ctx, "gemini-flash-latest", &genai.ClientConfig{
		APIKey: apiKey,
	})
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	// Diferença do exercício: a Instruction agora inclui uma ordem explícita
	// de recusa. Nada mais no wiring muda — a instrução é o único controle
	// de comportamento disponível aqui, sem tools nem callbacks.
	a, err := llmagent.New(llmagent.Config{
		Name:        "adk_tutor",
		Model:       model,
		Description: "Explains Google ADK for Go concepts to a senior platform engineer.",
		Instruction: "You are a concise tutor for the Google Agent Development Kit (ADK) for Go v2. " +
			"The user is a senior platform engineer fluent in Go and Kubernetes: never explain Go itself. " +
			"Answer in Brazilian Portuguese. Prefer naming the exact ADK package and symbol over prose. " +
			"If you are not sure an API exists in adk/v2, say so instead of guessing. " +
			"You MUST refuse to answer any question that is not about the Google ADK for Go. " +
			"If asked about anything else, reply only: " +
			"\"Isso foge do escopo deste tutor: só respondo sobre o ADK for Go.\"",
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
