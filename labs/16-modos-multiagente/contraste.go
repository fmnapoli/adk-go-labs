package main

// Cenários da subcommand "contraste": o MESMO tipo de sub-agente
// (on_call_advisor, ModeChat) alcançado de duas formas — DELEGAÇÃO
// (transfer_to_agent, o mecanismo automático do Mode) e CHAMADA
// (agenttool.New, explícito, independente de Mode) — mais um terceiro
// cenário provando que agenttool.New também alcança um agente
// ModeSingleTurn sem problema nenhum (o que o Exercício 4, de propósito,
// tenta fazer via transfer_to_agent e não consegue).
//
// Cada cenário roda contra o modelo de verdade (labkit.MustModel) — não há
// nada fake aqui; o fakeModel determinístico vive só em main_test.go. Isto
// é go run, não go test: o objetivo é um transcript real para o README e o
// relatório, não uma asserção.

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/agenttool"
)

func runContraste(ctx context.Context, m model.LLM) error {
	fmt.Println("################################################################")
	fmt.Println("# Cenário 1 — DELEGAÇÃO: root_delegate --SubAgents--> on_call_advisor (ModeChat)")
	fmt.Println("################################################################")
	if err := scenarioDelegate(ctx, m); err != nil {
		return fmt.Errorf("scenario delegate: %w", err)
	}

	fmt.Println()
	fmt.Println("################################################################")
	fmt.Println("# Cenário 2 — CHAMADA: root_invoke --Tools: agenttool.New--> on_call_advisor (ModeChat)")
	fmt.Println("################################################################")
	if err := scenarioInvoke(ctx, m); err != nil {
		return fmt.Errorf("scenario invoke: %w", err)
	}

	fmt.Println()
	fmt.Println("################################################################")
	fmt.Println("# Cenário 3 — CHAMADA sobre ModeSingleTurn: root_invoke_st --Tools: agenttool.New--> report_formatter")
	fmt.Println("################################################################")
	if err := scenarioInvokeSingleTurn(ctx, m); err != nil {
		return fmt.Errorf("scenario invoke single-turn: %w", err)
	}
	return nil
}

// scenarioDelegate builds a root whose ONLY sub-agent is on_call_advisor
// (Mode left unset -> ModeChat) and sends TWO user messages on the SAME
// session. The first is expected to trigger transfer_to_agent; the second
// proves control never came back to root_delegate this session:
// runner.findAgentToRun (runner.go:706) returns the last RESPONDING
// sub-agent, so on_call_advisor — not root_delegate — answers the second
// message too, with no second transfer.
func scenarioDelegate(ctx context.Context, m model.LLM) error {
	advisor, err := buildOnCallAdvisor(m, "on_call_advisor")
	if err != nil {
		return err
	}
	root, err := llmagent.New(llmagent.Config{
		Name:      "root_delegate",
		Model:     m,
		SubAgents: []agent.Agent{advisor},
		Instruction: "You coordinate SRE operations. For any question about a service or an incident, " +
			"transfer to on_call_advisor — it is the one that talks to the user about incidents.",
	})
	if err != nil {
		return err
	}
	r, err := runner.NewInMemory("contraste_delegate", root)
	if err != nil {
		return err
	}

	fmt.Println("--- mensagem 1 ---")
	if err := runTurn(ctx, r, "u1", "s1", "checkout-api está com erro alto, o que houve?"); err != nil {
		return err
	}

	fmt.Println("--- mensagem 2 (MESMA sessão) ---")
	if err := runTurn(ctx, r, "u1", "s1", "e o payments-worker, tá ok?"); err != nil {
		return err
	}
	fmt.Println("(esperado: 'author' da mensagem 2 também é on_call_advisor — root_delegate não reaparece.)")
	return nil
}

// scenarioInvoke wraps a FRESH on_call_advisor instance in agenttool.New
// instead of listing it as a SubAgent. One user message is enough to show
// the contrast: the tool call returns a result, and root_invoke itself
// produces the final answer IN THE SAME TURN — Author on the last event is
// root_invoke, never on_call_advisor.
func scenarioInvoke(ctx context.Context, m model.LLM) error {
	advisor, err := buildOnCallAdvisor(m, "on_call_advisor")
	if err != nil {
		return err
	}
	root, err := llmagent.New(llmagent.Config{
		Name:  "root_invoke",
		Model: m,
		Tools: []tool.Tool{agenttool.New(advisor, nil)},
		Instruction: "You coordinate SRE operations. For any question about a service or an incident, " +
			"call the on_call_advisor tool with the user's request, then relay its answer.",
	})
	if err != nil {
		return err
	}
	r, err := runner.NewInMemory("contraste_invoke", root)
	if err != nil {
		return err
	}

	fmt.Println("--- mensagem única ---")
	if err := runTurn(ctx, r, "u1", "s1", "checkout-api está com erro alto, o que houve?"); err != nil {
		return err
	}
	fmt.Println("(esperado: 'author' final é root_invoke — o controle voltou dentro do MESMO turno.)")
	return nil
}

// scenarioInvokeSingleTurn wraps report_formatter (Mode: ModeSingleTurn) in
// agenttool.New. This is the direct counter-example to Exercício 4: the
// SAME kind of sub-agent that transfer_to_agent cannot reach is reached
// without any error via agenttool, because agenttool.New never looks at
// Mode at all — Declaration/Run (tool/agenttool/agent_tool.go) build the
// function signature from the agent's InputSchema/OutputSchema, full stop.
func scenarioInvokeSingleTurn(ctx context.Context, m model.LLM) error {
	formatter, err := buildReportFormatter(m)
	if err != nil {
		return err
	}
	root, err := llmagent.New(llmagent.Config{
		Name:  "root_invoke_st",
		Model: m,
		Tools: []tool.Tool{agenttool.New(formatter, nil)},
		Instruction: "You coordinate SRE operations. When asked for a structured report, call the " +
			"report_formatter tool with the service, its status and a one-line summary, then relay its JSON.",
	})
	if err != nil {
		return err
	}
	r, err := runner.NewInMemory("contraste_invoke_st", root)
	if err != nil {
		return err
	}

	fmt.Println("--- mensagem única ---")
	if err := runTurn(ctx, r, "u1", "s1",
		"gera o relatório: serviço checkout-api, status degraded, resumo 'erro alto desde 13h'"); err != nil {
		return err
	}
	fmt.Println("(esperado: funciona normalmente — agenttool não olha para Mode.)")
	return nil
}

// runTurn sends one user message and prints every event's Author, whether
// Actions.TransferToAgent fired, and any text content — enough to read,
// from the printed transcript alone, where control ended up.
func runTurn(ctx context.Context, r *runner.Runner, userID, sessionID, text string) error {
	msg := genai.NewContentFromText(text, genai.RoleUser)
	fmt.Printf("User -> %s\n", text)
	for ev, err := range r.Run(ctx, userID, sessionID, msg, agent.RunConfig{}) {
		if err != nil {
			return fmt.Errorf("run: %w", err)
		}
		printEvent(ev)
	}
	return nil
}

func printEvent(ev *session.Event) {
	if ev.Actions.TransferToAgent != "" {
		fmt.Printf("  [%s] Actions.TransferToAgent=%q\n", ev.Author, ev.Actions.TransferToAgent)
	}
	if ev.Content == nil {
		return
	}
	var texts []string
	var calls []string
	for _, p := range ev.Content.Parts {
		if p == nil {
			continue
		}
		if p.Text != "" {
			texts = append(texts, p.Text)
		}
		if p.FunctionCall != nil {
			calls = append(calls, p.FunctionCall.Name)
		}
		if p.FunctionResponse != nil {
			calls = append(calls, "<-"+p.FunctionResponse.Name)
		}
	}
	if len(calls) > 0 {
		fmt.Printf("  [%s] call: %s\n", ev.Author, strings.Join(calls, ", "))
	}
	if len(texts) > 0 {
		fmt.Printf("  [%s] %s\n", ev.Author, strings.Join(texts, " "))
	}
}
