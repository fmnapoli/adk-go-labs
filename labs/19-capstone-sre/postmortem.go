package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/genai"
)

// severities is Lab 02's canonical list (labs/02-instructions-output/schema.go:14),
// reused verbatim — the documentador's OutputSchema needs the same Enum
// discipline for the same reason: normalizing "P1"/"Sev 2"/"crítico" is a
// problem worth solving once, not once per lab.
var severities = []string{"SEV1", "SEV2", "SEV3", "SEV4"}

// Outcome values Postmortem.ActionOutcome takes — set by closeLoopNode
// (main.go) from IncidentState, not by the documentador LLM itself: the
// pipeline already KNOWS what happened to the action (executed, vetoed,
// rejected, or never proposed because the evidence never became
// sufficient) — asking the model to reconstruct that from prose would be
// asking it to re-derive a fact this Go code already has.
const (
	OutcomeExecuted             = "executed"
	OutcomeRejected             = "rejected"
	OutcomeVetoed               = "vetoed"
	OutcomeInsufficientEvidence = "insufficient_evidence"
)

// Postmortem is the documentador's structured output (Lab 02's
// OutputSchema pattern) — the mirror Go type of postmortemSchema below.
// Keeping the two in sync is manual, same caveat Lab 02's IncidentReport
// documents (OutputSchema is *genai.Schema, not derived from a Go type).
type Postmortem struct {
	Title         string   `json:"title"`
	Severity      string   `json:"severity"`
	Service       string   `json:"service"`
	Summary       string   `json:"summary"`
	RootCause     string   `json:"rootCause"`
	NextSteps     []string `json:"nextSteps"`
	Action        string   `json:"-"` // filled from IncidentState, not the LLM
	ActionOutcome string   `json:"-"` // filled from IncidentState, not the LLM
	Detail        string   `json:"-"` // IncidentState.ExecutionDetail, filled from IncidentState, not the LLM
}

// postmortemSchema constrains the documentador's reply. Action/ActionOutcome
// are deliberately NOT part of this schema — see Postmortem's field
// comments.
func postmortemSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"title": {
				Type:        genai.TypeString,
				Description: "One-line incident title, imperative and specific. Max 80 chars.",
			},
			"severity": {
				Type:        genai.TypeString,
				Enum:        slices.Clone(severities),
				Description: "SEV1 = full outage of a critical path; SEV2 = severe degradation; SEV3 = partial or contained impact; SEV4 = cosmetic or internal only.",
			},
			"service": {
				Type:        genai.TypeString,
				Description: "Name of the primary affected service.",
			},
			"summary": {
				Type:        genai.TypeString,
				Description: "Two or three sentences: what broke, observed impact, and when it started, based ONLY on the investigation findings and runbook evidence provided.",
			},
			"rootCause": {
				Type:        genai.TypeString,
				Description: "Most likely cause given the evidence. Say 'unknown' rather than inventing one.",
			},
			"nextSteps": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Ordered, concrete follow-up actions beyond the immediate remediation already taken.",
			},
		},
		Required: []string{"title", "severity", "service", "summary", "rootCause", "nextSteps"},
	}
}

// parsePostmortem converts the documentador AgentNode's raw output
// (map[string]any, per OutputSchema — same verified mechanism as Lab
// 08/13's parseClassifierOutput/parseGradeOutput) into a Postmortem,
// validating what the schema's Enum/Required cannot express on its own.
func parsePostmortem(in any) (Postmortem, error) {
	var p Postmortem
	switch v := in.(type) {
	case map[string]any:
		b, err := json.Marshal(v)
		if err != nil {
			return Postmortem{}, fmt.Errorf("parsePostmortem: re-marshal map: %w", err)
		}
		if err := json.Unmarshal(b, &p); err != nil {
			return Postmortem{}, fmt.Errorf("parsePostmortem: %w", err)
		}
	case string:
		if err := json.Unmarshal([]byte(strings.TrimSpace(v)), &p); err != nil {
			return Postmortem{}, fmt.Errorf("parsePostmortem: output is not valid JSON: %w", err)
		}
	default:
		return Postmortem{}, fmt.Errorf("parsePostmortem: unexpected output type %T", in)
	}

	if strings.TrimSpace(p.Title) == "" {
		return Postmortem{}, fmt.Errorf("parsePostmortem: title is empty")
	}
	if !slices.Contains(severities, p.Severity) {
		return Postmortem{}, fmt.Errorf("parsePostmortem: severity %q is not one of %v", p.Severity, severities)
	}
	if strings.TrimSpace(p.Service) == "" {
		return Postmortem{}, fmt.Errorf("parsePostmortem: service is empty")
	}
	return p, nil
}

// renderPostmortem is the plain-text form written to the console, to
// memory (Lab 04) and, chunked, to Qdrant (Lab 05/12) — one canonical
// rendering so all three destinations agree on what "the postmortem" says.
func renderPostmortem(p Postmortem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Postmortem: %s\n", p.Title)
	fmt.Fprintf(&b, "Severity: %s\n", p.Severity)
	fmt.Fprintf(&b, "Service: %s\n", p.Service)
	fmt.Fprintf(&b, "\nSummary\n%s\n", p.Summary)
	fmt.Fprintf(&b, "\nRoot cause\n%s\n", p.RootCause)
	fmt.Fprintf(&b, "\nAction taken\n%s (outcome: %s)\n", actionLabel(p.Action), p.ActionOutcome)
	if p.Detail != "" {
		fmt.Fprintf(&b, "%s\n", p.Detail)
	}
	if len(p.NextSteps) > 0 {
		b.WriteString("\nNext steps\n")
		for i, s := range p.NextSteps {
			fmt.Fprintf(&b, "%d. %s\n", i+1, s)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func actionLabel(action string) string {
	if strings.TrimSpace(action) == "" {
		return actionNone
	}
	return action
}
