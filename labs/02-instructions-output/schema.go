package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/genai"
)

// severities é a lista canônica. Ela aparece em dois lugares — no Enum do
// schema (o modelo lê) e na validação do parse (o Go confia mas verifica).
var severities = []string{"SEV1", "SEV2", "SEV3", "SEV4"}

// IncidentReport é o espelho Go de incidentReportSchema.
//
// Manter os dois em sincronia é manual: OutputSchema é *genai.Schema, não é
// derivado do tipo Go. (O functiontool do Lab 01 faz o contrário — infere o
// schema do tipo. A assimetria é do ADK, e o TODO em llmagent.go:304 mostra
// que os mantenedores sabem disso.)
type IncidentReport struct {
	Title          string   `json:"title"`
	Severity       string   `json:"severity"`
	Service        string   `json:"service"`
	Summary        string   `json:"summary"`
	SuspectedCause string   `json:"suspectedCause"`
	NextSteps      []string `json:"nextSteps"`
}

// incidentReportSchema descreve a saída estruturada do agente estruturador.
//
// Cada Description é lida pelo modelo — são prompt, não documentação. O Enum
// de severity é o que evita receber "P1", "Sev 2", "crítico" e ter que
// normalizar a jusante.
func incidentReportSchema() *genai.Schema {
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
				Description: "Name of the primary affected service, exactly as the user named it.",
			},
			"summary": {
				Type:        genai.TypeString,
				Description: "Two or three sentences: what broke, observed impact, and when it started.",
			},
			"suspectedCause": {
				Type:        genai.TypeString,
				Description: "Most likely cause given the evidence. Say 'unknown' rather than inventing one.",
			},
			"nextSteps": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Ordered, concrete remediation actions. Each item is a single action.",
			},
		},
		Required: []string{"title", "severity", "service", "summary", "suspectedCause", "nextSteps"},
	}
}

// parseIncidentReport converte a saída do agente em IncidentReport e valida as
// invariantes que o JSON Schema não expressa (não-vazio, array não-vazio).
//
// O ADK valida o schema antes de te entregar o texto (llm_agent_wrapper.go:205),
// mas quem consome a saída de um LLM valida de novo: o schema garante forma,
// não conteúdo.
func parseIncidentReport(raw string) (IncidentReport, error) {
	var r IncidentReport
	if err := json.Unmarshal([]byte(stripFence(raw)), &r); err != nil {
		return IncidentReport{}, fmt.Errorf("output is not valid JSON: %w", err)
	}
	if strings.TrimSpace(r.Title) == "" {
		return IncidentReport{}, fmt.Errorf("title is empty")
	}
	if !slices.Contains(severities, r.Severity) {
		return IncidentReport{}, fmt.Errorf("severity %q is not one of %v", r.Severity, severities)
	}
	if strings.TrimSpace(r.Service) == "" {
		return IncidentReport{}, fmt.Errorf("service is empty")
	}
	if len(r.NextSteps) == 0 {
		return IncidentReport{}, fmt.Errorf("nextSteps is empty: a report with no action is not actionable")
	}
	return r, nil
}

// stripFence remove a cerca de markdown que o modelo às vezes adiciona mesmo
// com ResponseMIMEType=application/json.
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if _, after, ok := strings.Cut(s, "\n"); ok {
		s = after
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
