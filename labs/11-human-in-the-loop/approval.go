// approval.go — o contrato da resposta humana ao prompt "approve_restart" e
// a validação em duas camadas descrita na Teoria do README:
//
//  1. approvalResponseSchema é o JSON Schema anexado a
//     session.RequestInput.ResponseSchema. workflow.Resume valida QUALQUER
//     resposta contra ele ANTES de entregá-la ao grafo — em handoff e em
//     re-entry igualmente (resume.go:122-145, lido por inteiro antes deste
//     lab) — e devolve workflow.ErrInvalidResumeResponse se ela não bater
//     (Exercício 1).
//  2. parseApproval é uma segunda validação, em Go puro, chamada de dentro
//     do nó approve (main.go) sobre o valor que já passou pela camada 1.
//     Existe porque o schema sozinho não é o único lugar onde "resposta
//     malformada" pode aparecer — um chamador que bypassa o motor (um teste,
//     um outro runtime lendo o mesmo formato de evento) pode entregar
//     qualquer any a parseApproval diretamente, e o nó approve precisa se
//     defender de qualquer forma inesperada, não só da que o schema barra.
package main

import (
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// ApprovalDecision é o enum de duas posições que um humano pode escolher.
type ApprovalDecision string

const (
	DecisionApprove ApprovalDecision = "approve"
	DecisionReject  ApprovalDecision = "reject"
)

// Approval é a resposta humana ao prompt approve_restart: uma decisão mais
// um motivo opcional (Reason fica vazio se o humano não digitar um).
type Approval struct {
	Decision ApprovalDecision `json:"decision"`
	Reason   string           `json:"reason,omitempty"`
}

// approvalResponseSchema descreve o formato acima como JSON Schema: um
// objeto com "decision" obrigatório, restrito ao enum approve/reject, e
// "reason" opcional. jsonschema-go não infere Enum a partir de struct tags
// (só Description, ver reference/adk-go's jsonschema-go/jsonschema/infer.go),
// então este schema é escrito à mão em vez de gerado via jsonschema.For[Approval].
var approvalResponseSchema = &jsonschema.Schema{
	Type: "object",
	Properties: map[string]*jsonschema.Schema{
		"decision": {
			Type: "string",
			Enum: []any{string(DecisionApprove), string(DecisionReject)},
		},
		"reason": {Type: "string"},
	},
	Required: []string{"decision"},
}

// parseApproval valida raw — o valor que já saiu da camada 1 (schema) — e o
// converte para Approval. Rejeita três formas de resposta ruim:
//
//   - ausente: raw == nil (nenhuma resposta chegou).
//   - malformada: raw não é um objeto JSON-codificável com um campo
//     "decision" (ex.: uma string solta, um número, um array).
//   - fora do enum: "decision" está presente mas não é "approve" nem
//     "reject" (inclui string vazia).
//
// raw normalmente chega como map[string]any (a forma que
// workflow.Resume produz ao validar contra approvalResponseSchema — ver
// internal/typeutil.ConvertToWithJSONSchema[any,any], que decodifica via
// json.Unmarshal num any genérico, nunca reconstrói o struct Go original),
// mas parseApproval aceita qualquer any JSON-codificável, incluindo um
// Approval já tipado.
func parseApproval(raw any) (Approval, error) {
	if raw == nil {
		return Approval{}, fmt.Errorf("parseApproval: missing response (got nil)")
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return Approval{}, fmt.Errorf("parseApproval: response is not JSON-encodable: %w", err)
	}

	var decoded struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(b, &decoded); err != nil {
		return Approval{}, fmt.Errorf("parseApproval: malformed response %s, want an object with a %q field: %w", b, "decision", err)
	}

	switch ApprovalDecision(decoded.Decision) {
	case DecisionApprove, DecisionReject:
	default:
		return Approval{}, fmt.Errorf("parseApproval: decision %q is not one of [%s %s]", decoded.Decision, DecisionApprove, DecisionReject)
	}

	return Approval{
		Decision: ApprovalDecision(decoded.Decision),
		Reason:   decoded.Reason,
	}, nil
}
