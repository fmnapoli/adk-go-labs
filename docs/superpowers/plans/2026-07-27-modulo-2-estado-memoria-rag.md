# Módulo 2 — Estado, memória e conhecimento (Labs 03–05) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Implementar os Labs 03 (sessions e estado), 04 (memória de longo prazo) e 05 (RAG do zero com Qdrant), transformando três esqueletos de README em labs completos com código, exercícios, soluções e testes.

**Architecture:** Cada lab continua sendo um `package main` independente em `labs/NN-nome/`, usando `internal/labkit` para o boilerplate de modelo. Os Labs 03 e 04 trocam os serviços que o `launcher.Config` já aceita (`SessionService`, `MemoryService`) — nenhuma API nova de agente é necessária. O Lab 05 é o maior salto do módulo: o ADK Go **não tem** abstração de vector store, então o lab constrói o pipeline inteiro à mão atrás de uma interface própria `Retriever`, e a prova de que a abstração é boa é reimplementá-la sobre pgvector sem tocar na tool.

**Tech Stack:** Go 1.26.5, `google.golang.org/adk/v2 v2.1.0`, `google.golang.org/genai` (embeddings), `github.com/qdrant/go-client v1.18.3` (gRPC), `github.com/glebarez/sqlite` + `gorm.io/gorm` (já transitivos do ADK), pgvector via `docker-compose` (exercício).

---

## Global Constraints

Herdadas do plano do Módulo 1 e igualmente vinculantes aqui.

- **Module path:** `github.com/fmnapoli/adk-go-labs`. **ADK pinado em `google.golang.org/adk/v2 v2.1.0`**; clone de referência em `reference/adk-go` no tag `v2.1.0`.
- **Nunca inventar API.** Confirmar toda assinatura em `reference/adk-go/` (tag v2.1.0) ou no módulo baixado antes de escrever. Citar **linha de declaração**, nunca a do doc comment.
- **Idioma, por intenção e não por arquivo:**
  - **pt-BR** — READMEs, exercícios, troubleshooting, e os blocos de comentário que **ensinam** (cabeçalho de cada `labs/NN-*/main.go`, explicações de "por que o ADK faz X").
  - **inglês** — identificadores Go; doc comments e comentários comuns em `internal/`; nomes de agentes e tools; e todo texto lido pelo LLM (`Instruction`, `Description`, tags `jsonschema`, `Description` de schema).
- **Todo README de lab implementado tem exatamente estas oito seções, nesta ordem:** `## Objetivo`, `## Conceitos`, `## Teoria`, `## Passo a passo`, `## Exercícios`, `## Critérios de sucesso`, `## Troubleshooting`, `## Próximo lab`.
- **Tabela de Conceitos no formato `| Símbolo | Onde |`**, com links relativos clicáveis para `reference/adk-go/...` e âncora `#L`, como nos Labs 00–02.
- **Soluções só em `labs/NN-nome/solucao/`.** Duplicação lá dentro é **intencional e aprovada** pelo dono do repo: cada `solucao/*/main.go` é autocontido e roda sozinho. Não fatorar. A exceção não vale para o código do lab.
- **Exercício quebrado de propósito:** obrigatório a partir do Lab 07. Nos Labs 03–05 é opcional — se couber naturalmente, incluir; não forçar.
- **Critérios de sucesso devem ser observáveis e determinísticos.** Não escrever critério que dependa de exatidão factual da saída do LLM: o Lab 00 provou (3/3) que um agente sem grounding inventa nomes de pacote com confiança. Critério bom: "a resposta cita um valor que só existe no corpus/fixture". Critério ruim: "a resposta está correta".
- **Modelo:** `labkit.MustModel(ctx)`. O default depende do backend (`gemini-flash-latest` na Gemini API, `gemini-2.5-flash` no Vertex) — nunca hardcodar alias `-latest` em caminho que possa rodar no Vertex.
- **Não commitar** `.env`, `reference/`, `.superpowers/`, nem dados gerados (`*.db`, `/data/`).
- **`make lint` tem de ficar em 0 issues.** Corrigir código, nunca afrouxar `.golangci.yml`.

## API de referência confirmada (v2.1.0 + libs)

Verificada no clone e nos módulos baixados. Usar exatamente estas assinaturas.

```go
// --- Lab 03: sessions ---
// reference/adk-go/session/service.go:25
type Service interface {
    Create(context.Context, *CreateRequest) (*CreateResponse, error)
    Get(context.Context, *GetRequest) (*GetResponse, error)
    List(context.Context, *ListRequest) (*ListResponse, error)
    Delete(context.Context, *DeleteRequest) error
    AppendEvent(context.Context, Session, *Event) error
}
// session/service.go:35 — NÃO existe pacote importável session/inmemory
func InMemoryService() Service

// session/database/service.go:44 — genérico sobre gorm.Dialector, não específico de SQLite
func NewSessionService(dialector gorm.Dialector, opts ...gorm.Option) (session.Service, error)

// session/session.go:94 — Event embute model.LLMResponse; ID e Timestamp são "set by storage"
type Event struct {
    model.LLMResponse
    ID, InvocationID, Branch, IsolationScope, Author string
    Timestamp time.Time
    // ... (ver a fonte para o restante)
}

// --- Lab 04: memória ---
// reference/adk-go/memory/service.go:31
type Service interface {
    AddSessionToMemory(ctx context.Context, s session.Session) error
    SearchMemory(ctx context.Context, req *SearchRequest) (*SearchResponse, error)
}
type SearchRequest struct{ Query, UserID, AppName string }
type SearchResponse struct{ Memories []Entry }
// memory/inmemory.go:30
func InMemoryService() Service
// tool/loadmemorytool/tool.go:42
func New() toolinternal.FunctionTool
// tool/preloadmemorytool/tool.go:50
func New() *preloadMemoryTool

// Ambos os serviços entram pelo launcher.Config já existente (cmd/launcher/launcher.go:58):
//   SessionService session.Service
//   MemoryService  memory.Service

// --- Lab 05: embeddings (google.golang.org/genai@v1.63.0) ---
// models.go:5949
func (m Models) EmbedContent(ctx context.Context, model string, contents []*Content, config *EmbedContentConfig) (*EmbedContentResponse, error)
// types.go:3784 / :3767
type EmbedContentResponse struct{ Embeddings []*ContentEmbedding }
type ContentEmbedding struct{ Values []float32 }
// types.go:~3731 — campos usados no lab
type EmbedContentConfig struct {
    TaskType             string  // "RETRIEVAL_DOCUMENT" na ingestão, "RETRIEVAL_QUERY" na busca
    Title                string  // só válido com TaskType=RETRIEVAL_DOCUMENT
    OutputDimensionality *int32
}

// --- Lab 05: Qdrant (github.com/qdrant/go-client@v1.18.3) ---
func NewClient(config *Config) (*Client, error)
type Config struct{ Host string; Port int; APIKey string; UseTLS bool; /* ... */ }
func (c *Client) CreateCollection(ctx context.Context, request *CreateCollection) error
func (c *Client) CollectionExists(ctx context.Context, collectionName string) (bool, error)
func (c *Client) DeleteCollection(ctx context.Context, collectionName string) error
func (c *Client) Upsert(ctx context.Context, request *UpsertPoints) (*UpdateResult, error)
func (c *Client) Query(ctx context.Context, request *QueryPoints) ([]*ScoredPoint, error)
func (c *Client) Close() error
// helpers relevantes (confirmar os exatos com `go doc` antes de usar):
func NewQueryDense(vector []float32) *Query
func NewQueryFusion(fusion Fusion) *Query   // Fusion_RRF — usado só no Lab 12
```

**Regra de ouro deste módulo:** `Upsert`, `CreateCollection`, `QueryPoints`, `PointStruct`, `NewValue*`, `NewVectors*` e afins têm formas exatas que **precisam ser confirmadas com `go doc github.com/qdrant/go-client/qdrant.<Símbolo>`** antes de escrever. O plano dá o desenho; a assinatura vem da fonte.

---

### Task 1: Lab 03 — Sessions e estado

Ensina a distinção entre o que vive num turno e o que vive numa conversa, e prova durabilidade matando o processo e retomando pelo session ID.

**Files:**
- Create: `labs/03-sessions-estado/main.go`
- Create: `labs/03-sessions-estado/state.go`
- Create: `labs/03-sessions-estado/state_test.go`
- Create: `labs/03-sessions-estado/README.md`
- Create: `labs/03-sessions-estado/solucao/README.md`
- Create: `labs/03-sessions-estado/solucao/exercicio-3-inspetor/main.go`
- Modify: `.gitignore` (garantir que `*.db` já cobre o SQLite do lab — já cobre; só conferir)

**Interfaces:**
- Consumes: `labkit.MustModel(ctx)`.
- Produces:
  - `const stateKeyIncidents = "incidents_seen"` — chave de state usada pela tool e pela `Instruction`
  - `type RecordIncidentArgs struct { Service, Severity string }`
  - `type RecordIncidentResult struct { Service, Severity string; TotalSeen int }`
  - `func appendIncident(raw any, svc, sev string) ([]string, error)` — função pura que faz o merge do state; recebe o valor cru vindo do state (`any`, porque o state é `map[string]any` e volta como `[]any` após round-trip no SQLite) e devolve a lista atualizada

- [ ] **Step 1: Escrever o teste que falha**

Criar `labs/03-sessions-estado/state_test.go`. O ponto testável aqui é o **round-trip do state**: in-memory devolve `[]string`, mas depois de serializar para SQLite e voltar, o mesmo valor chega como `[]any` de `string`. Código que só trata `[]string` funciona no lab e quebra em produção — é exatamente a lição.

```go
package main

import (
	"slices"
	"testing"
)

func TestAppendIncident(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want []string
	}{
		{
			name: "state vazio (chave ausente)",
			raw:  nil,
			want: []string{"checkout-api/SEV2"},
		},
		{
			name: "state em memória devolve []string",
			raw:  []string{"auth-gateway/SEV1"},
			want: []string{"auth-gateway/SEV1", "checkout-api/SEV2"},
		},
		{
			// Round-trip por JSON (SQLite) transforma []string em []any.
			// Este é o caso que quebra na troca de backend.
			name: "state vindo do SQLite devolve []any",
			raw:  []any{"auth-gateway/SEV1"},
			want: []string{"auth-gateway/SEV1", "checkout-api/SEV2"},
		},
		{
			name: "deduplica repetido",
			raw:  []any{"checkout-api/SEV2"},
			want: []string{"checkout-api/SEV2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := appendIncident(tc.raw, "checkout-api", "SEV2")
			if err != nil {
				t.Fatalf("appendIncident(%#v) = erro %v", tc.raw, err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("appendIncident(%#v) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestAppendIncident_RejectsUnknownShape(t *testing.T) {
	if _, err := appendIncident(42, "s", "SEV1"); err == nil {
		t.Fatal("appendIncident(42) = nil erro, want erro para tipo inesperado no state")
	}
}
```

- [ ] **Step 2: Rodar para ver falhar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./labs/03-sessions-estado/`
Expected: FAIL — `undefined: appendIncident`.

- [ ] **Step 3: Escrever `labs/03-sessions-estado/state.go`**

```go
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
```

- [ ] **Step 4: Rodar para ver passar**

Run: `go test ./labs/03-sessions-estado/ -v`
Expected: PASS nos 5 subtestes.

- [ ] **Step 5: Escrever `labs/03-sessions-estado/main.go`**

O lab escolhe o backend por flag de ambiente e escreve no state a partir de uma tool. Antes de escrever, **confirmar na fonte**: como ler e escrever state a partir de `agent.Context` (procurar `State()` em `reference/adk-go/agent/`), e como o `session/database` recebe o dialector do `glebarez/sqlite`.

Estrutura obrigatória do arquivo:

1. Cabeçalho didático em pt-BR explicando: sessão = memória curta de UMA conversa; state = mapa que sobrevive entre turnos DA MESMA sessão; e que trocar `session.Service` não muda uma linha do agente — é a mesma interface.
2. Escolha do backend por env `ADK_LAB_SESSION` (`memory` default, `sqlite`), com o caminho do arquivo em `./data/sessions.db` (já gitignored via `/data/`).
3. Uma tool `record_incident` que lê o state, chama `appendIncident`, e grava de volta.
4. Um `llmagent` cuja `Instruction` inclui `{incidents_seen?}` para provar que o template resolve contra o state.
5. `launcher.Config{ SessionService: svc, AgentLoader: ... }`.

Confirmar a API de escrita no state antes de codificar — o padrão no ADK é via `ctx.Actions().StateDelta` ou equivalente; **ler `reference/adk-go/agent/context.go` e `session/session.go` e usar o que existe de fato.** Se o mecanismo for `StateDelta`, o comentário deve explicar por que a escrita é um *delta* aplicado no evento e não uma mutação direta.

- [ ] **Step 6: Rodar o lab de ponta a ponta, nos dois backends**

```bash
cd /home/fabrizio/code/adk-go-labs
# in-memory: dois turnos na mesma sessão
printf 'registre um incidente SEV2 no checkout-api\nquais incidentes você já viu nesta conversa?\n' | make run-03
# sqlite: mesma coisa, e o arquivo tem de existir depois
ADK_LAB_SESSION=sqlite make run-03 <<< "registre um incidente SEV1 no auth-gateway"
ls -la data/sessions.db
```
Expected: no in-memory, o segundo turno lista o incidente do primeiro. No sqlite, `data/sessions.db` existe e tem tamanho > 0.

- [ ] **Step 7: Escrever `labs/03-sessions-estado/README.md`**

As oito seções. Conteúdo essencial:

- **Objetivo** — separar o que vive num turno do que vive numa conversa; trocar o `session.Service` sem tocar no agente; provar durabilidade retomando uma conversa por session ID depois de matar o processo.
- **Conceitos** — tabela `| Símbolo | Onde |` com links: `session.Service` → `session/service.go#L25`; `session.InMemoryService` → `#L35` (**e a nota de que NÃO existe pacote `session/inmemory` importável — erro fácil de cometer**); `database.NewSessionService` → `session/database/service.go#L44` (genérico sobre `gorm.Dialector`); `session.Event` → `session/session.go#L94`; `launcher.Config.SessionService` → `cmd/launcher/launcher.go#L59`.
- **Teoria** — três camadas de escopo (turno / sessão / usuário-app), o state como delta gravado em evento e não mutação, e o Mermaid:

````markdown
```mermaid
flowchart LR
    subgraph turno["um turno"]
        P["prompt"] --> LLM["modelo"] --> EV["session.Event"]
    end
    EV -->|"StateDelta"| ST["state da sessão<br/>map[string]any"]
    ST -->|"{incidents_seen?}"| P
    EV --> SVC{"session.Service"}
    SVC -->|InMemoryService| RAM["RAM — morre com o processo"]
    SVC -->|database.NewSessionService| DB["SQLite — sobrevive ao restart"]
```
````

- **Passo a passo** — 1) rodar in-memory com dois turnos; 2) matar e rodar de novo, ver que esqueceu; 3) `ADK_LAB_SESSION=sqlite`, repetir, matar, retomar pelo mesmo session ID e ver que lembrou; 4) inspecionar as tabelas do SQLite.
- **Exercícios** (4):
  1. *(fácil)* Trocar `{incidents_seen?}` por `{incidents_seen}` e invocar em sessão nova. Qual erro, e de qual camada?
  2. *(médio)* Fazer `appendIncident` tratar só `[]string` (remover o caso `[]any`), rodar in-memory (passa) e depois em sqlite (quebra). Diagnosticar. É o bug que o teste do lab já cobre — a lição é por que ele existe.
  3. *(médio)* Escrever um programa que use o `session.Service` **fora** de um agente: listar as sessões gravadas, imprimir os eventos de uma delas em ordem e mostrar o state final.
  4. *(difícil)* Trocar o dialector de SQLite por PostgreSQL (o `pgvector` do `docker-compose` serve — é Postgres). `NewSessionService` é genérico sobre `gorm.Dialector`; provar que só a linha do dialector muda.
- **Critérios de sucesso** — (a) `go test ./labs/03-sessions-estado/` passa; (b) in-memory esquece após restart e sqlite lembra, retomado pelo mesmo session ID; (c) `data/sessions.db` contém as sessões e você consegue listá-las com o programa do exercício 3; (d) você sabe dizer por que o state volta como `[]any` do SQLite e não do in-memory.
- **Troubleshooting** — chave ausente sem `?`; panic de type assertion ao trocar backend (exercício 2); `data/` inexistente; arquivo `.db` sem permissão; sessão não encontrada ao retomar com ID errado.
- **Próximo lab** — `[Lab 04 — Memória de longo prazo](../04-memoria-longo-prazo/README.md)`

- [ ] **Step 8: Escrever a solução do exercício 3**

`labs/03-sessions-estado/solucao/exercicio-3-inspetor/main.go` — programa `main` autocontido que abre o mesmo SQLite via `database.NewSessionService`, usa `List` e `Get` do `session.Service` e imprime sessões, eventos e state. Sem agente, sem LLM. `solucao/README.md` com as respostas em prosa dos exercícios 1, 2 e 4.

- [ ] **Step 9: Verificar**

Run: `go build ./labs/03-sessions-estado/... && go test ./labs/03-sessions-estado/ && go vet ./labs/03-sessions-estado/... && golangci-lint run ./labs/03-sessions-estado/...`
Expected: tudo limpo. E o inspetor do exercício 3 roda contra o `.db` gerado no Step 6.

- [ ] **Step 10: Commit**

```bash
git add labs/03-sessions-estado/
git commit -m "feat(lab03): sessions in-memory vs SQLite, state e retomada por session ID"
```

---

### Task 2: Lab 04 — Memória de longo prazo

Distingue sessão (curto prazo) de memória (longo prazo) e contrasta as duas tools que leem memória.

**Files:**
- Create: `labs/04-memoria-longo-prazo/main.go`
- Create: `labs/04-memoria-longo-prazo/seed.go`
- Create: `labs/04-memoria-longo-prazo/seed_test.go`
- Create: `labs/04-memoria-longo-prazo/README.md`
- Create: `labs/04-memoria-longo-prazo/solucao/README.md`
- Create: `labs/04-memoria-longo-prazo/solucao/exercicio-2-preload/main.go`

**Interfaces:**
- Consumes: `labkit.MustModel(ctx)`; o `session.Service` do Lab 03 (in-memory basta aqui).
- Produces:
  - `type PastIncident struct { Service, Severity, Summary, Resolution string }`
  - `var pastIncidents []PastIncident` — o histórico fictício que vira memória
  - `func incidentToSession(ctx context.Context, svc session.Service, appName, userID string, inc PastIncident) (session.Session, error)` — cria uma sessão sintética com os eventos do incidente, pronta para `AddSessionToMemory`

- [ ] **Step 1: Escrever o teste que falha**

`seed_test.go` deve testar o que é determinístico: que cada `PastIncident` do fixture vira uma sessão com eventos não-vazios, autor coerente e texto contendo o nome do serviço e a resolução — porque é isso que o `memory.InMemoryService` indexa (ele faz match por palavras: ver `memory/inmemory.go:162 extractWords`).

Escrever testes que:
- todo `pastIncidents[i]` tem `Service`, `Severity`, `Summary` e `Resolution` não-vazios (o fixture é dado de teste; se alguém adicionar um incidente pela metade, a busca fica silenciosamente pior);
- `incidentToSession` devolve uma sessão cujos eventos concatenados contêm o nome do serviço e ao menos uma palavra distintiva da resolução;
- severidades pertencem ao conjunto `SEV1..SEV4`.

Antes de escrever, **ler `reference/adk-go/memory/inmemory.go`** para entender exatamente o que `AddSessionToMemory` extrai dos eventos — o teste tem de asseverar sobre o que realmente vira índice, não sobre o que parece razoável.

- [ ] **Step 2: Rodar para ver falhar**

Run: `go test ./labs/04-memoria-longo-prazo/`
Expected: FAIL com `undefined:`.

- [ ] **Step 3: Escrever `seed.go`**

Fixture de 5 a 8 incidentes passados, em inglês nos campos que o LLM lê, cobrindo serviços que se repetem entre incidentes (para que a busca tenha o que discriminar) e ao menos dois com o mesmo serviço e resoluções diferentes. Mais `incidentToSession`, que monta a sessão sintética via `session.Service.Create` + `AppendEvent`, usando `session.NewEvent(ctx, invocationID)` — lembrando que **no v2.0 `NewEvent` exige `context.Context` como primeiro argumento** (ver `reference/adk-go/README-v2.md`).

- [ ] **Step 4: Rodar para ver passar**

Run: `go test ./labs/04-memoria-longo-prazo/ -v` → PASS.

- [ ] **Step 5: Escrever `main.go`**

- Cabeçalho didático em pt-BR: sessão morre com a conversa; memória atravessa conversas. `memory.Service` é uma interface de duas operações — escrever uma sessão inteira, e buscar por texto.
- No boot, semear a memória: para cada `PastIncident`, criar a sessão sintética e chamar `AddSessionToMemory`.
- Agente com `loadmemorytool.New()` nas `Tools`, cuja `Instruction` mande consultar a memória antes de opinar sobre um incidente novo.
- `launcher.Config{ SessionService: ..., MemoryService: ..., AgentLoader: ... }`.

**Verificar antes de escrever:** `loadmemorytool.New()` devolve `toolinternal.FunctionTool` (`tool/loadmemorytool/tool.go:42`), que é um tipo **interno**. Confirmar se ele satisfaz `tool.Tool` e pode ir direto no slice `Tools`; se não, descobrir na fonte qual é o caminho público (procurar por usos em `reference/adk-go/examples/tools/loadmemory/main.go`) e usar esse. **Não forçar um cast.**

- [ ] **Step 6: Rodar de ponta a ponta**

```bash
printf 'o checkout-api está com latência alta de novo. já vimos isso antes?\n' | make run-04
```
Expected: a resposta cita a resolução de um incidente do fixture — texto que só existe em `seed.go`, provando que a memória foi consultada.

- [ ] **Step 7: Escrever o README**

Oito seções. Núcleo:
- **Conceitos** — `memory.Service` → `memory/service.go#L31`; `memory.InMemoryService` → `memory/inmemory.go#L30`; `loadmemorytool.New` → `tool/loadmemorytool/tool.go#L42`; `preloadmemorytool.New` → `tool/preloadmemorytool/tool.go#L50`; `launcher.Config.MemoryService` → `cmd/launcher/launcher.go#L61`; e `memory/inmemory.go#L162 extractWords`, que revela que a busca in-memory é **match por palavras, não semântica** — fato central para a transição ao Lab 05.
- **Teoria** — a tabela de contraste que é o coração do lab:

| | `loadmemorytool` | `preloadmemorytool` |
|---|---|---|
| Quando busca | quando o modelo decide chamar | sempre, antes do turno |
| Custo | 1 turno extra quando usa | 1 busca por turno, sempre |
| Risco | o modelo não chama quando devia | contexto poluído com memória irrelevante |
| Bom para | memória grande e raramente relevante | memória pequena e quase sempre relevante |

Mais o Mermaid contrastando os dois fluxos.

- **Exercícios** (4):
  1. *(fácil)* Perguntar algo cuja resposta está na memória e algo que não está; observar quando a tool é chamada.
  2. *(médio)* Trocar `loadmemorytool` por `preloadmemorytool` (a solução existe) e comparar: quantas buscas, qual o tamanho do contexto, e em que caso cada um erra.
  3. *(médio)* A busca in-memory é por palavra. Construir uma pergunta que **deveria** casar semanticamente e não casa (ex.: "p99 subiu" vs. "high latency"). Este é o buraco que o Lab 05 preenche.
  4. *(difícil)* Implementar um `memory.Service` próprio que faça a busca por embeddings em vez de palavras, reusando nada do Lab 05 ainda — só para sentir onde a interface aperta.
- **Critérios de sucesso** — (a) testes passam; (b) a resposta cita texto que só existe em `seed.go`; (c) você reproduziu o falso-negativo do exercício 3 e sabe explicá-lo a partir de `extractWords`; (d) sabe dizer, para um caso concreto seu, qual das duas tools escolheria e por quê.
- **Troubleshooting** — `MemoryService` nulo no `launcher.Config`; memória vazia porque o seed rodou depois do launcher; a tool nunca é chamada (`Instruction` fraca); busca não acha por diferença de vocabulário (exercício 3, esperado).
- **Próximo lab** — `[Lab 05 — RAG fundamentos](../05-rag-fundamentos/README.md)`

- [ ] **Step 8: Solução do exercício 2 + commit**

`solucao/exercicio-2-preload/main.go` autocontido com `preloadmemorytool`. `solucao/README.md` com respostas de 1, 3 e 4.

```bash
go build ./labs/04-memoria-longo-prazo/... && go test ./labs/04-memoria-longo-prazo/
git add labs/04-memoria-longo-prazo/
git commit -m "feat(lab04): memória de longo prazo, loadmemorytool vs preloadmemorytool"
```

---

### Task 3: Lab 05, parte A — corpus SRE e chunking

A metade determinística do Lab 05. Nada aqui toca rede: são funções puras e um corpus versionado, e é o que torna o resto testável.

**Files:**
- Create: `labs/05-rag-fundamentos/corpus/runbook-checkout-latency.md`
- Create: `labs/05-rag-fundamentos/corpus/runbook-postgres-connection-pool.md`
- Create: `labs/05-rag-fundamentos/corpus/runbook-kafka-consumer-lag.md`
- Create: `labs/05-rag-fundamentos/corpus/postmortem-2026-03-auth-outage.md`
- Create: `labs/05-rag-fundamentos/corpus/postmortem-2026-05-checkout-deploy.md`
- Create: `labs/05-rag-fundamentos/corpus/runbook-certificate-rotation.md`
- Create: `labs/05-rag-fundamentos/rag/doc.go`
- Create: `labs/05-rag-fundamentos/rag/chunk.go`
- Create: `labs/05-rag-fundamentos/rag/chunk_test.go`
- Create: `labs/05-rag-fundamentos/rag/corpus.go`
- Create: `labs/05-rag-fundamentos/rag/corpus_test.go`

**Interfaces:**
- Consumes: nada.
- Produces — o pacote `rag`, que as Tasks 4 e 5 consomem:

```go
package rag // labs/05-rag-fundamentos/rag

// Document is one markdown file from the corpus.
type Document struct {
    ID     string // stable slug, derived from the filename
    Title  string // first H1 in the file, or the slug when absent
    Source string // path relative to the corpus root
    Body   string
}

// Chunk is a retrievable unit of text plus the metadata needed to cite it.
type Chunk struct {
    ID      string // "<DocID>#<index>", stable across runs
    DocID   string
    Title   string
    Section string // nearest enclosing markdown heading, "" at the top
    Text    string
    Source  string
}

// Chunker splits a document. Implementations must be deterministic: the same
// document must always produce the same chunks, in the same order, with the
// same IDs — otherwise re-ingesting duplicates the collection.
type Chunker interface {
    Name() string
    Chunk(doc Document) []Chunk
}

func NewFixedSizeChunker(size, overlap int) (Chunker, error) // runes, not bytes
func NewSectionChunker(maxRunes int) Chunker                 // splits on markdown headings

func LoadCorpus(dir string) ([]Document, error)
```

- [ ] **Step 1: Escrever o corpus**

Seis arquivos markdown de runbooks e postmortems SRE fictícios, em **inglês** (é o que o modelo vai ler e embutir), cada um com: um `# H1` de título, seções `##` (`Symptoms`, `Diagnosis`, `Mitigation`, `Root cause`, `Follow-up`), e conteúdo concreto — comandos, nomes de métrica, limiares numéricos. Entre 60 e 150 linhas cada.

Requisitos que o resto do lab depende:
- Devem existir **fatos distintivos e citáveis**: um número, um nome de índice, um flag exato que aparece em exatamente um documento. Os critérios de sucesso do lab e o golden set do Lab 12 se apoiam neles.
- Ao menos dois documentos devem tratar do **mesmo serviço** por causas diferentes, para que a busca tenha o que discriminar.
- Ao menos um par deve compartilhar vocabulário mas não a resposta (armadilha de busca densa ingênua) — matéria-prima do Lab 12.
- Os serviços devem ser os mesmos do `serviceFleet` do Lab 01 (`checkout-api`, `payments-worker`, `search-indexer`, `auth-gateway`), para o capstone poder amarrar tudo.

- [ ] **Step 2: Escrever o teste que falha**

`rag/chunk_test.go` e `rag/corpus_test.go` cobrindo, com tabelas:

*Chunking de tamanho fixo:*
- respeita o tamanho máximo em **runes**, não bytes (incluir um caso com acentuação/UTF-8 multibyte — se a implementação fatiar por byte, ela corta um rune ao meio e o teste pega);
- overlap real: chunk N+1 começa `overlap` runes antes do fim do N;
- `overlap >= size` é erro de construção, não silêncio;
- documento menor que `size` vira exatamente 1 chunk;
- documento vazio vira 0 chunks;
- determinismo: chamar duas vezes dá IDs idênticos.

*Chunking por seção:*
- quebra nos headings markdown e preenche `Section` com o heading mais próximo;
- texto antes do primeiro heading vira chunk com `Section` vazio;
- seção maior que `maxRunes` é subdividida em vez de estourar;
- não perde conteúdo: a concatenação dos textos dos chunks, normalizada, contém tudo que o documento tinha.

*Corpus:*
- `LoadCorpus` acha os 6 arquivos, extrai `Title` do primeiro `# H1`, e usa o slug do arquivo quando não há H1;
- ordem estável (ordenar por nome de arquivo — `filepath.WalkDir` já é lexicográfico, mas asseverar);
- diretório inexistente é erro.

**Invariante que vale um teste próprio para os dois chunkers:** nenhum chunk pode ser vazio ou só espaço em branco. Chunk vazio vira embedding degenerado e polui o índice silenciosamente.

- [ ] **Step 3: Rodar para ver falhar**

Run: `go test ./labs/05-rag-fundamentos/rag/` → FAIL com `undefined:`.

- [ ] **Step 4: Implementar `chunk.go` e `corpus.go`**

Fatiar sempre sobre `[]rune`. IDs no formato `fmt.Sprintf("%s#%d", doc.ID, i)`. `LoadCorpus` usa `os.ReadDir`/`filepath.WalkDir` filtrando `.md`, e resolve o diretório a partir de `labkit.RepoRoot()` quando o chamador passar caminho relativo — para o lab funcionar de qualquer cwd.

- [ ] **Step 5: Rodar para ver passar**

Run: `go test ./labs/05-rag-fundamentos/rag/ -v -cover`
Expected: PASS. Cobertura do pacote `rag` acima de 80% — é código puro, não há desculpa.

- [ ] **Step 6: Commit**

```bash
git add labs/05-rag-fundamentos/corpus/ labs/05-rag-fundamentos/rag/
git commit -m "feat(lab05): corpus SRE e estratégias de chunking testáveis"
```

---

### Task 4: Lab 05, parte B — embeddings, Qdrant e a interface Retriever

O pipeline que fala com o mundo. A interface `Retriever` é o produto principal: é ela que o Lab 12 estende e o Lab 19 consome.

**Files:**
- Create: `labs/05-rag-fundamentos/rag/embed.go`
- Create: `labs/05-rag-fundamentos/rag/retriever.go`
- Create: `labs/05-rag-fundamentos/rag/retriever_test.go`
- Create: `labs/05-rag-fundamentos/rag/qdrant.go`
- Modify: `go.mod`, `go.sum` (adicionar `github.com/qdrant/go-client v1.18.3`)

**Interfaces:**
- Consumes: `Document`, `Chunk`, `Chunker` da Task 3.
- Produces:

```go
// Embedder turns text into vectors. Separate from Retriever so the Lab 12
// hybrid retriever can reuse it, and so tests can fake it.
type Embedder interface {
    // Dimensions reports the vector width, needed to create the collection.
    Dimensions() int
    // EmbedDocuments embeds text destined for the index.
    EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error)
    // EmbedQuery embeds a search query. Gemini uses a different task type for
    // queries than for documents, and mixing them measurably degrades recall.
    EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

func NewGeminiEmbedder(ctx context.Context, model string, dims int) (Embedder, error)

// Result is one hit, with the score the backend reported. Scores are only
// comparable within a single backend and metric.
type Result struct {
    Chunk Chunk
    Score float32
}

// Retriever is the lab's own abstraction — the ADK Go has none. Everything
// downstream (the function tool, Lab 12's hybrid search, Lab 19) depends only
// on this, which is what makes the pgvector exercise a drop-in swap.
type Retriever interface {
    Retrieve(ctx context.Context, query string, topK int) ([]Result, error)
}

// Ingester is implemented by backends that can be populated. Kept separate
// from Retriever: reading and writing have different lifecycles, and Lab 19
// only ever writes.
type Ingester interface {
    EnsureCollection(ctx context.Context) error
    Ingest(ctx context.Context, chunks []Chunk) error
}

func NewQdrantStore(ctx context.Context, cfg QdrantConfig, emb Embedder) (*QdrantStore, error)

type QdrantConfig struct {
    Addr       string // "host:port", gRPC — default "localhost:6334"
    APIKey     string
    Collection string
}
// *QdrantStore implements both Retriever and Ingester.
```

- [ ] **Step 1: Confirmar a API do Qdrant antes de escrever uma linha**

```bash
cd /home/fabrizio/code/adk-go-labs
go get github.com/qdrant/go-client@v1.18.3
for s in Client.Upsert Client.Query Client.CreateCollection CreateCollection UpsertPoints QueryPoints PointStruct ScoredPoint VectorParams Distance NewValueString NewID NewIDNum; do
  echo "### $s"; go doc github.com/qdrant/go-client/qdrant.$s 2>&1 | head -20
done
```
Registrar no relatório as formas reais. **Se algo aqui divergir do desenho acima, a fonte vence** — ajustar o código e anotar a divergência.

- [ ] **Step 2: Escrever o teste que falha**

`rag/retriever_test.go` — o objetivo é testar **o contrato, sem rede**:

1. Um `fakeEmbedder` determinístico (vetor derivado por hash do texto, dimensão fixa) e um `sliceRetriever` in-memory que faz similaridade de cosseno sobre um slice de `Chunk`.
2. Uma função exportável de teste `RetrieverContract(t *testing.T, newRetriever func([]Chunk) Retriever)` que roda a mesma bateria contra qualquer implementação:
   - `topK` é respeitado (nunca devolve mais que `topK`);
   - resultados vêm ordenados por `Score` decrescente;
   - `topK` maior que o corpus devolve tudo, sem erro;
   - `topK <= 0` é erro;
   - query vazia é erro;
   - todo `Result.Chunk.ID` devolvido existe no corpus ingerido (não inventa);
   - buscar o texto exato de um chunk traz esse chunk em primeiro lugar.
3. `TestSliceRetriever_Contract` roda o contrato contra a implementação in-memory.

Essa função de contrato é o que torna o exercício do pgvector verificável: a solução roda a mesma bateria e ou passa, ou não é uma implementação válida.

Também testar `cosine` isoladamente: vetores idênticos → 1; ortogonais → 0; opostos → -1; comprimentos diferentes → erro; vetor zero → erro (e não NaN silencioso).

- [ ] **Step 3: Rodar para ver falhar** → `undefined:`.

- [ ] **Step 4: Implementar `embed.go`, `retriever.go`, `qdrant.go`**

`embed.go` — `geminiEmbedder` sobre `genai.Client.Models.EmbedContent`, com `TaskType: "RETRIEVAL_DOCUMENT"` na ingestão e `"RETRIEVAL_QUERY"` na busca, `OutputDimensionality` configurável, e **batching**: `EmbedContent` aceita `[]*Content`, então mandar em lotes (começar com 32) e comentar por que — uma chamada por chunk num corpus real é caro e lento.

`retriever.go` — a interface, `Result`, `cosine`, o `sliceRetriever` in-memory (que é útil de verdade: é o fallback quando o Qdrant não está de pé, e o veículo do teste de contrato).

`qdrant.go` — `QdrantStore` implementando `EnsureCollection` (idempotente: `CollectionExists` antes de `CreateCollection`), `Ingest` (embute em lotes, monta `PointStruct` com payload = metadados do chunk, `Upsert`) e `Retrieve` (embute a query, `Query`, remonta `Chunk` a partir do payload).

Ponto de atenção a comentar no código: o **ID do ponto**. O Qdrant aceita UUID ou uint64; o `Chunk.ID` é string tipo `doc#3`. Derivar um ID determinístico (hash) para que reingerir o mesmo corpus **atualize** em vez de duplicar, e guardar o `Chunk.ID` original no payload.

- [ ] **Step 5: Rodar os testes** → PASS, sem rede.

- [ ] **Step 6: Teste de integração com o Qdrant real, atrás de build tag**

Criar `rag/qdrant_integration_test.go` com `//go:build integration`, rodando o mesmo `RetrieverContract` contra um Qdrant de verdade, numa collection de nome único que é apagada no `t.Cleanup`. Deve pular com `t.Skip` se `QDRANT_URL` não estiver setado.

```bash
make infra-up
go test -tags=integration ./labs/05-rag-fundamentos/rag/ -v -run Qdrant
make infra-down
```
Expected: PASS. `make test` (sem a tag) continua não precisando de infra nem de rede.

- [ ] **Step 7: Commit**

```bash
git add go.mod go.sum labs/05-rag-fundamentos/rag/
git commit -m "feat(lab05): embedder Gemini, interface Retriever e store Qdrant"
```

---

### Task 5: Lab 05, parte C — o agente, o README e a solução pgvector

Fecha o lab: a busca vira tool, o README ensina, e o exercício final prova que a abstração vale.

**Files:**
- Create: `labs/05-rag-fundamentos/main.go`
- Create: `labs/05-rag-fundamentos/README.md`
- Create: `labs/05-rag-fundamentos/solucao/README.md`
- Create: `labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/pgvector.go`
- Create: `labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/pgvector_test.go`
- Create: `labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/main.go`

**Interfaces:**
- Consumes: todo o pacote `rag`.
- Produces: `searchRunbooks` — a `functiontool` que expõe um `rag.Retriever` ao modelo, com args `{query string, topK int}` e resultado carregando `title`, `section`, `source` e `text` de cada hit, para o agente poder **citar a fonte**.

- [ ] **Step 1: Escrever `main.go`**

- Cabeçalho didático em pt-BR: o ADK Go não tem abstração de vector store — isso não é lacuna, é escopo. RAG é pipeline de dados, não de agente. O que o ADK oferece é o ponto de entrada: uma tool.
- Subcomando de ingestão: `go run ./labs/05-rag-fundamentos ingest` carrega o corpus, aplica o chunker escolhido por env (`ADK_LAB_CHUNKER=fixed|section`), embute e faz upsert. Sair antes de subir o launcher.
- Sem esse subcomando, sobe o agente com a tool `search_runbooks`, cuja `Instruction` obriga a citar `source` e `section` de todo fato afirmado, e a dizer que não encontrou em vez de inventar.
- Fallback explícito: se o Qdrant não responder, falhar com mensagem que manda rodar `make infra-up` — não cair em silêncio para o `sliceRetriever`.

- [ ] **Step 2: Rodar o fluxo completo**

```bash
make infra-up
go run ./labs/05-rag-fundamentos ingest
printf 'como mitigo latência alta no checkout-api?\n' | make run-05
```
Expected: a resposta cita um fato distintivo do corpus (o número/flag do Step 1 da Task 3) e nomeia o arquivo de origem. Verificar contra o corpus, não no olho.

- [ ] **Step 3: Escrever o README**

Oito seções. Núcleo:
- **Conceitos** — aqui a tabela cita **duas** fontes: o ADK (`functiontool.New`, `tool.Tool`) e as libs externas (`genai.Models.EmbedContent`, `qdrant.Client.Query`), marcando claramente quais **não** fazem parte de `reference/adk-go`.
- **Teoria** — o pipeline completo, e por que cada decisão é uma decisão:

````markdown
```mermaid
flowchart TD
    subgraph ingest["ingestão (offline, subcomando 'ingest')"]
        C["corpus/*.md"] --> L["LoadCorpus"] --> CH["Chunker<br/>fixed vs section"]
        CH --> E1["Embedder<br/>TaskType=RETRIEVAL_DOCUMENT"]
        E1 --> U["Upsert no Qdrant<br/>ID determinístico = idempotente"]
    end
    subgraph query["consulta (online, por turno)"]
        Q["pergunta do usuário"] --> E2["Embedder<br/>TaskType=RETRIEVAL_QUERY"]
        E2 --> S["Query topK"] --> R["[]Result"]
    end
    U -.->|"mesma collection"| S
    R --> T["functiontool search_runbooks"] --> A["llmagent<br/>cita source e section"]
```
````

Discutir explicitamente: por que os `TaskType` diferem entre documento e query; por que o chunk carrega `Section` e `Source` (sem citação, RAG é alucinação com passos extras); e o trade-off tamanho-do-chunk (chunk grande = contexto mas ruído; pequeno = preciso mas perde o entorno).

- **Passo a passo** — `make infra-up` → `ingest` → perguntar → trocar `ADK_LAB_CHUNKER` → reingerir → comparar as respostas nas mesmas perguntas.
- **Exercícios** (4):
  1. *(fácil)* Rodar as mesmas 3 perguntas com `fixed` e com `section`. Onde cada um ganha? Escrever a conclusão a partir das respostas, não da intuição.
  2. *(médio)* Baixar o `topK` para 1 e subir para 20. Achar a pergunta que só acerta com `topK` alto e explicar por quê — é o argumento para o reranking do Lab 12.
  3. *(médio)* Usar `TaskType: "RETRIEVAL_DOCUMENT"` também na query (em vez de `RETRIEVAL_QUERY`) e medir a degradação nas mesmas perguntas.
  4. *(difícil — o exercício central)* Implementar `rag.Retriever` sobre **PostgreSQL + pgvector**, sem tocar em `main.go` nem na tool. A prova é rodar `RetrieverContract` contra a nova implementação e o agente continuar funcionando trocando uma linha de construção.
- **Critérios de sucesso** — (a) `go test ./labs/05-rag-fundamentos/...` passa sem infra; (b) com `-tags=integration` e Qdrant de pé, o contrato passa contra o Qdrant real; (c) o agente cita fatos do corpus com arquivo de origem; (d) reingerir duas vezes **não** duplica (conferir `Count` da collection); (e) o pgvector do exercício 4 passa no mesmo contrato.
- **Troubleshooting** — Qdrant fora do ar (`make infra-up`); dimensão da collection diferente da do embedder (apagar e recriar); reingestão duplicando (ID não determinístico); resposta genérica porque a ingestão nunca rodou; rate limit do embedder em corpus grande (batching); `TaskType` errado.
- **Próximo lab** — `[Lab 06 — Workflow agents clássicos](../06-workflow-agents/README.md)`

- [ ] **Step 4: Escrever a solução do exercício 4 (pgvector)**

`pgvector.go` implementando `rag.Retriever` e `rag.Ingester` sobre `pgx`, com a tabela criada no `EnsureCollection` (`CREATE EXTENSION IF NOT EXISTS vector`, coluna `vector(N)`, índice HNSW ou IVFFlat) e busca por `<=>`. `pgvector_test.go` roda `rag.RetrieverContract` atrás da tag `integration`, pulando sem `PGVECTOR_DSN`. `main.go` idêntico ao do lab, trocando só a construção do store.

Verificar de ponta a ponta:
```bash
make infra-up-pgvector
go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector ingest
go test -tags=integration ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/
printf 'como mitigo latência alta no checkout-api?\n' | go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector console
make infra-down
```

- [ ] **Step 5: Atualizar o `.env.example`**

Conferir que `QDRANT_URL` e `PGVECTOR_DSN` já estão lá (estão) e acrescentar `ADK_LAB_CHUNKER` e `ADK_LAB_EMBED_MODEL`, comentados, com explicação.

- [ ] **Step 6: Verificação e commit**

```bash
go build ./... && go vet ./... && go test ./... && golangci-lint run ./...
git add labs/05-rag-fundamentos/ .env.example
git commit -m "feat(lab05): tool de retrieval, README e solução pgvector do mesmo contrato"
```

---

### Task 6: Fechamento do módulo

**Files:**
- Modify: `README.md` (marcar 03–05 como implementados na trilha, se a tabela distingue)
- Modify: `PROGRESS.md`
- Modify: `CLAUDE.md` (acrescentar as perguntas de verificação dos Labs 03–05)

- [ ] **Step 1: Perguntas de verificação no CLAUDE.md**

Seguindo o padrão dos Labs 00–02, conceituais e não de sintaxe. Por exemplo:
- Lab 03: "Por que o mesmo valor de state volta como `[]string` do in-memory e `[]any` do SQLite?"; "O que exatamente é gravado quando um agente escreve no state — o valor ou um delta?"
- Lab 04: "Quando `preloadmemorytool` é a escolha errada?"; "Por que a busca do `memory.InMemoryService` erra 'p99 subiu' contra um documento que diz 'high latency'?"
- Lab 05: "Por que `TaskType` difere entre documento e query?"; "O que quebraria se o ID do ponto no Qdrant não fosse determinístico?"; "Que parte do pipeline você trocaria primeiro se a qualidade estivesse ruim?"

- [ ] **Step 2: Validação do módulo inteiro**

```bash
go build ./... && go vet ./... && go test ./... && golangci-lint run ./...
make infra-up && go test -tags=integration ./labs/05-rag-fundamentos/... ; make infra-down
git status --porcelain   # limpo
git ls-files | grep -E '^\.env$|^reference/|\.db$'   # vazio
```
Todo link relativo dos READMEs dos labs 00–06 tem de resolver.

- [ ] **Step 3: PROGRESS.md e commit**

Registrar labs 03–05 como implementados, o que a validação verificou, e toda divergência de API encontrada — em especial as do cliente Qdrant, que o Lab 12 vai reusar.

```bash
git add README.md PROGRESS.md CLAUDE.md
git commit -m "docs: fecha o módulo 2 e registra as perguntas de verificação dos labs 03-05"
```

---

## Notas de verificação

Registrar aqui toda divergência entre o que este plano assume e o que a fonte diz — especialmente a API do `qdrant/go-client`, que o Módulo 5 herda.

_(vazio até a Task 4 rodar)_

## Fora do escopo deste plano

- Busca híbrida, RRF, reranking e métricas — Módulo 5 (Lab 12), plano próprio.
- Grafos, roteamento, fan-out, HITL — Módulo 4.
- O `Retriever` deste lab é denso e puro. O Lab 12 o estende; não antecipar aqui.
