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
// Código que trata só `[]string` passa com in-memory e falha ao trocar para
// SQLite. COMO ele falha depende de como você escreveu a asserção, e a
// diferença importa mais do que parece:
//
//   - `v.([]string)` sem o `ok` entra em panic e derruba o processo — barulhento,
//     mas fácil de achar no stack trace;
//   - com o `ok` (o que toStringSlice faz), você devolve erro. O erro vira um
//     FunctionResponse de erro para o modelo, que às vezes responde ao usuário
//     como se a escrita tivesse dado certo. O state não persistiu e ninguém
//     percebeu. É o modo de falha silencioso, e é o pior dos dois.
//
// Tratar as duas formas é o preço de ter state persistente. O exercício 2 te
// faz reproduzir o segundo caso.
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
