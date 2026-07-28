// Exercício 3 (quebrado de propósito) — labs/14-resiliencia-reflexao/README.md.
//
// alwaysRetry é o ShouldRetry mais simples que existe: sempre true,
// independente do erro. errAlwaysUnknownService é um erro PERMANENTE — a
// mesma semântica de ErrPermanent em ../../flaky.go: o serviço pedido não
// existe, então nenhuma tentativa nova, com o MESMO input, jamais teria
// sucesso. Ligar os dois é o bug: retryConfig.ShouldRetry devolvendo true
// incondicionalmente, aplicado a um erro que retry nenhum resolve.
//
// O custo é puramente MaxAttempts × (todo o backoff completo entre elas) —
// nenhuma chance de sucesso, porque o erro nunca muda. Diferente do
// exercício quebrado do Lab 13 (LLM real, sem limite de iteração, gasta
// dinheiro), este é 100% offline e determinístico: sem LLM, sem rede, sem
// custo real além de tempo de parede — seguro rodar sem `timeout` externo.
//
//	go run ./labs/14-resiliencia-reflexao/solucao/exercicio-3-quebrado
package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/workflow"
)

// errAlwaysUnknownService duplica a semântica de ErrPermanent do lab pai
// (labs/14-resiliencia-reflexao/flaky.go) — pacotes main não são importáveis
// entre si, e a duplicação aqui é intencional (ver solucao/README.md).
var errAlwaysUnknownService = errors.New("permanent client error: service does not exist")

// alwaysRetry é o ShouldRetry quebrado: true sempre, sem olhar o erro —
// o oposto de classifyErr (../../flaky.go), que só retry em erro
// reconhecidamente transitório.
func alwaysRetry(error) bool { return true }

func main() {
	var attempts int

	failNode := workflow.NewFunctionNode("always-fails", func(_ agent.Context, service string) (string, error) {
		attempts++
		// Sempre o MESMO erro, para o MESMO input — não há blip que passe
		// sozinho, nada que uma segunda tentativa idêntica possa mudar.
		return "", fmt.Errorf("restart_service: unknown service %q: %w", service, errAlwaysUnknownService)
	}, workflow.NodeConfig{
		RetryConfig: &workflow.RetryConfig{
			MaxAttempts:   5,
			InitialDelay:  200 * time.Millisecond,
			BackoffFactor: 2.0,
			Jitter:        0, // determinístico, para o custo medido abaixo ser exato
			ShouldRetry:   alwaysRetry,
		},
	})

	edges := workflow.Chain(workflow.Start, failNode)
	w, err := workflowagent.New(workflowagent.Config{
		Name:        "broken_always_retry",
		Description: "Exercício 3: ShouldRetry sempre true aplicado a um erro permanente.",
		Edges:       edges,
	})
	if err != nil {
		panic(err)
	}

	r, err := runner.NewInMemory("lab14-exercicio3-app", w)
	if err != nil {
		panic(err)
	}

	msg := &genai.Content{Parts: []*genai.Part{{Text: "shadow-billing"}}}

	start := time.Now()
	var runErr error
	for _, err := range r.Run(context.Background(), "user", "session", msg, agent.RunConfig{}) {
		if err != nil {
			runErr = err
		}
	}
	elapsed := time.Since(start)

	fmt.Printf("attempts made: %d (MaxAttempts=5 — every single one of them, since ShouldRetry never says no)\n", attempts)
	fmt.Printf("wall-clock elapsed: %v (200ms + 400ms + 800ms + 1600ms backoff between attempts 1-5, spent for zero chance of success)\n", elapsed)
	fmt.Printf("final error: %v\n", runErr)
	fmt.Printf("was it ever going to succeed? no — errAlwaysUnknownService never changes, and neither does the input\n")
}
