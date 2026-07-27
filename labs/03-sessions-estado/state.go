package main

import (
	"fmt"
	"slices"
)

// stateKeyIncidents é a chave sob a qual o agente acumula os incidentes já
// vistos na conversa. Aparece em dois lugares que precisam concordar: na tool
// que escreve, e no template {incidents_seen?} da Instruction que lê.
const stateKeyIncidents = "incidents_seen"

// RecordIncidentArgs são os parâmetros da tool record_incident.
type RecordIncidentArgs struct {
	Service  string `json:"service" jsonschema:"Name of the affected service"`
	Severity string `json:"severity" jsonschema:"Incident severity: SEV1, SEV2, SEV3 or SEV4"`
}

// RecordIncidentResult é o retorno da tool.
type RecordIncidentResult struct {
	Service   string `json:"service"`
	Severity  string `json:"severity"`
	TotalSeen int    `json:"totalSeen"`
}

// appendIncident faz o merge de um incidente na lista guardada no state.
//
// O parâmetro é `any` de propósito. O session state é map[string]any, e o tipo
// concreto do valor DEPENDE DO BACKEND:
//
//   - session.InMemoryService() guarda o []string que você escreveu e devolve
//     o mesmo []string;
//   - session/database serializa para JSON e, na volta, o mesmo valor chega
//     como []any cujos elementos são string.
//
// Código que só faz `v.([]string)` passa no lab com in-memory e quebra ao
// trocar para SQLite, com um panic de type assertion difícil de rastrear.
// Tratar as duas formas é o preço de ter state persistente.
func appendIncident(raw any, service, severity string) ([]string, error) {
	current, err := toStringSlice(raw)
	if err != nil {
		return nil, err
	}
	entry := service + "/" + severity
	if slices.Contains(current, entry) {
		return current, nil
	}
	return append(current, entry), nil
}

// toStringSlice normaliza as formas que um []string pode assumir ao voltar do
// session state.
func toStringSlice(raw any) ([]string, error) {
	switch v := raw.(type) {
	case nil:
		return nil, nil
	case []string:
		return slices.Clone(v), nil
	case []any:
		out := make([]string, 0, len(v))
		for i, item := range v {
			s, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("state[%q][%d] is %T, want string", stateKeyIncidents, i, item)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("state[%q] is %T, want []string or []any", stateKeyIncidents, raw)
	}
}
