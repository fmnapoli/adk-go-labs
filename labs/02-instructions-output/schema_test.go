package main

import (
	"strings"
	"testing"

	"google.golang.org/genai"
)

// O schema é a interface entre o agente e o resto do sistema. Se ele mudar
// sem querer, quem consome o JSON quebra — então ele é testado como contrato.
func TestIncidentReportSchema_Contract(t *testing.T) {
	s := incidentReportSchema()

	if s.Type != genai.TypeObject {
		t.Fatalf("Type = %v, want %v", s.Type, genai.TypeObject)
	}

	wantRequired := []string{"title", "severity", "service", "summary", "suspectedCause", "nextSteps"}
	if len(s.Required) != len(wantRequired) {
		t.Errorf("Required = %v, want %v", s.Required, wantRequired)
	}
	for _, name := range wantRequired {
		if _, ok := s.Properties[name]; !ok {
			t.Errorf("Properties[%q] ausente", name)
		}
	}

	// severity é enum: sem isso o modelo devolve "Sev1", "P1", "critical",
	// "CRÍTICO"... e o consumidor a jusante precisa normalizar.
	sev := s.Properties["severity"]
	if sev == nil || len(sev.Enum) == 0 {
		t.Fatal("severity deve declarar Enum")
	}
	wantSeverities := map[string]bool{"SEV1": true, "SEV2": true, "SEV3": true, "SEV4": true}
	for _, v := range sev.Enum {
		if !wantSeverities[v] {
			t.Errorf("severity.Enum contém %q inesperado", v)
		}
	}

	// nextSteps é array de string: o consumidor itera, não faz split de texto.
	// *genai.Schema não tem métodos Get* — os campos são acessados direto,
	// então a checagem de nil vem antes de tocar em .Type.
	steps := s.Properties["nextSteps"]
	if steps == nil {
		t.Fatal("Properties[\"nextSteps\"] ausente")
	}
	if steps.Type != genai.TypeArray {
		t.Fatalf("nextSteps.Type = %v, want %v", steps.Type, genai.TypeArray)
	}
	if steps.Items == nil || steps.Items.Type != genai.TypeString {
		t.Error("nextSteps.Items deve ser string")
	}

	// Toda propriedade precisa de Description: é o que o modelo lê.
	for name, p := range s.Properties {
		if strings.TrimSpace(p.Description) == "" {
			t.Errorf("Properties[%q].Description vazia — o modelo não tem como saber o que preencher", name)
		}
	}
}

func TestParseIncidentReport(t *testing.T) {
	valid := `{
	  "title": "Latência elevada no checkout-api",
	  "severity": "SEV2",
	  "service": "checkout-api",
	  "summary": "p99 subiu de 200ms para 3s após o deploy v2.14.0.",
	  "suspectedCause": "Índice ausente na query de carrinho introduzida no deploy.",
	  "nextSteps": ["Rollback do v2.14.0", "Criar índice em cart(user_id)"]
	}`

	got, err := parseIncidentReport(valid)
	if err != nil {
		t.Fatalf("parseIncidentReport(valid) = erro %v", err)
	}
	if got.Severity != "SEV2" {
		t.Errorf("Severity = %q, want SEV2", got.Severity)
	}
	if len(got.NextSteps) != 2 {
		t.Errorf("len(NextSteps) = %d, want 2", len(got.NextSteps))
	}
}

func TestParseIncidentReport_Rejects(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{"json inválido", `{"title": `},
		{"severity fora do enum", `{"title":"t","severity":"P1","service":"s","summary":"x","suspectedCause":"y","nextSteps":["a"]}`},
		{"title vazio", `{"title":"","severity":"SEV1","service":"s","summary":"x","suspectedCause":"y","nextSteps":["a"]}`},
		{"nextSteps vazio", `{"title":"t","severity":"SEV1","service":"s","summary":"x","suspectedCause":"y","nextSteps":[]}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseIncidentReport(tc.raw); err == nil {
				t.Errorf("parseIncidentReport(%s) = nil erro, want erro", tc.name)
			}
		})
	}
}

// O modelo às vezes embrulha o JSON em cerca de markdown, mesmo com
// ResponseMIMEType=application/json. O parser tem que aguentar.
func TestParseIncidentReport_StripsMarkdownFence(t *testing.T) {
	fenced := "```json\n" + `{"title":"t","severity":"SEV3","service":"s","summary":"x","suspectedCause":"y","nextSteps":["a"]}` + "\n```"
	got, err := parseIncidentReport(fenced)
	if err != nil {
		t.Fatalf("parseIncidentReport(cercado) = erro %v", err)
	}
	if got.Severity != "SEV3" {
		t.Errorf("Severity = %q, want SEV3", got.Severity)
	}
}
