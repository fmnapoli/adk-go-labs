// resume.go — the minimal "resume <session-id>" driver, restated from Lab 11
// (labs/11-human-in-the-loop/main.go) almost verbatim: no launcher in
// reference/adk-go accepts resuming an existing session by ID
// (cmd/launcher/console/console.go always creates a new one), so this is
// the only way to prove a paused HITL checkpoint survives killing the
// process and starting a new one.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

// pendingInterrupt is the only data the resume driver needs about a pending
// HITL prompt — same minimal shape as Lab 11's.
type pendingInterrupt struct {
	id      string
	message string
}

// extractPending reads a pending workflow-input interrupt out of one event
// — the same condition Event.IsFinalResponse() checks
// (request_input.go:44-50).
func extractPending(ev *session.Event) (pendingInterrupt, bool) {
	if ev == nil || len(ev.LongRunningToolIDs) == 0 || ev.Content == nil {
		return pendingInterrupt{}, false
	}
	ids := make(map[string]bool, len(ev.LongRunningToolIDs))
	for _, id := range ev.LongRunningToolIDs {
		ids[id] = true
	}
	for _, p := range ev.Content.Parts {
		fc := p.FunctionCall
		if fc == nil || fc.Name != workflow.WorkflowInputFunctionCallName || !ids[fc.ID] {
			continue
		}
		msg, _ := fc.Args["message"].(string)
		return pendingInterrupt{id: fc.ID, message: msg}, true
	}
	return pendingInterrupt{}, false
}

// collectPendingFromTurn scans only the events of ONE turn just returned by
// r.Run.
func collectPendingFromTurn(events []*session.Event) (pendingInterrupt, bool) {
	for i := len(events) - 1; i >= 0; i-- {
		if p, ok := extractPending(events[i]); ok {
			return p, true
		}
	}
	return pendingInterrupt{}, false
}

// findPendingInterrupt scans a freshly-loaded session's WHOLE event history
// (session.Service.Get, in a brand new process) for the most recent
// interrupt that has no matching FunctionResponse yet — needed because,
// after killing and restarting the process, there is no "last turn" left in
// memory, only the persisted event log.
func findPendingInterrupt(events session.Events) (pendingInterrupt, bool) {
	answered := map[string]bool{}
	for i := 0; i < events.Len(); i++ {
		ev := events.At(i)
		if ev.Content == nil {
			continue
		}
		for _, p := range ev.Content.Parts {
			if p.FunctionResponse != nil {
				answered[p.FunctionResponse.ID] = true
			}
		}
	}
	for i := events.Len() - 1; i >= 0; i-- {
		if p, ok := extractPending(events.At(i)); ok && !answered[p.id] {
			return p, true
		}
	}
	return pendingInterrupt{}, false
}

// approvalResponseFromLine builds a FunctionResponse's Response from one
// line typed by the operator: JSON first (the whole object, e.g.
// `{"decision":"reject","reason":"aguardar"}`), else "decision
// [reason...]" (e.g. "approve" or "reject aguardar postmortem").
func approvalResponseFromLine(line string) map[string]any {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(line), &parsed); err == nil {
		return parsed
	}
	parts := strings.SplitN(line, " ", 2)
	resp := map[string]any{"decision": parts[0]}
	if len(parts) == 2 {
		resp["reason"] = parts[1]
	}
	return resp
}

func renderOutput(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	if b, err := json.Marshal(v); err == nil {
		return string(b)
	}
	return fmt.Sprint(v)
}

// readResumeLoop reads stdin lines, converting each to either a plain user
// message (no pending interrupt) or a FunctionResponse targeting the
// pending InterruptID, and prints the graph's replies — the terminal loop
// behind `resume <session-id>`.
func readResumeLoop(ctx context.Context, r *runner.Runner, sessionID string, pending pendingInterrupt, hasPending bool) {
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var userMsg *genai.Content
		if hasPending {
			userMsg = &genai.Content{
				Role: string(genai.RoleUser),
				Parts: []*genai.Part{{
					FunctionResponse: &genai.FunctionResponse{
						ID:       pending.id,
						Name:     workflow.WorkflowInputFunctionCallName,
						Response: approvalResponseFromLine(line),
					},
				}},
			}
		} else {
			userMsg = genai.NewContentFromText(line, genai.RoleUser)
		}

		fmt.Print("\nAgent -> ")
		var turnEvents []*session.Event
		var finalOutput any
		for event, err := range r.Run(ctx, resumeUserID, sessionID, userMsg, agent.RunConfig{}) {
			if err != nil {
				fmt.Printf("\nAGENT_ERROR: %v\n", err)
				continue
			}
			turnEvents = append(turnEvents, event)
			if event.Output != nil {
				finalOutput = event.Output
			}
		}
		if finalOutput != nil {
			fmt.Print(renderOutput(finalOutput))
		}

		pending, hasPending = collectPendingFromTurn(turnEvents)
		if hasPending {
			fmt.Printf("\nAgent -> %s\n", pending.message)
		}
		fmt.Print("\nUser -> ")
	}
	fmt.Println()
}
