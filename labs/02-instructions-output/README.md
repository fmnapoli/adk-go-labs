# Lab 02 — Instructions e structured output

## Objetivo

Usar `Instruction` como um template resolvido contra o session state em
runtime, declarar contratos de entrada e saída de um agente com
`*genai.Schema`, e entender empiricamente o que o ADK Go v2.1.0 realmente faz
quando `OutputSchema` e `Tools` coexistem no mesmo agente — que não é o que o
doc comment do próprio SDK diz — e por que, mesmo assim, separar investigação
de estruturação em dois agentes continua sendo o desenho certo.

## Conceitos

| Símbolo | Onde |
|---|---|
| `llmagent.Config.Instruction` (template `{chave}` / `{chave?}` / `{artifact.chave}`) | [`agent/llmagent/llmagent.go:241-257`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L241-L257) |
| `InstructionProvider` (quando o template `{}` não basta) | [`agent/llmagent/llmagent.go:258-267`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L258-L267) |
| `llmagent.Config.SubAgents` | [`agent/llmagent/llmagent.go:194`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L194) |
| `InputSchema` / `OutputSchema` | [`agent/llmagent/llmagent.go:304-311`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L304-L311) |
| `OutputKey` | [`agent/llmagent/llmagent.go:329-334`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L329-L334) |
| `Mode` / `ModeSingleTurn` | [`agent/llmagent/llmagent.go:336-360`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L336-L360) |
| Validação da saída contra `OutputSchema` | [`agent/llmagent/llm_agent_wrapper.go:205-212`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llm_agent_wrapper.go#L205-L212) |
| O caminho real do request quando há `OutputSchema` | [`internal/llminternal/basic_processor.go:46-57`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/basic_processor.go#L46-L57) e [`internal/llminternal/outputschema_processor.go:32-110`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/outputschema_processor.go#L32-L110) |

Exemplo oficial equivalente:
[`examples/multiagent/single_turn/main.go`](https://github.com/google/adk-go/blob/v2.1.0/examples/multiagent/single_turn/main.go).

## Teoria

### 1. Instruction é template

`{chave}` dentro de `Instruction` é resolvido contra o session state em
runtime (`internal/llminternal/instruction_processor.go`, `replaceMatch`).
`{chave?}` torna a resolução opcional: se a chave não existe no state, o `?`
faz o placeholder virar string vazia em silêncio. Sem o `?`, chave ausente é
erro — e o erro que você vê **não** é "context variable not found": é

```
failed to append instructions: failed to inject session state into instruction: state key does not exist
```

(a cadeia de `fmt.Errorf("failed to append instructions: %w", ...)` em
`instruction_processor.go:63`, envolvendo `session.ErrStateKeyNotExist`,
`session/session.go:272`). Se o que você quer é um `{}` literal no prompt (não
um placeholder), o template não serve — use `InstructionProvider`, que não
faz nenhuma substituição automática.

### 2. Schema é contrato, Description é prompt — e o comentário do SDK mente

`OutputSchema` faz o agente responder JSON validado contra um `*genai.Schema`.
O doc comment em `llmagent.go:309-311` diz:

> NOTE: when this is set, agent can only reply and cannot use any tools, such
> as function tools, RAGs, agent transfer, etc.

Isso **não é o que o v2.1.0 implementa**. O caminho real, verificado em
`internal/llminternal/basic_processor.go:53` e
`internal/llminternal/outputschema_processor.go:98-110` +
`internal/llminternal/googlellm/variant.go:76-105`:

| Condição | O que o ADK faz |
|---|---|
| `OutputSchema`, sem `Tools`/`Toolsets` | `ResponseSchema` nativo do provider (`req.Config.ResponseSchema` + `ResponseMIMEType=application/json`) |
| `OutputSchema` + `Tools`, **Gemini API** | Injeta uma tool sintética `set_model_response` cujos parâmetros são o próprio `OutputSchema`; o modelo usa as outras tools livremente e fecha com uma function call pra essa tool em vez de texto |
| `OutputSchema` + `Tools`, **Vertex AI** com `gemini-N.N` (N ≥ 2) | `ResponseSchema` nativo — Vertex AI com Gemini 2.0+ suporta a combinação de verdade (`CanUseOutputSchemaWithTools`) |
| `Mode = llmagent.ModeTask` | `OutputSchema` nem vira `ResponseSchema` nem vira `set_model_response`: vira o schema de parâmetros da tool `finish_task` que o ADK instala automaticamente. A saída chega como os argumentos dessa function call, não como texto |

Confirmado rodando o exercício 2 com um `BeforeModelCallback`/`AfterModelCallback`
de log (ver seção Exercícios): com `gemini-flash-latest` pela API do Gemini,
`OutputSchema` + `Tools` no mesmo agente produz exatamente `tools=[set_model_response
get_incident_timeline]` e `responseSchema=false` no request, e a resposta final do
modelo é uma `FunctionCall` para `set_model_response` — não texto.

**Pegadinha do regex de versão:** `IsGemini2OrAbove`/`CanUseOutputSchemaWithTools`
usam `^gemini-(\d+(\.\d+)?)` (`variant.go:27`) para extrair a versão do nome do
modelo. Esse regex **não casa** com o alias `gemini-flash-latest` (não há
dígito logo depois de `gemini-`), então mesmo rodando em Vertex AI com um
modelo que é, na prática, Gemini 2.x+, `IsGemini2OrAbove("gemini-flash-latest")`
dá `false` e o ADK cai no caminho do `set_model_response` de qualquer forma. O
default deste lab (`labkit.DefaultModel = "gemini-flash-latest"`) é justamente
esse alias — então, neste lab, a terceira linha da tabela só se aplica de fato
se você trocar `ADK_LAB_MODEL` para algo como `gemini-2.5-flash` **e** estiver
em Vertex AI.

### 3. Por que dois agentes

Mesmo com o workaround disponível e funcionando, um agente que investiga E
formata tem duas funções objetivo competindo no mesmo prompt: escrever uma
boa análise e preencher o schema certo. Ele é mais difícil de avaliar (o que
falhou — a análise ou o formato?), mais caro quando falha (um turno extra de
function-calling pro `set_model_response`, sempre), e força o mesmo modelo a
fazer as duas tarefas quando o formatador, sozinho, é simples o bastante para
rodar num modelo bem mais barato. O Exercício 2 te faz medir essa diferença
em vez de acreditar nela.

Uma consequência prática dessa separação, que só aparece rodando o lab:
`investigator` (Mode padrão = chat) é alcançável por `transfer_to_agent`, que
o ADK injeta automaticamente pra qualquer sub-agente "transferível" — a
mecânica completa é o Lab 16. Mas `report_structurer` (`Mode:
llmagent.ModeSingleTurn`) **não é um alvo de `transfer_to_agent`**:
`isUntransferableMode` (`internal/llminternal/agent_transfer.go:226-236`)
exclui agentes `ModeSingleTurn`/`ModeTask` da lista de transferência, e
`installTaskTools` (`agent/llmagent/llmagent.go:135-179`) os transforma em
uma tool comum instalada automaticamente no pai (`report_structurer` vira
literalmente uma function tool chamada `report_structurer` no root, via
`internal/workflowinternal/single_turn_tool.go`). Na prática, o root não
"transfere" para o estruturador — ele **chama** o estruturador como qualquer
outra tool. Isso é visível rodando com um `BeforeModelCallback` de log: o
root vê `tools=[transfer_to_agent report_structurer]` já na primeira
chamada — `report_structurer` está ali como tool desde o início, não atrás de
uma transferência.

```mermaid
flowchart TD
    U["usuário: 'checkout-api lento desde 13h'"] --> R["incident_reporter (root)"]
    R -->|transfer_to_agent| I["investigator<br/>Tools: get_incident_timeline<br/>OutputSchema: nenhum<br/>OutputKey: investigation"]
    I -->|"state['investigation'] = prosa"| R
    R -->|"tool call: report_structurer<br/>(ModeSingleTurn ⇒ NÃO é transfer_to_agent)"| S["report_structurer<br/>Mode: SingleTurn<br/>Tools: nenhuma<br/>OutputSchema: IncidentReport<br/>Instruction: '...{investigation?}'"]
    S -->|"JSON validado"| R
    R --> O["saída: IncidentReport"]

    subgraph decisao["o que o ADK faz com OutputSchema"]
        D1["sem tools → ResponseSchema nativo"]
        D2["com tools + Gemini API → tool set_model_response"]
        D3["com tools + Vertex AI gemini-N.N (N≥2) → nativo"]
        D4["ModeTask → args do finish_task"]
    end
    S -.->|"cai em"| D1
```

## Passo a passo

1. `go test ./labs/02-instructions-output/` — o schema é contrato testável.
2. Ler `schema.go` e notar que `IncidentReport` (struct Go) e
   `incidentReportSchema()` (`*genai.Schema`) são mantidos em sincronia à mão
   — e por quê (`OutputSchema` não é derivado do tipo Go; o `functiontool` do
   Lab 01 faz o inverso).
3. `make run-02` e digitar o prompt do incidente, por exemplo: `o
   checkout-api está lento desde as 13h, monte o relatório`. O
   `investigator` roda, chama a tool e devolve a análise em prosa — e o turno
   termina aí. Isso é esperado: depois de uma transferência, `investigator`
   fica sendo o agente ativo da sessão (`runner.findAgentToRun`,
   `runner/runner.go:706`), não `incident_reporter`. Mande uma segunda
   mensagem (ex.: `sim, gere o relatório JSON agora`) para ver o
   `report_structurer` ser chamado e devolver o JSON.
4. No console, observar a transferência para `investigator` (via
   `transfer_to_agent`) e depois a chamada a `report_structurer` (via tool
   call comum — seção Teoria 3 explica a diferença).
5. Copiar o JSON de saída para um teste temporário e passar por
   `parseIncidentReport` para provar o contrato.

## Exercícios

1. **(fácil)** Trocar `{investigation?}` por `{investigation}` (sem `?`) em
   `report_structurer` e fazer o root chamar `report_structurer` sem que
   `investigator` tenha rodado antes (por exemplo, pedindo isso
   explicitamente no prompt). Que erro aparece, e em que camada? Depois
   adicionar `{naoexiste?}` à instrução e confirmar que não quebra.
2. **(médio — quebrado de propósito)** Em
   `solucao/exercicio-2-quebrado/main.go` há um agente único com
   `OutputSchema` **e** `Tools`. Rode-o. Antes de ler o código, escreva sua
   previsão: erro na construção, erro da API, ou funciona? Depois adicione um
   `BeforeModelCallback`/`AfterModelCallback` (ou rode com
   `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT=true` e um coletor
   OTEL) e descubra pelo request qual dos quatro caminhos da tabela foi
   tomado. Depois responda: se funciona, por que o lab principal ainda usa
   dois agentes?
3. **(médio)** Adicionar `InputSchema` a `report_structurer` (um objeto com
   `analysis: string`) e expô-lo como tool do root com `agenttool.New` em vez
   de sub-agente. Compare: `InputSchema` só tem efeito quando o agente é
   usado como tool (ver `llmagent.go:304-306`) — comprove isso.
4. **(difícil)** Trocar o `Mode` de `report_structurer` para
   `llmagent.ModeTask` e rodar. Segundo `outputschema_processor.go:102-107`,
   o `OutputSchema` deixa de virar `ResponseSchema` e passa a ser a
   declaração de parâmetros da tool `finish_task`. Onde a saída estruturada
   aparece agora? O `parseIncidentReport` ainda funciona sobre ela sem
   modificação?

## Critérios de sucesso

- (a) `go test ./labs/02-instructions-output/` passa.
- (b) O run produz JSON que `parseIncidentReport` aceita.
- (c) Você sabe dizer, sem consultar, qual dos quatro caminhos da tabela cada
  agente do lab toma e por quê.
- (d) O exercício 2 te deu uma previsão testada, certa ou errada — e você
  sabe onde no código-fonte confirmar.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `failed to inject session state into instruction: state key does not exist` | Template sem `?` e chave ausente no state; Exercício 1. (Não é "Context variable not found" — esse texto não existe no v2.1.0.) |
| Saída com cerca ` ```json ` mesmo com `ResponseMIMEType=application/json` | Acontece; por isso `stripFence` existe em `schema.go`. |
| `severity` volta como `"P1"` em vez de um valor do enum | O `Enum` sumiu do schema, ou a `Description` do campo `severity` foi removida (o enum sozinho, sem explicar o que cada valor significa, já ajuda menos). |
| `400 ... response_schema is not supported with tools` | Você está num caminho em que o ADK não injetou o workaround — por exemplo, um modelo não-Gemini com `Tools` e `OutputSchema` juntos: `NeedsOutputSchemaProcessor` só liga o workaround para modelos Gemini (`googlellm.IsGeminiModel`), então um provider diferente que não suporte a combinação nativamente vai receber os dois e falhar. |
| O estruturador conversa em vez de devolver JSON | Falta `Mode: llmagent.ModeSingleTurn`. |
| JSON válido mas com fatos que não estavam na análise | O modelo preencheu buracos; endureça a `Instruction` ("do not add facts"). Schema garante forma, não veracidade. |
| Depois de mandar o prompt do incidente, só a análise aparece e o console volta para `User ->` sem gerar JSON | Esperado na primeira mensagem: `investigator` vira o agente ativo da sessão depois de responder. Mande uma segunda mensagem para o root voltar a decidir e chamar `report_structurer` (Passo a passo, item 3). |

## Próximo lab

[Lab 03 — Sessions e estado](../03-sessions-estado/README.md)
