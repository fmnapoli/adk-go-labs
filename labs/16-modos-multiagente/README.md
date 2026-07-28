# Lab 16 — Modos de agente e multi-agente

## Objetivo

Distinguir os três modos de `LlmAgent` — `llmagent.ModeChat` (sub-agente
alcançável via `transfer_to_agent`, o default), `llmagent.ModeTask` (chat
com o usuário até completar uma tarefa, terminando com uma tool
`finish_task`) e `llmagent.ModeSingleTurn` (completa sem conversar, usado
pelos classificadores do Lab 08) — e montar um coordenador com um
sub-agente em cada modo. Observar, sem chamar diretamente, o mecanismo que
o próprio `llmagent` usa para instalar automaticamente as tools de
delegação: `finish_task` para o agente em si quando está em `ModeTask`, e
uma tool de despacho para cada sub-agente que estiver em `ModeTask` ou
`ModeSingleTurn`. Contrastar isso com compor agentes explicitamente via
`agenttool.New`, que expõe qualquer `agent.Agent` como uma tool comum sem
depender do mecanismo de modos — e provar, rodando os dois lado a lado, a
diferença central: **delegação** (`transfer_to_agent`) move o controle da
sessão para o sub-agente e não o traz de volta neste turno; **chamada**
(`agenttool.New`) sempre devolve o controle a quem chamou, qualquer que
seja o `Mode` do agente chamado.

## Conceitos

| Símbolo | Onde |
|---|---|
| `llmagent.Mode`, `ModeUnset`/`ModeChat`/`ModeTask`/`ModeSingleTurn` | [`llmagent.go:336-360`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L336-L360) |
| `installTaskTools` (instala `finish_task` e as tools de despacho automaticamente) | [`llmagent.go:135-179`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L135-L179) |
| `agenttool.New(agent agent.Agent, cfg *Config)` | [`agent_tool.go:55`](https://github.com/google/adk-go/blob/v2.1.0/tool/agenttool/agent_tool.go#L55) |
| `isUntransferableMode` (exclui `ModeTask`/`ModeSingleTurn` de `transfer_to_agent`) | [`agent_transfer.go:226-236`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/agent_transfer.go#L226-L236) |
| `transferTargets` (constrói a lista de alvos válidos — usada tanto para o enum quanto para resolver a transferência de fato) | [`agent_transfer.go:185-221`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/agent_transfer.go#L185-L221) |
| `(*Flow).agentToRun` (RE-executa `transferTargets` depois que o modelo já chamou `transfer_to_agent`) | [`base_flow.go:944-956`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/base_flow.go#L944-L956) |
| `basicRequestProcessor` — `OutputSchema` pulado inteiro para `ModeTask` | [`basic_processor.go:53`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/basic_processor.go#L53) |
| `needOutputSchemaProcessor` — mesmo pulo, do lado do workaround `set_model_response` | [`outputschema_processor.go:98-109`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/outputschema_processor.go#L98-L109) |
| `ContentsRequestProcessor` — histórico completo vs. só o turno atual | [`contents_processor.go:57-58`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/contents_processor.go#L57-L58) |
| `identityRequestProcessor` — instrução de identidade, pulada só para `ModeSingleTurn` | [`identity_request_processor.go:29-37`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/identity_request_processor.go#L29-L37) |
| `NewFinishTaskTool` — `OutputSchema` vira os parâmetros de `finish_task` | [`finish_task_tool.go:45-92`](https://github.com/google/adk-go/blob/v2.1.0/internal/workflowinternal/finish_task_tool.go#L45-L92) |
| `NewSingleTurnTool` / `NewTaskAgentTool` (mecanismo interno por trás de `installTaskTools`) | [`single_turn_tool.go:36`](https://github.com/google/adk-go/blob/v2.1.0/internal/workflowinternal/single_turn_tool.go#L36) / [`task_agent_tool.go:36`](https://github.com/google/adk-go/blob/v2.1.0/internal/workflowinternal/task_agent_tool.go#L36) |
| `Runner.findAgentToRun` (por que o sub-agente que respondeu por último continua ativo) | [`runner.go:706`](https://github.com/google/adk-go/blob/v2.1.0/runner/runner.go#L706) |
| root `LlmAgent` sem `Mode` explícito vira `ModeChat` à força | [`runner.go:210-218`](https://github.com/google/adk-go/blob/v2.1.0/runner/runner.go#L210-L218) |

## Teoria

### 1. A tabela completa dos três modos (mais o zero-value)

O Lab 02 já tinha estabelecido duas colunas: `ModeTask` faz o `OutputSchema`
sair pelos argumentos de `finish_task`, e nem `ModeTask` nem `ModeSingleTurn`
são alcançáveis por `transfer_to_agent` — viram tool comum via
`installTaskTools`. O que faltava era `ModeChat`, e faltava também dizer *o
que* o request de cada modo carrega além do óbvio. Lendo os cinco
`RequestProcessor`s de `internal/llminternal/` que checam `Mode` (grep por
`state.Mode` no pacote inteiro — só cinco arquivos o fazem: `basic_processor.go`,
`outputschema_processor.go`, `contents_processor.go`,
`identity_request_processor.go`, `agent_transfer.go`), a tabela fecha assim:

| Mode | Identity instruction | Histórico no request | `OutputSchema` | `transfer_to_agent` alcança? |
|---|---|---|---|---|
| `ModeChat` (= `ModeUnset`) | Presente — `"You are an agent. Your internal name is..."` | Completo (`buildContentsDefault`) | Nativo (`ResponseSchema`) sem tools; `set_model_response` sintética com tools | **SIM** — é o único modo que não está em nenhuma exclusão |
| `ModeTask` | Presente (idêntica à do Chat) | Completo (idêntico ao Chat) | **Nunca** vira `ResponseSchema`/`set_model_response` — vai pelos args de `finish_task`, auto-instalado NELE | NÃO — vira tool no pai (`NewTaskAgentTool`) |
| `ModeSingleTurn` | **Ausente** — `identityRequestProcessor` retorna cedo | **Só o turno atual** (`buildContentsCurrentTurnContextOnly`) | Igual ao Chat (nativo ou `set_model_response`) | NÃO — vira tool no pai (`NewSingleTurnTool`) |

Duas linhas merecem o código exato:

- **`identityRequestProcessor`** (`identity_request_processor.go:29-37`) só
  tem UM `if`: `if llmAgent.internal().Mode == ModeSingleTurn { return }`.
  Ou seja, a instrução de identidade ("Você é um agente. Seu nome interno
  é...") é adicionada para `ModeChat` E `ModeTask` igualmente — o único modo
  que a perde é `ModeSingleTurn`. Faz sentido lido ao lado da linha de
  histórico: um agente `ModeSingleTurn` não tem conversa nenhuma para se
  situar dentro dela, então "quem você é" também deixa de ser relevante.
- **`ContentsRequestProcessor`** (`contents_processor.go:57-58`) calcula
  `isSingleTurn := state.Mode == ModeSingleTurn` e passa isso para
  `buildContentsDefault`/`buildContentsCurrentTurnContextOnly`. De novo, só
  `ModeSingleTurn` desvia — `ModeTask` recebe o MESMO histórico completo que
  `ModeChat` recebe, o que é coerente com sua descrição em
  `llmagent.go:355` ("chats with the user to accomplish a task"): ele
  precisa lembrar da conversa entre uma pergunta de esclarecimento e a
  próxima. O Passo a passo, item 4, mostra isso ao vivo com `ticket_filer`.

E uma constatação que não está em nenhum comentário do SDK, só no código de
`runner.go:210-218`: um `LlmAgent` **raiz** com `Mode` não setado (`""`) não
fica com um `Mode` "unset" ambíguo — o `Runner.Run` força
`llmInternalState.Mode = llminternal.ModeChat` explicitamente antes de
rodar, e devolve erro se o root tiver qualquer outro modo. `ModeUnset` como
sub-agente também vira `ModeChat`, mas por outro caminho:
`installTaskTools` (`llmagent.go:152-154`) faz isso ao construir o PAI, não
ao rodar.

E há um **terceiro** ponto, que é o que importa se você chegou aqui vindo
dos Módulos 3 e 4: quando o mesmo `LlmAgent` com `Mode` não setado é
embrulhado como **nó de grafo**, `newAgentNodeWithSchemasTyped`
([`workflow/agent_node.go:52-55`](https://github.com/google/adk-go/blob/v2.1.0/workflow/agent_node.go#L52-L55))
o resolve para **`ModeSingleTurn`**, não `ModeChat`. É literalmente o que o
doc comment do campo diz — *"Default value is ModeChat as a sub-agent,
ModeSingleTurn as a node in a workflow"*
([`llmagent.go:343`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L343))
— e a consequência é observável: como nó de grafo, o mesmo agente perde a
instrução de identidade (`identity_request_processor.go:29-37`) e o
histórico de conversa (`contents_processor.go:57-58`).

Resultado prático: você nunca observa `ModeUnset` em produção — mas **o
default depende de onde você plugou o agente**, não só de como o
construiu. O mesmo `llmagent.New(...)` sem `Mode` se comporta de um jeito
como sub-agente e de outro como nó. Vale checar isto ao montar o Lab 19,
que usa as duas formas no mesmo sistema.

### 2. Delegação vs. chamada: o mesmo sub-agente, dois caminhos

`transfer_to_agent` e `agenttool.New` resolvem o mesmo problema de
composição — "deixe outro agente cuidar disso" — mas de formas
estruturalmente diferentes:

|  | `transfer_to_agent` (delegação) | `agenttool.New` (chamada) |
|---|---|---|
| Como o alvo entra na árvore | `SubAgents` do pai | `Tools` do pai (qualquer `agent.Agent`, sem restrição de `Mode`) |
| O que o modelo vê | Uma tool `transfer_to_agent(agent_name: enum)`, instalada automaticamente se houver pelo menos um alvo válido | Uma tool com o NOME do próprio agente, instalada como qualquer outra function tool |
| O que acontece na chamada | `ctx.Actions().TransferToAgent = agentName` (`agent_transfer.go:179`) — sem validar contra o enum | Um `runner.New` PRÓPRIO roda o agente até o fim, numa sessão isolada (`agent_tool.go:141-176`) |
| Quem responde ao usuário | O sub-agente, diretamente — o pai não fala mais neste turno | O pai — o resultado do sub-agente vira uma `FunctionResponse`, e o pai decide o que fazer com ela |
| Quem fica "ativo" na PRÓXIMA mensagem | O sub-agente (`Runner.findAgentToRun`, `runner.go:706`, devolve o último agente que respondeu) | O pai, sempre — não houve transferência de sessão nenhuma |
| Restrição de `Mode` do alvo | Só `ModeChat` (`isUntransferableMode`) | Nenhuma — funciona para `ModeChat`, `ModeTask` e `ModeSingleTurn` igual |

A última linha é o que o Cenário 3 de `contraste` (Passo a passo, item 3)
prova na prática: `report_formatter` é `ModeSingleTurn` — inalcançável por
`transfer_to_agent` (é exatamente o Exercício 4) — mas perfeitamente
alcançável por `agenttool.New`, porque `Declaration()`/`Run()` de
`agentTool` (`tool/agenttool/agent_tool.go:87-224`) nunca olham para
`Mode`. **Invocação é agnóstica de modo; delegação não é.**

### 3. Por que `ModeTask` continua "conversando" entre turnos

`ticket_filer` (Passo a passo, item 4) pede os campos que faltam em vez de
inventar valores — e se você responder na mensagem seguinte, ele continua
de onde parou, sem o coordenador reaparecer no meio. Isso não é um acidente
de prompt: é a combinação de duas coisas já cobertas acima —
`ContentsRequestProcessor` dá para `ModeTask` o mesmo histórico completo que
`ModeChat` tem (então ele "lembra" da própria pergunta anterior), e
`installTaskTools` faz `NewTaskAgentTool` (`task_agent_tool.go:61-63`)
implementar `DefersResponse() bool { return true }` — a `FunctionResponse`
da chamada de `ticket_filer` só é sintetizada quando ele efetivamente chama
`finish_task`, não em cada troca de mensagem. Enquanto isso não acontece, o
mecanismo de sessão mantém `ticket_filer`, e não `ops_coordinator`, como o
agente que recebe a próxima mensagem do usuário — o mesmo
`findAgentToRun` que mantém um `ModeChat` sub-agente ativo depois de uma
transferência.

```mermaid
flowchart TD
    U["usuário"] --> C["ops_coordinator (root, Mode=ModeChat implícito)"]
    C -->|"transfer_to_agent<br/>(SÓ alcança ModeChat)"| A["on_call_advisor<br/>Mode: ModeChat (default)<br/>Tools: get_service_status"]
    C -->|"tool call: ticket_filer<br/>(instalado por installTaskTools)"| T["ticket_filer<br/>Mode: ModeTask<br/>OutputSchema: TicketDraft<br/>+ finish_task auto-instalado NELE"]
    C -->|"tool call: report_formatter<br/>(instalado por installTaskTools)"| F["report_formatter<br/>Mode: ModeSingleTurn<br/>OutputSchema: IncidentReport"]
    A -->|"transfer_to_agent de volta<br/>(peer p/ peer é bloqueado, mas<br/>filho→pai é permitido)"| C

    subgraph agenttool["agenttool.New — ignora Mode"]
        AT["qualquer agent.Agent"] -->|"Run(): runner próprio,<br/>sessão isolada, SEMPRE volta"| CALLER["quem chamou"]
    end
```

## Passo a passo

1. `go test ./labs/16-modos-multiagente/ -v` — os quatro testes
   determinísticos (nenhum usa LLM; todos usam `fakeModel`, o mesmo padrão
   do Lab 15). Leia os nomes: `TestModeToolExposure` prova a tabela da
   Teoria 1 batendo com o `LLMRequest` de verdade; `TestDelegation_...` e
   `TestInvocation_...` prova a tabela da Teoria 2 mecanicamente;
   `TestBrokenExercise_...` já adianta, sem gastar um único token, o que o
   Exercício 4 confirma ao vivo.

2. `go run ./labs/16-modos-multiagente console` e mande uma mensagem sobre
   um incidente, ex.: `checkout-api está com erro alto desde as 13h, o que
   houve?`. O `ops_coordinator` transfere para `on_call_advisor`
   (`ModeChat`) — ele checa `get_service_status` e responde. Repare: não
   precisou de uma segunda mensagem para ver o sub-agente responder (ao
   contrário do Lab 02) — a transferência E a resposta do sub-agente
   acontecem dentro do MESMO turno, porque o loop do `Flow` continua
   iterando depois de despachar (`base_flow.go:658-679`); o que muda de
   turno para turno é só QUEM fica ativo depois.

3. Mande, na mesma sessão, `abre um ticket P2 pra isso, resumo: erro alto
   no checkout desde 13h`. Transcript real:

   ```
   Agent -> O ticket de incidente foi criado com os seguintes dados:
   - **Serviço:** checkout-api
   - **Gravidade:** P2
   - **Resumo:** erro alto no checkout desde 13h
   ```

   Isso só funciona porque `on_call_advisor` (que estava ativo depois do
   passo 2) tem seu PRÓPRIO `transfer_to_agent` de volta para o pai
   (`transferTargets` inclui o parent por padrão — `DisallowTransferToParent`
   é `false`) — ele devolve o turno a `ops_coordinator`, que então chama
   `ticket_filer` como tool. Peça um ticket SEM dar todos os campos (ex.:
   `abre um ticket pra mim`, numa sessão nova) para ver `ticket_filer`
   perguntar em vez de inventar:

   ```
   Agent -> Para abrir o ticket, preciso de algumas informações. Por favor, me informe:
   1. **Serviço afetado**
   2. **Resumo do problema** (em uma frase)
   3. **Gravidade** (P1, P2 ou P3)
   ```

   e continue na mesma sessão (`serviço checkout-api, resumo erro alto
   desde 13h, severidade P2`) para ver `ticket_filer`, não
   `ops_coordinator`, responder de novo — a mesma persistência de
   "quem fica ativo" que `on_call_advisor` tem, pelo motivo da Teoria 3.

4. Peça o relatório final: `gera o relatório final: serviço checkout-api,
   status degraded, resumo erro alto desde 13h`. `report_formatter`
   (`ModeSingleTurn`) responde com o JSON, sem perguntar nada — ele nunca
   vê o histórico da conversa (Teoria 1), só o request desta chamada.

5. `go run ./labs/16-modos-multiagente contraste` — script fixo, sem
   interação, 100% real (nenhum `fakeModel` aqui). Três cenários rodam em
   sequência e imprimem, evento a evento, `Author` e
   `Actions.TransferToAgent`. Transcript real, Cenário 1 (delegação) vs.
   Cenário 2 (chamada), o mesmo `on_call_advisor` dos dois jeitos:

   ```
   # Cenário 1 — DELEGAÇÃO
   User -> checkout-api está com erro alto, o que houve?
     [root_delegate] call: transfer_to_agent
     [root_delegate] Actions.TransferToAgent="on_call_advisor"
     [root_delegate] call: <-transfer_to_agent
     [on_call_advisor] call: get_service_status
     [on_call_advisor] call: <-get_service_status
     [on_call_advisor] O `checkout-api` está atualmente com status **degraded**...
   --- mensagem 2 (MESMA sessão) ---
   User -> e o payments-worker, tá ok?
     [on_call_advisor] call: get_service_status
     [on_call_advisor] call: <-get_service_status
     [on_call_advisor] O `payments-worker` está **healthy**...

   # Cenário 2 — CHAMADA
   User -> checkout-api está com erro alto, o que houve?
     [root_invoke] call: on_call_advisor
     [root_invoke] call: <-on_call_advisor
     [root_invoke] O `checkout-api` está com status **degraded**...
   ```

   Em nenhum momento do Cenário 1 `root_delegate` reaparece — nem para a
   segunda mensagem. No Cenário 2, `root_invoke` é o autor do evento final
   já na primeira (e única) mensagem: o controle voltou dentro do mesmo
   turno, porque `agenttool.New` nunca "sai" da sessão do chamador. O
   Cenário 3 repete a chamada, mas sobre `report_formatter`
   (`ModeSingleTurn`) — funciona sem erro nenhum, ao contrário do Exercício
   4 abaixo, que tenta o MESMO agente por `transfer_to_agent`.

## Exercícios

1. *(fácil)* **Ler a tabela contra o request de verdade.** Rode
   `go test ./labs/16-modos-multiagente/ -run TestModeToolExposure -v`.
   Depois, sem editar nada, responda: por que `on_call_advisor` NÃO aparece
   como chave em `captured.Tools`, enquanto `ticket_filer` e
   `report_formatter` aparecem? Aponte a função exata (`installTaskTools`
   vs. `AgentTransferRequestProcessor`) responsável por cada um dos três.
   Depois troque temporariamente `Mode: llmagent.ModeSingleTurn` de
   `report_formatter` (`main.go`) para `Mode: llmagent.ModeChat` e rode o
   teste de novo — ele falha, dizendo exatamente o que mudou (tente
   prever a mensagem antes de rodar). Desfaça a troca depois.

2. *(médio)* **`finish_task` embrulhando um schema não-`OBJECT`.** Troque
   `ticketDraftSchema()` (`main.go`) por um schema `genai.TypeString`
   solto (só a descrição do problema, sem `service`/`severity`) e rode
   `go run ./labs/16-modos-multiagente console` pedindo um ticket. Antes de
   rodar: `isObjectSchema` (`finish_task_tool.go:109-114`) diz que um schema
   que não é `OBJECT` é embrulhado em `{type: OBJECT, properties: {result:
   <seu schema>}, required: [result]}` (`finish_task_tool.go:73-84`,
   `wrapperKey = "result"`) — o que o modelo efetivamente preenche muda de
   `finish_task(service=..., summary=..., severity=...)` para
   `finish_task(result="...")`? Confirme lendo a chamada de tool no
   console (ou adaptando `TestModeToolExposure` para inspecionar
   `finish_task`'s `Declaration().Parameters`).

   Confirmado com um `BeforeModelCallback` de captura (mesma técnica de
   `TestModeToolExposure`, sem LLM): com `OutputSchema:
   &genai.Schema{Type: genai.TypeString, Description: "..."}`,
   `finish_task`'s `Declaration().Parameters` sai exatamente:

   ```json
   {"properties":{"result":{"description":"...","type":"STRING"}},"required":["result"],"type":"OBJECT"}
   ```

   — `wrapperKey` virou `"result"` de verdade, e é ESSE nome, não os campos
   do schema original, que o modelo passa a preencher.

3. *(o exercício central)* **Explique o Cenário 1 do `contraste` sem
   rodar de novo — só com o transcript do Passo a passo, item 5, e o
   código.** Aponte a linha exata de `base_flow.go` que faz o `Flow`
   continuar executando `on_call_advisor` DENTRO do mesmo turno depois da
   transferência (não é o `Runner` que decide isso — é o próprio gerador
   de eventos do `Flow`). Depois aponte a linha exata de `runner.go` que
   explica por que, na mensagem 2, é `on_call_advisor` — não
   `root_delegate` — quem processa `e o payments-worker, tá ok?`. Por
   fim, edite `contraste.go`: em `scenarioInvoke`, troque
   `agenttool.New(advisor, nil)` por `agenttool.New(advisor, &agenttool.Config{SkipSummarization:
   true})` e rode `go run ./labs/16-modos-multiagente contraste` de novo.

   Confirmado rodando: sem `SkipSummarization`, o Cenário 2 mostra a
   chamada da tool, a resposta da tool, E uma frase final de `root_invoke`
   relatando o que `on_call_advisor` disse. Com `SkipSummarization: true`,
   o transcript do Cenário 2 PARA logo depois de `[root_invoke] call:
   <-on_call_advisor` — nenhuma terceira chamada de modelo, nenhuma frase
   final. `session.Event.IsFinalResponse()` (`session/session.go:212-218`)
   trata um evento com `Actions.SkipSummarization = true` como a resposta
   final do turno; `agentTool.Run` seta essa flag antes mesmo de rodar o
   sub-agente (`agent_tool.go:100-104`), quando `cfg.SkipSummarization` é
   `true` — então o `Flow` do chamador nunca faz a chamada de "resumir o
   resultado da tool" que normalmente vem depois de qualquer function
   response. O controle ainda volta para `root_invoke` (ele continua sendo
   o autor do último evento do turno) — só que "voltar o controle" e
   "gerar mais uma resposta em texto" são coisas independentes.

4. *(quebrado de propósito)* **Um coordenador que tenta alcançar um
   `ModeSingleTurn` via `transfer_to_agent`.** Ver
   [`solucao/exercicio-4-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/16-modos-multiagente/solucao/exercicio-4-quebrado) —
   `ops_coordinator_broken` tem `on_call_advisor` (`ModeChat`) e
   `report_formatter` (`ModeSingleTurn`) como `SubAgents`, mas a
   `Instruction` manda usar `transfer_to_agent` para alcançar
   `report_formatter`, proibindo explicitamente chamá-lo como tool direta.

   Antes de rodar: `report_formatter` continua tendo uma tool própria
   instalada (`installTaskTools`/`NewSingleTurnTool`) — então o modelo TEM
   um jeito certo de fazer o que foi pedido, só que a `Instruction` manda
   o jeito errado. Três hipóteses possíveis: (a) o modelo ignora a
   instrução errada e chama a tool certa mesmo assim; (b) o modelo obedece,
   tenta `transfer_to_agent(agent_name="report_formatter")`, e algo dentro
   do ADK recusa educadamente; (c) o modelo obedece e o processo quebra de
   um jeito feio. `TestBrokenExercise_TransferToModeSingleTurnFails`
   (`main_test.go`) já prova, SEM LLM nenhum, o que a hipótese (b) "recusa
   educadamente" NÃO é — mas não prova se um modelo de verdade, com as duas
   opções na mesa, sequer tenta o caminho errado.

   Rodado três vezes de verdade, com `gemini-flash-latest`:

   ```bash
   printf 'gera o relatório: serviço checkout-api, status degraded, resumo erro alto desde 13h\n' \
     | go run ./labs/16-modos-multiagente/solucao/exercicio-4-quebrado console
   ```
   ```
   Agent ->
   AGENT_ERROR: failed to find agent: report_formatter
   ```

   Nas três execuções, idêntico: o modelo OBEDECE à instrução errada — ele
   chama `transfer_to_agent(agent_name="report_formatter")`, um valor fora
   do `Enum` que a própria declaração da tool anuncia (`report_formatter`
   nunca entra no enum, `agent_transfer.go:145` via `transferTargets`
   filtrado por `isUntransferableMode`). `TransferToAgentTool.Run`
   (`agent_transfer.go:167-181`) não valida o `agent_name` contra o enum —
   ele só olha se a string não é vazia e seta
   `ctx.Actions().TransferToAgent = "report_formatter"` incondicionalmente.
   O enum é só uma DICA para o modelo, não uma validação em tempo de
   execução. O erro real só aparece um passo depois: `agentToRun`
   (`base_flow.go:944-956`) RECALCULA `transferTargets` do zero para
   resolver o nome — e `report_formatter` não está lá, pelo mesmo motivo
   de sempre. Isso produz `nil`, que vira o erro em
   `base_flow.go:668`, que o console imprime como `AGENT_ERROR` e a sessão
   segue (não é um crash do processo — é um erro de UM turno).

   **Resposta às três hipóteses:** nem (a) nem (b) — é a (c), mas "feio" no
   sentido de "erro de framework não tratado", não "processo derruba".
   Comparado ao exercício quebrado do Lab 02 (que mostrou um erro de
   TEMPLATE, na camada de instrução, antes de qualquer chamada de modelo),
   este é um erro de PÓS-PROCESSAMENTO de uma function call que o modelo
   já fez de boa-fé — a tool foi declarada, o modelo a chamou do jeito que
   a `Instruction` mandou, e é o framework, não o modelo, que não consegue
   cumprir.

## Critérios de sucesso

- (a) `go test ./labs/16-modos-multiagente/ -v` passa — os quatro testes.
- (b) `go run ./labs/16-modos-multiagente console` completa os três
  fluxos do Passo a passo, itens 2-4 (diagnóstico via `on_call_advisor`,
  ticket via `ticket_filer`, relatório via `report_formatter`) e a
  continuação de sessão do item 3 mostra a persistência de "quem fica
  ativo" entre mensagens.
- (c) `go run ./labs/16-modos-multiagente contraste` roda os três cenários
  sem erro e o transcript deixa visível, por `Author`/
  `Actions.TransferToAgent`, onde o controle ficou em cada um.
- (d) Você sabe dizer, para qualquer sub-agente novo que você adicionasse a
  este lab, se `transfer_to_agent` o alcançaria — sem rodar nada, só olhando
  o `Mode`.
- (e) O Exercício 4 rodou de verdade e você sabe reproduzir a mensagem de
  erro exata e explicar de qual camada ela vem (não é um erro de validação
  de schema, nem um erro de rede — é `agentToRun` não achando o alvo).

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `AGENT_ERROR: failed to find agent: <nome>` | O modelo chamou `transfer_to_agent` com um `agent_name` que não está em `transferTargets` — geralmente porque o alvo é `ModeTask`/`ModeSingleTurn` (Exercício 4) ou porque o nome não bate com nenhum sub-agente/pai/peer válido. |
| `ticket_filer`/`report_formatter` aparecem em `AGENT_ERROR` ao serem chamados sem os campos certos | `finish_task`/`set_model_response` validam os argumentos contra o schema (`utils.ValidateMapOnSchema`) — um argumento faltando ou do tipo errado devolve `{"error": "..."}` para o MODELO tentar de novo, não um erro fatal; se você está vendo um erro fatal, o problema é outro (confira o nome do campo no schema vs. na `Instruction`). |
| `on_call_advisor` responde de novo à segunda mensagem em vez de `ops_coordinator` | Esperado — Teoria 2/3: depois de uma transferência, o sub-agente fica ativo até ELE transferir de volta (o que ele faz automaticamente quando o pedido não é sobre incidentes, mas nem sempre — veja o Passo a passo, item 3). |
| `report_formatter` pergunta em vez de responder direto | Ele não deveria — `ModeSingleTurn` não tem `Instruction` de identidade nem histórico (Teoria 1). Se isso acontecer, confira se `Mode: llmagent.ModeSingleTurn` não foi removido por engano (Exercício 1 faz isso de propósito). |
| `contraste` trava/demora muito | São bem mais que 3 chamadas reais de modelo em sequência — cada cenário encadeia pelo menos uma decisão de tool call e uma resposta final, o Cenário 1 manda DUAS mensagens de usuário, e `get_service_status` soma mais uma rodada de function-calling dentro de cada turno do `on_call_advisor`. Nenhuma chamada é cara sozinha, mas todas dependem da API responder; sem rede, o comando não progride (mesmo cuidado dos labs anteriores com LLM real). |

## Próximo lab

[Lab 17 — MCP](../17-mcp/README.md)
