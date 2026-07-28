// Lab 00 — Setup e quickstart.
//
// Este é o único lab que faz o setup à mão. Do Lab 01 em diante,
// internal/labkit encapsula as linhas de .env + gemini.NewModel para que
// cada main.go mostre só o conceito novo. Aqui o wiring É o conteúdo.
//
//	go run ./labs/00-setup console
//	go run ./labs/00-setup web webui api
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

	// 1. Credenciais. O ADK não lê .env sozinho — quem carrega é você.
	//    Aqui exigimos a variável já exportada no ambiente para deixar o
	//    contrato explícito; `make run-00` faz o `set -a; . ./.env` por você.
	apiKey := os.Getenv("GOOGLE_API_KEY")
	if apiKey == "" {
		log.Fatal("GOOGLE_API_KEY não definida.\n" +
			"  cp .env.example .env  # e preencha a chave do AI Studio\n" +
			"  make run-00           # o Makefile exporta o .env por você")
	}

	// 2. O modelo. gemini.NewModel devolve um model.LLM — a interface que o
	//    agente consome. Trocar Gemini por outro backend é trocar esta linha.
	model, err := gemini.NewModel(ctx, "gemini-flash-latest", &genai.ClientConfig{
		APIKey: apiKey,
	})
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	// 3. O agente. Um LlmAgent é: um modelo + uma instrução + (opcionalmente)
	//    tools e sub-agentes. Sem tools, ele é um chat com personalidade fixa.
	//
	//    Name  — identificador único na árvore de agentes. Não pode ser "user".
	//    Description — lida por OUTROS agentes para decidir delegação (Lab 16).
	//    Instruction — o system prompt. É um template: {chave} é resolvido
	//                  contra o session state em runtime (Lab 03).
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

	// 4. O launcher. full.NewLauncher() traz console + web (webui, REST API,
	//    A2A, pubsub, eventarc). Ele consome os args da linha de comando para
	//    decidir COMO servir o agente — o agente em si não muda.
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(a),
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
