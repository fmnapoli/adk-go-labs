# Soluções — Lab 02

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — `{investigation}` sem `?` | Diagnóstico, ver abaixo (sem diretório próprio) |
| 2 — `OutputSchema` + `Tools` no mesmo agente (quebrado de propósito) | [`exercicio-2-quebrado/main.go`](exercicio-2-quebrado/main.go) — `go run ./labs/02-instructions-output/solucao/exercicio-2-quebrado console` |
| 3 — `InputSchema` só age via tool | Diagnóstico, ver abaixo (sem diretório próprio) |
| 4 — `Mode: llmagent.ModeTask` | Diagnóstico, ver abaixo (sem diretório próprio) |

## Exercício 1 — `{investigation}` sem `?`

Trocando `"ANALYSIS:\n{investigation?}"` por `"ANALYSIS:\n{investigation}"` em
`report_structurer` e fazendo o root chamar `report_structurer` sem passar
por `investigator` antes (peça isso explicitamente: "chame report_structurer
direto, sem investigar nada"), o erro real, verificado rodando o lab, é:

```
AGENT_ERROR: failed to append instructions: failed to inject session state into instruction: state key does not exist
```

**Não** é "Context variable not found: investigation" — esse texto não
existe em lugar nenhum do código do ADK v2.1.0. A cadeia real de wrapping é:

- `instructionsRequestProcessor` chama `appendInstructions`
  (`internal/llminternal/instruction_processor.go:72`) e embrulha o erro dela
  com `"failed to append instructions: %w"`
  (`instruction_processor.go:63`);
- `appendInstructions` chama `InjectSessionState`
  (`instruction_processor.go:87`), que embrulha com `"failed to inject
  session state into instruction: %w"` (`instruction_processor.go:89`);
- `InjectSessionState` → `replaceMatch` (`instruction_processor.go:121`) chama
  `ctx.Session().State().Get(varName)` (`instruction_processor.go:150`), que
  devolve `session.ErrStateKeyNotExist` — cujo texto (`session/session.go:272`)
  é literalmente `"state key does not exist"`.

A camada é a de **construção do request** (`instructionsRequestProcessor`),
antes de qualquer chamada ao modelo — o erro acontece mesmo sem gastar uma
chamada de API, porque o ADK resolve o template antes de montar o
`LLMRequest`.

Adicionando `{naoexiste?}` em qualquer lugar da instrução, o comportamento é
diferente: como há `?`, `replaceMatch` devolve string vazia em vez de
propagar o erro (`instruction_processor.go:152-154`) — o agente roda
normalmente, só que com um buraco silencioso onde `{naoexiste?}` estava.

## Exercício 3 — `InputSchema` só tem efeito quando o agente é usado como tool

Adicionar `InputSchema` a `report_structurer`:

```go
InputSchema: &genai.Schema{
	Type: genai.TypeObject,
	Properties: map[string]*genai.Schema{
		"analysis": {Type: genai.TypeString, Description: "Free-form incident analysis to convert to JSON."},
	},
	Required: []string{"analysis"},
},
```

e removê-lo de `SubAgents`, expondo-o em vez disso via:

```go
root, err := llmagent.New(llmagent.Config{
	Name:      "incident_reporter",
	Model:     model,
	SubAgents: []agent.Agent{investigator},
	Tools:     []tool.Tool{agenttool.New(structurer, nil)},
	// ...
})
```

O que muda de verdade, e por quê: `agenttool.New` chama
`workflowinternal.MakeFunctionDeclaration(t.agent)`
(`tool/agenttool/agent_tool.go:87`), que olha o `InputSchema` do agente
(`getInputSchema`, `internal/workflowinternal/single_turn_tool.go:99-108`) e
usa **esse** schema como os parâmetros da function declaration. Sem
`InputSchema`, o default é `{request: string}` — foi exatamente esse default
que o `report_structurer` original usava (é por isso que, no lab principal,
rodando com um `BeforeModelCallback` de log, a tool `report_structurer`
aparecia com um parâmetro `request` string).

A prova empírica: sem `InputSchema`, a tool exposta ao root pede
`request: string`; com `InputSchema` de `{analysis: string}`, a tool passa a
pedir `analysis: string` — inspecione `Declaration().Parameters` de qualquer
uma das duas formas (ou rode com o `BeforeModelCallback` de log do exercício
2 e observe os `Tools` que chegam no request do root). O ADK Go **não** lê
`InputSchema` em nenhum outro lugar: é usado apenas por
`agenttool.agentTool.Declaration`/`.Run` e por
`workflowinternal.SingleTurnTool`/`TaskAgentTool` (que é exatamente o
mecanismo que já instala `report_structurer` como tool automaticamente
quando `Mode: ModeSingleTurn`, sem precisar de `agenttool.New` — ver a seção
Teoria do lab principal). `InputSchema` nunca influencia o `LLMRequest` que o
próprio agente manda ao modelo — só a declaração da tool que o *chamador*
vê.

## Exercício 4 — `Mode: llmagent.ModeTask`

Trocando `Mode: llmagent.ModeSingleTurn` por `Mode: llmagent.ModeTask` em
`report_structurer` e rodando o lab (duas mensagens, como de costume — ver
Troubleshooting do lab principal), o relatório continua saindo certo do
ponto de vista do usuário no console, mas o mecanismo por baixo é outro:

- `needOutputSchemaProcessor` retorna `false` para `Mode: ModeTask`
  (`internal/llminternal/outputschema_processor.go:102-107`) — não pelo motivo
  de sempre (não ter tools), mas porque agentes de task já têm seu próprio
  mecanismo de saída estruturada.
- `basicRequestProcessor` pula o `ResponseSchema` inteiramente para
  `Mode == ModeTask` (`internal/llminternal/basic_processor.go:53`, condição
  `state.Mode != ModeTask && ...`).
- Em vez disso, `NewFinishTaskTool` (`internal/workflowinternal/finish_task_tool.go:57-58`)
  usa o `OutputSchema` do agente como o schema de parâmetros da tool
  `finish_task` que o ADK instala automaticamente. Como `IncidentReport` já é
  um schema `OBJECT`, não há wrapping (`isObjectSchema`,
  `finish_task_tool.go:109-114`): os campos do relatório viram, um a um, os
  argumentos da function call `finish_task`.
- `runTask` (`agent/llmagent/llm_agent_wrapper.go:601-635`) intercepta a
  `FunctionCall` para `finish_task`, espera a `FunctionResponse` de sucesso, e
  promove os argumentos da chamada (`pendingFCArgs`, um `map[string]any`)
  direto para `ev.Output` do evento — não para `ev.Content.Parts[].Text`.

**Onde a saída aparece agora:** não como texto JSON na resposta do agente,
mas como o `Output` (um `map[string]any`) do evento correspondente à
`FunctionResponse` de `finish_task`, e como o resultado de tool que o
`incident_reporter` (root) recebe ao chamar `report_structurer` como task
tool. O console só mostra JSON porque, depois de receber esse resultado de
tool, o **root** gera sua própria resposta de texto repetindo os dados (a
`Instruction` do root pede pra apresentar o JSON "verbatim" — o modelo
reformata, não copia byte a byte).

**`parseIncidentReport` ainda funciona sem modificação?** Não diretamente.
`parseIncidentReport` espera uma `string` (o texto bruto de uma resposta de
modelo). Com `ModeTask`, o valor que a estrutura interna do ADK carrega é um
`map[string]any`, não uma string JSON — para usá-lo com `parseIncidentReport`
seria preciso primeiro `json.Marshal` esse mapa (ou o `FunctionCall.Args` /
`ev.Output`) e só então passar a string resultante pro parser. O schema
continua sendo o mesmo contrato (`incidentReportSchema()` não muda), mas o
formato em que ele chega até o seu código muda de "string JSON" para
"estrutura Go já desserializada" — e é justamente esse tipo de detalhe que
`Mode` decide, não `OutputSchema` sozinho.
