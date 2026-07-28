# Divergências conhecidas do ADK Go v2.1.0

Oito casos verificados contra o clone em `reference/adk-go` (tag `v2.1.0`) em
que o comentário do ADK, o nome do arquivo ou a intuição de onde o símbolo
mora levam ao lugar errado. **Nenhum símbolo citado precisou ser trocado por
outro nome: todas as correções são de localização ou de precisão, não de
existência.**

Índice: 1 rotas · 2 `AddRoutes` · 3 `session/inmemory` · 4 `session/database`
· 5 tool `task` · 6 `workflowagent` singular vs plural · 7 tipo `Graph` ·
8 nomes de span. Depois, duas divergências extras de comportamento.

---

**1. Os helpers de rota moram em `workflow/workflow.go`.**
`StringRoute`, `IntRoute`, `BoolRoute`, `Default`, `MultiRoute[T]`, a
interface `Route` e `WithMaxConcurrency` — todos ali, **não** em
`edgebuilder.go`, `graph.go` nem `config.go`, apesar dos nomes sugerirem.
`StringRoute`/`IntRoute`/`BoolRoute` são **tipos**, não funções;
`Default` é `var Default Route`; `WithMaxConcurrency` é função.

**2. `EdgeBuilder.AddRoutes` só constrói `StringRoute`.**
`AddRoutes(from, map[string]Node)` é açúcar que chama `StringRoute` por
baixo. Para `IntRoute`, `BoolRoute` ou `MultiRoute` é `AddRoute` (singular),
aresta por aresta.

**3. `session/inmemory` não é pacote nem símbolo importável.**
O construtor real é `session.InMemoryService()`, em `session/service.go`.
O arquivo `session/inmemory.go` existe, mas só contém a struct interna
`inMemoryService`.

**4. `session/database` não é "o backend SQLite".**
É genérico sobre `gorm.Dialector`. SQLite (`glebarez/sqlite`) é apenas o
exemplo usado nos testes do próprio SDK.

**5. Não existe tool pública chamada `task`.**
`finish_task` existe (`workflowinternal.FinishTaskToolName`), e o
equivalente para sub-agentes em `ModeTask` é
`workflowinternal.NewTaskAgentTool` — mas todo esse mecanismo vive em
`internal/workflowinternal`, **não importável fora do módulo do ADK**. O
caminho público equivalente é `tool/agenttool.New`.

**6. `workflowagent` e `workflowagents` são pacotes diferentes, ambos reais.**
`agent/workflowagent` (singular) envelopa `[]workflow.Edge` como agente.
`agent/workflowagents` (plural) traz `sequentialagent`/`parallelagent`/
`loopagent`. A semelhança de nome é armadilha fácil.

**7. Não existe tipo `Graph` exportado.**
"Um grafo é um agente" é conceito, não tipo: `workflowagent.Config.Edges` é
um `[]workflow.Edge` puro, e `graph.go` só define o tipo interno
não-exportado `graph`.

**8. Nomes de span não são constantes públicas.**
`invoke_agent`, `invoke_node` e `execute_tool` vivem em
`internal/telemetry`. O pacote público `telemetry` cobre a configuração do
SDK OTel, não os nomes dos spans.

---

## Duas divergências de comportamento, verificadas escrevendo os labs

**`OutputSchema` com tools funciona, contra o que o comentário diz.**
O comentário de `llmagent.Config.OutputSchema` afirma "cannot use any
tools". No v2.1.0 isso é **contradito** pela implementação:
`internal/llminternal/outputschema_processor.go` injeta a tool sintética
`set_model_response` quando há tools e o backend é a Gemini API. O Lab 02
ensina o comportamento real, não o comentário.

**Sub-agentes `ModeSingleTurn` não são alcançáveis por `transfer_to_agent`.**
O ADK os instala como tools comuns. Tentar transferir para um deles falha
com `failed to find agent: <nome>`, mesmo que a `Instruction` do coordenador
mande fazer isso. Vale igual para `ModeTask`. Labs 02 e 16.

**Bônus, fora da lista das oito:** `geminiModelVersionRegex`
(`^gemini-(\d+(\.\d+)?)`) não casa o alias `gemini-flash-latest`, então
`IsGemini2OrAbove` é `false` para ele mesmo em Vertex AI.
