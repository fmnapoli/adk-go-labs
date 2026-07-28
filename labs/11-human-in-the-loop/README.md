# Lab 11 — Human-in-the-loop

## Objetivo

Pausar um grafo no meio da execução para esperar uma resposta humana, com
`workflow.NewRequestInputEvent` e `session.RequestInput` — cuja `InterruptID`
correlaciona o pedido de input com a resposta que volta depois, possivelmente
num processo diferente. O lab cobre as duas formas de retomar: handoff
(um `FunctionResponse` do usuário mirando o `InterruptID`, processado como
qualquer outro turno) e re-entry (o nó é reativado e lê a resposta via
`ctx.ResumedInput(interruptID)`, sem esperar um turno de conversa novo). A
prova de durabilidade real: matar o processo com o grafo pausado, subir de
novo, retomar pelo `InterruptID` e o nó continuar exatamente de onde parou —
sem isso, HITL seria só um `select` bloqueante, não algo que sobrevive a um
restart.

Grafo deste lab: `plan → approve (HITL) → execute` — um plano de restart de
serviço (`plan`, reusando os mesmos 4 serviços/números de
[`labs/01-tools/sre.go`](../01-tools/sre.go)'s `serviceFleet`) que pausa
esperando aprovação humana (`approve`) antes de `execute` disparar o
restart. Sem LLM, sem chave — o motor de workflow não precisa de nenhum dos
dois para pausar e retomar.

## Conceitos

| Símbolo | Onde |
|---|---|
| `NewRequestInputEvent(ctx, req) *session.Event` | [`workflow/request_input.go:72`](https://github.com/google/adk-go/blob/v2.1.0/workflow/request_input.go#L72) |
| `ResumeOrRequestInput(ctx, emit, req) (any, error)` | [`workflow/request_input.go:123`](https://github.com/google/adk-go/blob/v2.1.0/workflow/request_input.go#L123) |
| `session.RequestInput` (`InterruptID`, `ResponseSchema`, `Payload`) | [`session/session.go:178`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L178) |
| `NodeConfig.RerunOnResume *bool` | [`workflow/config.go:66`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L66) |
| `Workflow.Resume(ctx, state, responses)` | [`workflow/resume.go:73`](https://github.com/google/adk-go/blob/v2.1.0/workflow/resume.go#L73) |
| `ErrInvalidResumeResponse` | [`workflow/resume.go:34`](https://github.com/google/adk-go/blob/v2.1.0/workflow/resume.go#L34) |
| `ErrNothingToResume` | [`workflow/resume.go:43`](https://github.com/google/adk-go/blob/v2.1.0/workflow/resume.go#L43) |
| `Context.ResumedInput(interruptID string) (any, bool)` | [`agent/context.go:208`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L208) |
| `Workflow.ReconstructRunState(sess, invocationID)` | [`workflow/persistence.go:80`](https://github.com/google/adk-go/blob/v2.1.0/workflow/persistence.go#L80) |
| `RunState` / `NodeState.Interrupts` / `NodeState.ResumedInputs` | [`workflow/state.go:156`](https://github.com/google/adk-go/blob/v2.1.0/workflow/state.go#L156) / [`:117`](https://github.com/google/adk-go/blob/v2.1.0/workflow/state.go#L117) / [`:150`](https://github.com/google/adk-go/blob/v2.1.0/workflow/state.go#L150) |
| `workflowAgent.run` / `.detectResume` (dispatch Run × Resume) | [`agent/workflowagent/workflow.go:96`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L96) / [`:125`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L125) |
| `resolveInvocationID` (reusa o invocation ID que pausou) | [`runner/run_node.go:370`](https://github.com/google/adk-go/blob/v2.1.0/runner/run_node.go#L370) |
| `WorkflowInputFunctionCallName` | [`workflow/request_input.go:36`](https://github.com/google/adk-go/blob/v2.1.0/workflow/request_input.go#L36) |
| console launcher: `collectPendingInterrupts` / `buildInterruptResponse` / `workflowInputResponseFromUserInput` | [`cmd/launcher/console/hitl.go:42`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/hitl.go#L42) / [`:108`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/hitl.go#L108) / [`:167`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/hitl.go#L167) |
| console launcher sempre cria sessão nova (sem retomar por ID) | [`cmd/launcher/console/console.go:94`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/console.go#L94) |
| `Approval`, `parseApproval` (fixture **deste lab**) | [`approval.go`](approval.go) |

- `ResumeOrRequestInput` (usada pelo nó `approve` deste lab) encapsula o
  padrão comum: se `ctx.ResumedInput(req.InterruptID)` tiver algo
  (re-entry), devolve direto; caso contrário, emite o `RequestInputEvent` e
  devolve `workflow.ErrNodeInterrupted`, o sentinel que o motor lê para
  pausar o nó (`NodeWaiting`) em vez de tratar como falha.
- Handoff e re-entry não são dois mecanismos separados — são duas formas de
  o motor entregar a MESMA resposta validada ao grafo depois do resume;
  `NodeConfig.RerunOnResume` é a única chave que escolhe entre elas
  (`&false` = handoff, `&true` = re-entry, `nil` = handoff hoje). Este lab
  alterna com `ADK_LAB_HITL=handoff|reentry` (default `handoff`).
- Durabilidade vem do par sessão + workflow state persistidos juntos: o
  `InterruptID` sozinho não ajuda se o `session.Service` em uso for
  `session.InMemoryService()` (Lab 03) — este lab só prova durabilidade de
  verdade rodando sobre `session/database` (SQLite).

## Teoria

### De onde vem o `InterruptID`, e por que ele existe

`InterruptID` é a chave de correlação entre "um nó pediu um input" e "uma
resposta chegou depois, talvez num turno diferente, talvez num PROCESSO
diferente". `NewRequestInputEvent`
([`request_input.go:72-114`](https://github.com/google/adk-go/blob/v2.1.0/workflow/request_input.go#L72-L114),
lido por inteiro antes deste lab) gera um UUID automaticamente se
`req.InterruptID` vier vazio — mas o godoc recomenda um prefixo legível
mais um UUID (`"approve_restart-" + uuid.NewString()`, o padrão de
[`examples/workflow/hitl_simple`](https://github.com/google/adk-go/blob/v2.1.0/examples/workflow/hitl_simple/main.go#L59-L61))
ou, quando o mesmo nó pode reativar várias vezes na MESMA corrida
(re-entry), um id estável **dentro da corrida** — `ctx.InvocationID()`, o
padrão de
[`examples/workflow/hitl_rerun`](https://github.com/google/adk-go/blob/v2.1.0/examples/workflow/hitl_rerun/main.go#L56-L61)
e o que `approveFn` (`main.go`) usa aqui:

```go
InterruptID: "approve_restart-" + ctx.InvocationID(),
```

Isso funciona nos dois modos deste lab porque `resolveInvocationID`
(`runner/run_node.go:370-383`, chamada tanto no caminho de agente comum
quanto no de `RunNode` — `runner/runner.go:285`) **reusa** o invocation ID
da corrida que pausou sempre que o turno seguinte carrega um
`FunctionResponse` cujo ID casa com um `FunctionCall` já no histórico —
então `ctx.InvocationID()` é o MESMO valor em todas as reativações de UMA
corrida, mas um valor NOVO a cada corrida fresca (evitando o problema que
o godoc de `RequestInput.InterruptID` avisa: um ID fixo reusado entre
corridas faz a Dev UI achar que a pergunta já foi respondida e não
re-perguntar).

O `InterruptID` viaja de três formas ao mesmo tempo, todas fixadas por
`NewRequestInputEvent`:

1. `Event.RequestedInput.InterruptID` — o campo dedicado que
   `Workflow.Resume` lê para casar uma resposta com o nó certo.
2. `Event.LLMResponse.Content` carrega um `FunctionCall` sintético
   (`Name: WorkflowInputFunctionCallName`, `ID: InterruptID`) — é isso que
   faz o dispatch genérico de FunctionResponse-por-ID do runtime (o mesmo
   mecanismo do `toolconfirmation`) rotear a resposta humana de volta pro
   agente de workflow certo, sem o workflow precisar de tratamento
   especial no runner.
3. `Event.LongRunningToolIDs = []string{InterruptID}` — é o que faz
   `Event.IsFinalResponse()` devolver `true` mesmo sem texto (
   `session.go:212-221`), terminando o loop do agente depois de emitir o
   pedido, e é o que `resolveInvocationID`/`findEventByFunctionCallID`
   escaneiam pra saber "este `FunctionResponse` responde a um pedido que
   pausou uma corrida".

### O que o console launcher faz com um interrupt pendente

`cmd/launcher/console/hitl.go` (lido por inteiro antes deste lab) é o
adaptador texto-puro entre esse protocolo de eventos e um humano digitando
num terminal:

- `collectPendingInterrupts` (`hitl.go:42-88`) varre os eventos do turno
  que acabou de rodar por `FunctionCall`s referenciados em
  `LongRunningToolIDs`, dedupando por ID (streaming SSE pode emitir o
  mesmo `FunctionCall` mais de uma vez em chunks parciais).
- `renderWorkflowInputPrompt`/`workflowInputResponseFromUserInput`
  (`hitl.go:132-176`) fazem o par pergunta/resposta especificamente para
  `WorkflowInputFunctionCallName`: imprimem `Message`/`Payload`/
  `ResponseSchema`, e — **achado real, testado rodando este lab** — só
  usam a linha digitada COMO O OBJETO INTEIRO se ela for JSON válido; uma
  palavra solta (`approve`) vira `{"payload": "approve"}`, uma STRING sob
  `"payload"`, não um objeto com `"decision"`. Contra
  `approvalResponseSchema` (que exige um objeto), isso falha com
  `ErrInvalidResumeResponse` (`type: approve has type "string", want
  "object"` — texto real, ver Troubleshooting). Responder a este lab pelo
  console exige digitar JSON: `{"decision":"approve"}`.
- `console.go:149-198` guarda `pendingInterrupts` numa variável **em
  memória**, local ao loop do REPL — é isso que permite ao console
  resolver pause/resume inteiramente DENTRO de um processo (nenhuma
  chamada a `Workflow.Resume` acontece "por fora"; ela é disparada pelo
  `workflowAgent.run`/`detectResume` normal, `agent/workflowagent/workflow.go:96-156`,
  quando o próximo turno chega com um `FunctionResponse`). Essa mesma
  variável em memória é exatamente o que NÃO sobrevive a matar o processo
  — daí o driver `resume <id>` deste lab (Passo a passo 6).

### Handoff × re-entry

| | Handoff (`RerunOnResume = &false`, default do motor) | Re-entry (`RerunOnResume = &true`) |
|---|---|---|
| O nó que pediu o input roda de novo no resume? | **Não.** `Workflow.Resume` marca o nó `NodeCompleted` direto (`resume.go:167-179`) | **Sim.** O nó é reativado do zero (`resume.go:155-166`, via `scheduleResumedNode`) |
| O que o nó recebe | Nada — ele nunca roda de novo nesta corrida a partir daqui | A resposta validada, via `ctx.ResumedInput(interruptID)` |
| O que o SUCESSOR recebe | A resposta validada DIRETO, como se fosse o Output do nó que pausou (`resumeOutput`, `resume.go:237-244`) | O que quer que o corpo do nó reativado devolva como Output — pode ser a resposta crua OU algo que o nó calculou a partir dela |
| Quando escolher | O nó que pausa é só um "portão" — nenhuma lógica depois do pedido, só encaminhar a resposta | O nó precisa combinar a resposta com estado que só existe dentro do seu próprio corpo (o `plan` recebido como argumento, por exemplo), ou aplicar uma validação/transformação adicional sobre a resposta antes de passar adiante |
| Risco característico | Nenhum — o nó nunca reativa, então não há "rodar de novo" para se preocupar | Repetir qualquer efeito colateral que esteja ANTES do ponto de pausa no corpo do nó (Exercício 4) |

A prova disso RODADA DE VERDADE, não só lida no código, é o Passo a passo 3
abaixo: o MESMO cenário (`auth-gateway`, aprovado, sem `reason`) produz
`Detail` diferente nos dois modos — só em re-entry o default de `Reason`
(escrito dentro de `approveFn`, `main.go`) chega a `execute`, porque só em
re-entry `approveFn` roda de novo depois do resume.

### O que `ctx.ResumedInput` devolve, exatamente

Em re-entry, `ctx.ResumedInput(interruptID)` devolve o MESMO valor que
`Workflow.Resume` já validou contra `PendingRequest.ResponseSchema`
(`resume.go:122-145`, a mesma validação que roda para handoff — a
diferença entre os dois modos está só em ONDE esse valor vai depois, não
em como ele é produzido). Como a validação passa por
`typeutil.ConvertToWithJSONSchema[any, any]`
(`internal/typeutil/convert.go:27`), o "any" de saída nunca é um struct Go
— é o resultado de `json.Unmarshal` num `any` genérico: `map[string]any`
para um objeto, `string`/`float64`/`bool`/`nil` para escalares. Por isso
`parseApproval` (`approval.go`) recebe tipicamente um `map[string]any` com
as chaves `"decision"`/`"reason"`, nunca um `Approval` já tipado — e por
isso ele decodifica via `json.Marshal`+`json.Unmarshal` em vez de um type
assertion direto.

`commonContext.ResumedInput`
([`agent/common_context.go:233-240`](https://github.com/google/adk-go/blob/v2.1.0/agent/common_context.go#L233-L240))
consulta primeiro um mapa local da ativação (`resumeInputs`) e cai para o
`InvocationContext.ResumedInput` de base (que devolve `(nil, false)`) se
não achar — é esse fallback que faz `ResumeOrRequestInput` saber
"primeira passada, ainda não tenho resposta" sem precisar de um bool
separado.

### Por que HITL durável exige `session.Service` persistente

Uma pausa é só um `NodeState{Status: NodeWaiting, Interrupts: [id]}`
guardado dentro de `RunState` — e `RunState` não é um objeto Go vivo em
memória entre turnos, ele é **reconstruído a cada turno** a partir do
histórico de eventos da sessão, por
`Workflow.ReconstructRunState(sess, invocationID)`
(`workflow/persistence.go:80`, que escaneia `sess.Events()` procurando o
evento de `RequestedInput` e qualquer `FunctionResponse` que já o tenha
respondido). Isso significa que a "memória" de qual nó está pausado, com
qual schema, esperando qual `InterruptID`, mora inteiramente no LOG DE
EVENTOS da sessão — não em nenhuma variável Go do processo que rodou o
`plan`/`approve`. Trocar `session.InMemoryService()` (Lab 03) por
`session/database` (SQLite, mesmo backend do Lab 03) não muda uma linha do
grafo — muda só onde esse log de eventos é gravado: em RAM (morre com o
processo) ou em disco (sobrevive a `kill -9`). O Passo a passo 6 prova
isso rodando os dois processos de verdade.

```mermaid
sequenceDiagram
    actor H as Humano
    participant P1 as Processo A
    participant DB as session/database (SQLite)
    participant P2 as Processo B (novo)

    H->>P1: "auth-gateway"
    P1->>P1: plan → RestartPlan
    P1->>P1: approve emite RequestInput, pausa (ErrNodeInterrupted)
    P1->>DB: AppendEvent(evento de pausa, InterruptID=X)
    P1-->>H: "Approve restart of auth-gateway? (...)"
    Note over P1: kill -9 (Passo a passo 6)

    H->>P2: resume proof-restart
    P2->>DB: Get(sessão) — carrega o histórico
    P2->>P2: findPendingInterrupt acha X (sem resposta ainda)
    P2-->>H: reimprime "Approve restart of auth-gateway? (...)"
    H->>P2: {"decision":"approve"}
    P2->>P2: ReconstructRunState + Resume(responses={X: ...})
    alt handoff (RerunOnResume=&false)
        P2->>P2: resposta validada vira Output de approve DIRETO
    else re-entry (RerunOnResume=&true)
        P2->>P2: approve reativa do zero, lê via ctx.ResumedInput(X)
    end
    P2->>P2: execute roda
    P2->>DB: AppendEvent(ExecuteResult)
    P2-->>H: "restart issued, ticket #1 (...)"
```

## Passo a passo

1. **TDD real sobre `parseApproval`.**

   Antes da implementação real, `parseApproval` (`approval.go`) foi deixada
   como stub — sempre devolvia `Approval{Decision: DecisionApprove}`,
   ignorando `raw` por completo:

   ```bash
   go test ./labs/11-human-in-the-loop/ -run 'TestParseApproval$' -v
   ```
   ```
   === RUN   TestParseApproval
   === RUN   TestParseApproval/approve_sem_motivo
   === RUN   TestParseApproval/approve_com_motivo
       approval_test.go:95: parseApproval(map[string]interface {}{"decision":"approve", "reason":"on-call confirmou o alerta"}) = {Decision:approve Reason:}, want {Decision:approve Reason:on-call confirmou o alerta}
   === RUN   TestParseApproval/reject_com_motivo
       approval_test.go:95: parseApproval(map[string]interface {}{"decision":"reject", "reason":"aguardar postmortem"}) = {Decision:approve Reason:}, want {Decision:reject Reason:aguardar postmortem}
   === RUN   TestParseApproval/Approval_já_tipado_passa_direto
       approval_test.go:95: parseApproval(main.Approval{Decision:"reject", Reason:"duplicado"}) = {Decision:approve Reason:}, want {Decision:reject Reason:duplicado}
   === RUN   TestParseApproval/ausente:_raw_nil
       approval_test.go:84: parseApproval(<nil>) = {Decision:approve Reason:}, nil; want error containing "missing response"
   === RUN   TestParseApproval/malformada:_string_solta_em_vez_de_objeto
       approval_test.go:84: parseApproval("approve") = {Decision:approve Reason:}, nil; want error containing "malformed response"
   === RUN   TestParseApproval/malformada:_array_em_vez_de_objeto
       approval_test.go:84: parseApproval([]interface {}{"approve"}) = {Decision:approve Reason:}, nil; want error containing "malformed response"
   === RUN   TestParseApproval/malformada:_número_em_vez_de_objeto
       approval_test.go:84: parseApproval(42) = {Decision:approve Reason:}, nil; want error containing "malformed response"
   === RUN   TestParseApproval/fora_do_enum:_decision_desconhecida
       approval_test.go:84: parseApproval(map[string]interface {}{"decision":"maybe"}) = {Decision:approve Reason:}, nil; want error containing "\"maybe\" is not one of"
   === RUN   TestParseApproval/fora_do_enum:_decision_vazia_(campo_ausente_do_map)
       approval_test.go:84: parseApproval(map[string]interface {}{"reason":"sem decisão"}) = {Decision:approve Reason:}, nil; want error containing "\"\" is not one of"
   --- FAIL: TestParseApproval (0.00s)
       --- PASS: TestParseApproval/approve_sem_motivo (0.00s)
       --- FAIL: TestParseApproval/approve_com_motivo (0.00s)
       --- FAIL: TestParseApproval/reject_com_motivo (0.00s)
       --- FAIL: TestParseApproval/Approval_já_tipado_passa_direto (0.00s)
       --- FAIL: TestParseApproval/ausente:_raw_nil (0.00s)
       --- FAIL: TestParseApproval/malformada:_string_solta_em_vez_de_objeto (0.00s)
       --- FAIL: TestParseApproval/malformada:_array_em_vez_de_objeto (0.00s)
       --- FAIL: TestParseApproval/malformada:_número_em_vez_de_objeto (0.00s)
       --- FAIL: TestParseApproval/fora_do_enum:_decision_desconhecida (0.00s)
       --- FAIL: TestParseApproval/fora_do_enum:_decision_vazia_(campo_ausente_do_map) (0.00s)
   FAIL
   ```

   `approve_sem_motivo` já passava por acidente (é exatamente o que o stub
   devolve). Com a implementação real — `json.Marshal`+`json.Unmarshal` em
   vez de ler o mapa na mão, mais o `switch` sobre o enum — os dez casos
   voltam a passar:

   ```bash
   go test ./labs/11-human-in-the-loop/ -run 'TestParseApproval$' -v
   ```
   ```
   --- PASS: TestParseApproval (0.00s)
       --- PASS: TestParseApproval/approve_sem_motivo (0.00s)
       --- PASS: TestParseApproval/approve_com_motivo (0.00s)
       --- PASS: TestParseApproval/reject_com_motivo (0.00s)
       --- PASS: TestParseApproval/Approval_já_tipado_passa_direto (0.00s)
       --- PASS: TestParseApproval/ausente:_raw_nil (0.00s)
       --- PASS: TestParseApproval/malformada:_string_solta_em_vez_de_objeto (0.00s)
       --- PASS: TestParseApproval/malformada:_array_em_vez_de_objeto (0.00s)
       --- PASS: TestParseApproval/malformada:_número_em_vez_de_objeto (0.00s)
       --- PASS: TestParseApproval/fora_do_enum:_decision_desconhecida (0.00s)
       --- PASS: TestParseApproval/fora_do_enum:_decision_vazia_(campo_ausente_do_map) (0.00s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/11-human-in-the-loop	0.003s
   ```

2. **`plan.go`/`main.go`: o grafo `plan → approve → execute`.**

   Ver a seção Teoria acima para o porquê de cada peça. O nó `approve`
   (`main.go:approveFn`) usa `workflow.ResumeOrRequestInput` — o MESMO
   código nos dois modos; só `NodeConfig.RerunOnResume`, escolhido por
   `ADK_LAB_HITL`, muda.

3. **Handoff × re-entry, rodados de verdade, mesmo cenário.**

   Pelo console (default `full.NewLauncher`), respondendo com JSON puro
   (ver Teoria — "console launcher" — sobre por que texto solto não
   funciona aqui):

   ```bash
   printf 'auth-gateway\n{"decision":"approve"}\n' | ADK_LAB_HITL=handoff go run ./labs/11-human-in-the-loop console
   ```
   ```
   User -> 
   Agent -> 
   Agent -> Approve restart of auth-gateway? (auth-gateway at 71.50% error rate (outage))
     Payload: {
       "service": "auth-gateway",
       "reason": "auth-gateway at 71.50% error rate (outage)"
     }
     Expected response schema: {"type":"object","properties":{"decision":{"type":"string","enum":["approve","reject"]},"reason":{"type":"string"}},"required":["decision"]}
   User -> 
   Agent -> {"decision":"approve","detail":"restart issued, ticket #1 (reason: )"}
   User -> 
   EOF detected, exiting...
   ```

   ```bash
   printf 'auth-gateway\n{"decision":"approve"}\n' | ADK_LAB_HITL=reentry go run ./labs/11-human-in-the-loop console
   ```
   ```
   User -> 
   Agent -> 
   Agent -> Approve restart of auth-gateway? (auth-gateway at 71.50% error rate (outage))
     Payload: {
       "service": "auth-gateway",
       "reason": "auth-gateway at 71.50% error rate (outage)"
     }
     Expected response schema: {"type":"object","properties":{"decision":{"type":"string","enum":["approve","reject"]},"reason":{"type":"string"}},"required":["decision"]}
   User -> 
   Agent -> {"decision":"approve","detail":"restart issued, ticket #1 (reason: no reason given (defaulted by approve node — only runs in re-entry mode))"}
   User -> 
   EOF detected, exiting...
   ```

   Mesmo input, mesmo prompt, mesma resposta — a ÚNICA diferença é o
   `reason` dentro de `detail`: vazio em handoff, preenchido pelo default
   de `approveFn` em re-entry. Prova automatizada equivalente:
   `TestGraph_Handoff_SkipsApproveNodeOnResume` e
   `TestGraph_Reentry_RerunsApproveNodeOnResume` (`approval_test.go`).

4. **`ErrInvalidResumeResponse` e `ErrNothingToResume`, reproduzidos de
   verdade.**

   ```bash
   go test ./labs/11-human-in-the-loop/ -run 'TestGraph_ErrInvalidResumeResponse|TestGraph_ErrNothingToResume' -v
   ```
   ```
   === RUN   TestGraph_ErrInvalidResumeResponse
       approval_test.go:281: texto real do erro: workflow: resume response does not match request schema: interrupt "approve_restart-e-de024dd1-0204-4634-b27a-9d3fb40953e7": validating root: validating /properties/decision: enum: maybe does not equal any of: [approve reject]
   --- PASS: TestGraph_ErrInvalidResumeResponse (0.00s)
   === RUN   TestGraph_ErrNothingToResume
       approval_test.go:316: texto real do erro: workflow: no waiting node matched the supplied responses
   --- PASS: TestGraph_ErrNothingToResume (0.00s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/11-human-in-the-loop	0.008s
   ```

   `TestGraph_ErrInvalidResumeResponse` submete `{"decision":"maybe"}` —
   fora do enum de `approvalResponseSchema` — contra o `approve` pausado;
   `TestGraph_ErrNothingToResume` resume um `InterruptID` já consumido uma
   segunda vez, com um payload válido. Os dois erros também aparecem pelo
   console de verdade (ver Exercícios 1 e 2).

5. **Exercício 4, rodado de verdade (efeito colateral não idempotente).**

   Ver [`solucao/exercicio-4-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/11-human-in-the-loop/solucao/exercicio-4-quebrado) e
   [`solucao/README.md`](solucao/README.md) para a transcrição completa —
   resumo na seção Exercícios abaixo.

6. **A prova que importa: matar o processo com o grafo pausado, subir de
   novo, retomar.**

   Nenhum launcher do ADK aceita retomar uma sessão por ID — mesmo achado
   do Lab 03 (`console.go:94`, `sessionService.Create` sem `SessionID`,
   sempre). O driver `resume <id>` deste lab (`main.go:runResume`) é o
   mecanismo real: `Get`-então-`Create` no `session.Service`, mais
   consciência de HITL (`findPendingInterrupt`, que — diferente do Lab 03
   — precisa varrer o histórico INTEIRO da sessão recarregada, não só
   confiar numa variável em memória do turno anterior, porque essa
   variável não existe mais depois de um `kill -9`).

   **Processo A** — compilado (`go build`, não `go run`, para que o PID
   observado seja o do binário de verdade, não o do wrapper `go run`),
   rodando sobre SQLite, recebe o serviço, pausa, e é morto com
   `kill -9` (confirmado morto, não um EOF gracioso):

   ```bash
   go build -o hitl11 ./labs/11-human-in-the-loop
   mkfifo fifo

   ADK_LAB_SESSION=sqlite ./hitl11 resume proof-restart <fifo >outA.log 2>&1 &
   CPID=$!
   exec 3>fifo                  # segura a ponta de escrita ABERTA
   echo "auth-gateway" >&3      # escreve sem fechar o FD
   sleep 3
   kill -0 "$CPID" && echo "A vivo, pausado no approve"
   kill -9 "$CPID"
   exec 3>&-
   ```

   **O `exec 3>fifo` não é frescura — sem ele a prova não prova nada.** Um
   FIFO entrega EOF ao leitor assim que o último escritor fecha. Se você
   fizer só `echo "auth-gateway" >fifo`, o `echo` abre, escreve e
   **fecha**; o `hitl11` vê EOF na leitura seguinte, sai do loop de
   entrada e termina normalmente com código 0 — **antes** do `sleep`
   acabar. O `kill -9` que vem depois erra o alvo ("processo
   inexistente") e você fica com uma prova que parece ter matado o
   processo e não matou. Mantendo o descritor 3 aberto no shell, o leitor
   nunca vê EOF, fica de fato bloqueado esperando a resposta humana, e o
   `kill -9` mata um processo vivo. Confira sempre com `kill -0` antes de
   matar; se ele falhar, o processo já tinha saído sozinho e o resto do
   experimento é encenação. A ordem também importa: abrir um FIFO para
   escrita **bloqueia** até existir um leitor, então o `exec 3>fifo` tem
   de vir **depois** de subir o processo A, nunca antes.

   Saída real de `outA.log` (o processo nunca chegou a ler a segunda
   linha — foi morto enquanto esperava por ela):

   ```
   sessão "proof-restart" criada (não existia)
   User -> 
   Agent -> {"service":"auth-gateway","reason":"auth-gateway at 71.50% error rate (outage)"}
   Agent -> Approve restart of auth-gateway? (auth-gateway at 71.50% error rate (outage))

   User -> 
   ```

   Confirmação de que o `kill -9` matou um processo **vivo** — o `kill -0`
   antes dele é o que separa esta prova de uma encenação:

   ```
   A (PID 2170584) VIVO, pausado no approve
   bash: linha 11: 2170584 Morto   ADK_LAB_SESSION=sqlite ./hitl11 resume proof-restart
   >>> A morto por SIGKILL, confirmado
   ```

   **Processo B** — invocação NOVA do binário (nenhum estado Go
   compartilhado com A, só o arquivo `data/hitl.db` em disco), mesmo
   `<session-id>`:

   ```bash
   printf '{"decision":"approve","reason":"confirmado apos kill -9, processo novo"}\n' \
     | ADK_LAB_SESSION=sqlite ./hitl11 resume proof-restart
   ```
   ```
   sessão "proof-restart" retomada — 3 evento(s) já gravado(s)
   Agent -> Approve restart of auth-gateway? (auth-gateway at 71.50% error rate (outage))
   User -> 
   Agent -> {"decision":"approve","detail":"restart issued, ticket #1 (reason: confirmado apos kill -9, processo novo)"}
   User -> 
   ```

   O processo B nunca viu o processo A rodar — abriu o `session.Service`
   do zero, chamou `Get` (não `Create`: "3 evento(s) já gravado(s)" prova
   que achou a sessão no disco), reconstruiu o `RunState` a partir do log
   de eventos persistido, reimprimiu o MESMO prompt de aprovação (o
   `Message` veio do `FunctionCall.Args` gravado por A), aceitou a
   resposta do operador e completou `execute` — exatamente onde A parou.
   Prova automatizada equivalente (mesmo mecanismo, sem depender de matar
   um processo de verdade em CI):
   `TestGraph_SurvivesAcrossIndependentSessionServiceInstances`
   (`approval_test.go`), que abre DUAS instâncias independentes de
   `session/database` sobre o MESMO arquivo sqlite.

## Exercícios

1. *(fácil)* **Provoque `ErrInvalidResumeResponse` de verdade.** Pelo
   console, em qualquer modo, responda ao prompt de `approve` com um JSON
   cujo `decision` não seja `"approve"` nem `"reject"`:

   ```bash
   printf 'auth-gateway\n{"decision":"maybe"}\n' | ADK_LAB_HITL=handoff go run ./labs/11-human-in-the-loop console
   ```

   Observe o `AGENT_ERROR:` — o mesmo texto de
   `TestGraph_ErrInvalidResumeResponse` (Passo a passo 4), só que chegando
   pelo caminho do console em vez de um teste. Confirme, lendo
   `resume.go:122-145`, que essa validação acontece ANTES de `approveFn`
   ou `parseApproval` verem o valor — é o `ResponseSchema` que barra, não
   o código deste lab.

2. *(fácil)* **Provoque `ErrNothingToResume`.** Depois de um resume bem
   sucedido (aprove um `auth-gateway` até `execute` completar), tente
   responder ao MESMO `InterruptID` de novo. Pelo console isso não é
   natural de disparar (depois que o turno completa, `pendingInterrupts`
   fica vazio e a próxima linha vira um turno NOVO, não um resume) — use
   `go test -run TestGraph_ErrNothingToResume -v` (Passo a passo 4) ou
   escreva um pequeno programa que chame `r.Run` duas vezes com o mesmo
   `*genai.Content` de `FunctionResponse`. Leia `resume.go:174-179`:
   handoff limpa `NodeState.Interrupts` no primeiro resume bem sucedido —
   é essa limpeza que faz a segunda tentativa não achar nenhum nó
   esperando.

3. *(o exercício central)* **Migre de handoff para re-entry, descreva a
   diferença observada.** Rode
   [`solucao/exercicio-3-reentry/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/11-human-in-the-loop/solucao/exercicio-3-reentry) — ele
   roda os DOIS modos, no mesmo processo, para o MESMO cenário (aprovado,
   sem `reason`), e imprime os dois `ExecuteResult` lado a lado:

   ```bash
   go run ./labs/11-human-in-the-loop/solucao/exercicio-3-reentry
   ```

   Antes de rodar, preveja: os dois `Detail` vão ser iguais ou diferentes?
   Por quê? (Resposta na seção Teoria — "Handoff × re-entry" — e no
   próprio output do programa.)

4. *(quebrado de propósito)* **Resume não idempotente.** Ver
   [`solucao/exercicio-4-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/11-human-in-the-loop/solucao/exercicio-4-quebrado) e
   [`solucao/README.md`](solucao/README.md) para a transcrição completa —
   resumo: um nó re-entry único junta "pedir aprovação" e "executar", mas
   o efeito colateral (`restart real-execution #N`) está ANTES do ponto de
   pausa no corpo da função. Antes de olhar a solução, responda: o que
   acontece quando esse nó é reativado no resume — o efeito colateral roda
   de novo, ou só a parte depois de `ResumeOrRequestInput`? Rode com e sem
   `FIX=1` para confirmar, e proponha a correção (a mesma que `FIX=1`
   aplica: mover o efeito colateral pra DEPOIS de confirmar a aprovação).

## Critérios de sucesso

- **(a)** `go test ./labs/11-human-in-the-loop/ -v` passa, sem rede e sem
  infra — incluindo `TestParseApproval` (10 subtestes: ausente, malformada
  ×3, fora do enum ×2, caminho feliz ×4), `TestGraph_Handoff_SkipsApproveNodeOnResume`,
  `TestGraph_Reentry_RerunsApproveNodeOnResume`,
  `TestGraph_ErrInvalidResumeResponse`, `TestGraph_ErrNothingToResume` e
  `TestGraph_SurvivesAcrossIndependentSessionServiceInstances`.
- **(b)** Você viu `TestParseApproval` falhar contra o stub ANTES da
  implementação real (Passo a passo 1 tem a transcrição vermelha completa,
  9 de 10 subtestes falhando) e passar depois (transcrição verde).
- **(c)** `go build ./...`, `go vet ./...` e `golangci-lint run ./...`
  (0 issues) passam para o módulo inteiro, não só este lab.
- **(d)** Handoff e re-entry rodaram de ponta a ponta pelo console, com o
  MESMO input, e produziram `detail` observavelmente diferente (Passo a
  passo 3) — não uma alegação, as duas transcrições completas estão
  coladas acima.
- **(e)** A prova de restart aconteceu de verdade: um processo compilado
  (não `go run`) pausou sobre SQLite, foi confirmadamente morto com
  `kill -9` (não EOF), e um processo NOVO, com `Get` (não `Create`) na
  mesma sessão, retomou e completou `execute` — as duas transcrições reais
  estão coladas no Passo a passo 6, mais o teste automatizado equivalente.
- **(f)** `ErrInvalidResumeResponse` e `ErrNothingToResume` foram
  reproduzidos rodando código de verdade (não inventados) — o texto exato
  dos dois erros está colado no Passo a passo 4.
- **(g)** O Exercício 4 foi rodado nos dois estados (quebrado e `FIX=1`) e
  você sabe apontar, sem ambiguidade, ONDE no código o efeito colateral
  precisa se mover para deixar de repetir.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `AGENT_ERROR: ... type: approve has type "string", want "object"` ao responder pelo console com uma palavra solta (ex.: `approve`) | `workflowInputResponseFromUserInput` (`hitl.go:167-176`) só usa a linha como o objeto de resposta se ela for JSON válido; texto solto vira `{"payload": "<linha>"}` — uma STRING sob `"payload"`, que não bate com `approvalResponseSchema` (exige um objeto com `"decision"`). Responda com JSON: `{"decision":"approve"}`. |
| `workflow: resume response does not match request schema: ... enum: maybe does not equal any of: [approve reject]` | `ErrInvalidResumeResponse` de propósito (Exercício 1) — `decision` fora do enum. |
| `workflow: no waiting node matched the supplied responses` | `ErrNothingToResume` de propósito (Exercício 2) — o `InterruptID` já foi consumido por um resume anterior. |
| `plan: X is healthy (...), no restart needed` | `planFn` (`main.go`) recusa restart de serviço saudável — use `checkout-api` (degraded) ou `auth-gateway` (outage) do fixture. |
| `sessão "X" criada (não existia)` no modo `resume` quando eu esperava retomar | O `<session-id>` não existe ainda nesse `ADK_LAB_SESSION` — confira se está usando o MESMO id e o MESMO backend (`ADK_LAB_SESSION=sqlite`) das duas vezes; `ADK_LAB_SESSION=memory` (o default) não sobrevive a um processo novo, por definição. |
| `BROKEN: node reactivated 2 time(s), side effect fired 2 time(s) for 1 approved restart` no Exercício 4 | Comportamento CORRETO do exercício sem `FIX=1` — é a repetição que o exercício pede para observar (ver Teoria/`solucao/README.md`). |
| `restart real-execution #1` aparece de novo depois do resume no Exercício 4 quebrado | Mesma coisa — o efeito colateral roda ANTES do ponto de pausa, então toda reativação repete. |

## Próximo lab

[Lab 12 — Hybrid search, reranking e avaliação](../12-rag-hibrido-avaliacao/README.md)
