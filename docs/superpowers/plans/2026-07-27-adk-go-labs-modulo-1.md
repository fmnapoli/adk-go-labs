# adk-go-labs — Scaffold + Módulo 1 (Labs 00–02) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Criar o repositório de aprendizado `adk-go-labs` com scaffold completo (module, Makefile, docker-compose, docs raiz), os Labs 00–02 do Módulo 1 totalmente implementados (código + README + exercícios + soluções + testes) e os esqueletos de README dos Labs 03–19.

**Architecture:** Módulo Go único na raiz (`github.com/fmnapoli/adk-go-labs`). Cada lab é um `package main` independente em `labs/NN-nome/`, executável via `go run ./labs/NN-nome console`. Um pacote compartilhado `internal/labkit` concentra o boilerplate de `.env` + criação do modelo Gemini, usado a partir do Lab 01 — o Lab 00 faz tudo à mão de propósito, já que o setup é o que ele ensina. Soluções de exercícios vivem em `labs/NN-nome/solucao/` como pacotes `main` separados, para não poluir o lab principal. Testes cobrem só o que é determinístico sem LLM (parsing de `.env`, funções puras por trás das tools, forma dos schemas).

**Tech Stack:** Go 1.26.5 (forçado por `GOTOOLCHAIN=auto`), `google.golang.org/adk/v2 v2.1.0`, `google.golang.org/genai`, Gemini API (`gemini-flash-latest`), Docker Compose (Qdrant + pgvector, para módulos futuros), golangci-lint v2.

---

## Global Constraints

- **Module path:** `github.com/fmnapoli/adk-go-labs`
- **Go version:** `go 1.26.5` no `go.mod` (imposto por `google.golang.org/adk/v2@v2.1.0`, que exige `go >= 1.26.5`). O host tem 1.26.4; `GOTOOLCHAIN=auto` baixa 1.26.5 automaticamente.
- **ADK version:** `google.golang.org/adk/v2 v2.1.0` — travada. O clone de referência em `reference/adk-go` está no tag `v2.1.0` (commit `f4c7670`). Toda API citada deve existir nesse tag.
- **Idioma** (decidido pelo dono do repo em 2026-07-27; a regra é por **intenção**, não por arquivo):
  - **pt-BR** — READMEs, exercícios, troubleshooting, e os blocos de comentário que **ensinam**: o cabeçalho de cada `labs/NN-*/main.go`, as explicações de "por que o ADK faz X", os comentários que apontam para o código de referência. Nos labs, o comentário é a aula.
  - **inglês** — identificadores Go; doc comments idiomáticos em `internal/` (os que sairiam no godoc); comentários comuns de código em `internal/`; nomes de agentes e tools; e todo texto lido pelo LLM (`Instruction`, `Description`, tags `jsonschema`).
  - Consequência prática: `internal/labkit/*.go` é integralmente em inglês. `labs/NN-*/main.go` tem cabeçalho e comentários didáticos em pt-BR, com identificadores e strings de prompt em inglês.
- **Modelo padrão:** `gemini-flash-latest` (mesmo dos exemplos oficiais), sobrescrevível via `ADK_LAB_MODEL`.
- **Sem dependências de terceiros além do ADK e do que ele já arrasta.** O parser de `.env` é escrito à mão em `internal/labkit`. (Qdrant e pgvector entram só no Módulo 2, fora deste plano.)
- **Nenhuma API inventada.** Antes de escrever qualquer chamada, confirmar assinatura em `reference/adk-go/` no tag v2.1.0.
- **Estrutura obrigatória de cada README de lab**, nesta ordem exata: `## Objetivo`, `## Conceitos`, `## Teoria`, `## Passo a passo`, `## Exercícios`, `## Critérios de sucesso`, `## Troubleshooting`, `## Próximo lab`.
- **Esqueletos (Labs 03–19)** contêm apenas `## Objetivo` e `## Conceitos`.
- **Sem solução no mesmo arquivo do exercício.** Soluções só em `labs/NN-nome/solucao/`.
- **Duplicação em `solucao/` é intencional e aprovada** (decisão do dono do repo, 2026-07-27). Cada `solucao/*/main.go` é um `package main` autocontido que repete o setup do lab e muda só o trecho que o exercício pede, para rodar sozinho com `go run ./labs/NN-nome/solucao/exercicio-N-slug`. **Não** fatorar esse comum num helper compartilhado: o valor didático da solução é ser lida como um programa inteiro, de uma vez. Isto não se estende ao código do lab em si, onde duplicação é defeito normal.
- `.env` e `reference/` no `.gitignore` — nunca commitar.

## API de referência confirmada (v2.1.0)

Copiada verbatim do clone; usar exatamente estas assinaturas.

```go
// model/gemini/gemini.go:49
func NewModel(ctx context.Context, modelName string, cfg *genai.ClientConfig) (model.LLM, error)

// tool/functiontool/function.go:72,79
type Func[TArgs, TResults any] func(agent.Context, TArgs) (TResults, error)
func New[TArgs, TResults any](cfg Config, handler Func[TArgs, TResults]) (tool.Tool, error)

// tool/functiontool/function.go:37 — campos usados nos labs 00-02
type Config struct {
    Name         string
    Description  string
    InputSchema  *jsonschema.Schema // nil = inferido de TArgs por reflection
    OutputSchema *jsonschema.Schema // nil = inferido de TResults por reflection
    IsLongRunning bool
    RequireConfirmation bool
    RequireConfirmationProvider any
}

// tool/geminitool/google_search.go:28
type GoogleSearch struct{}   // valor, não ponteiro: geminitool.GoogleSearch{}

// agent/llmagent/llmagent.go:182 — campos usados nos labs 00-02
type Config struct {
    Name, Description, Instruction string
    Model        model.LLM
    Tools        []tool.Tool
    SubAgents    []agent.Agent
    InputSchema  *genai.Schema
    OutputSchema *genai.Schema
    OutputKey    string
    Mode         Mode // ModeChat (default) | ModeTask | ModeSingleTurn
    GenerateContentConfig *genai.GenerateContentConfig
}
func New(cfg Config) (agent.Agent, error)

// cmd/launcher/launcher.go:58
type Config struct {
    SessionService   session.Service
    ArtifactService  artifact.Service
    MemoryService    memory.Service
    AgentLoader      agent.Loader
    A2AOptions       []a2asrv.RequestHandlerOption
    PluginConfig     runner.PluginConfig
    TelemetryOptions []telemetry.Option
}

// cmd/launcher/full/full.go:31
func NewLauncher() launcher.Launcher   // console + web(webui,a2a,pubsub,eventarc,api)

// uso padrão (examples/quickstart/main.go)
l := full.NewLauncher()
err = l.Execute(ctx, config, os.Args[1:])   // subcomandos: "console", "web webui"
// em erro: l.CommandLineSyntax()

// agent/loader.go
func NewSingleLoader(a agent.Agent) agent.Loader
```

**Fato crítico do Lab 02** (confirmado em `internal/llminternal/basic_processor.go:53` e `internal/llminternal/outputschema_processor.go:98-110`): o comentário de `Config.OutputSchema` diz "agent can only reply and cannot use any tools", mas **a implementação v2.1.0 contradiz isso**. O caminho real é:

| Situação | O que o ADK faz |
|---|---|
| `OutputSchema` sem tools, `Mode != ModeTask` | Seta `req.Config.ResponseSchema` + `ResponseMIMEType: "application/json"` — structured output nativo |
| `OutputSchema` + tools, backend Gemini API | `needOutputSchemaProcessor` → `true`. Injeta a tool sintética `set_model_response` (schema = `OutputSchema`) + a instrução `instructionForProcessor`. Não seta `ResponseSchema` |
| `OutputSchema` + tools, backend Vertex AI e modelo `gemini-N.N` com N ≥ 2 | `CanUseOutputSchemaWithTools` → `true`. Suporte nativo, seta `ResponseSchema` |
| `Mode == ModeTask` | `OutputSchema` é ignorado no request; o valor estruturado sai nos args da tool automática `finish_task` |

Pegadinha adicional: `geminiModelVersionRegex = ^gemini-(\d+(\.\d+)?)` **não casa** `gemini-flash-latest`, então `IsGemini2OrAbove("gemini-flash-latest")` é `false` — ou seja, mesmo em Vertex AI esse alias cai no workaround da `set_model_response`.

---

### Task 1: Scaffold do módulo e `internal/labkit`

Fecha as dependências, prova que o ADK v2.1.0 compila no host, e entrega o pacote de boilerplate com teste.

**Files:**
- Modify: `go.mod` (já existe com `module github.com/fmnapoli/adk-go-labs`)
- Create: `go.sum` (via `go mod tidy`)
- Modify: `internal/labkit/labkit.go` (já escrito — revisar se compila)
- Create: `internal/labkit/labkit_test.go`
- Já criados, não mexer: `.gitignore`, `.env.example`

**Interfaces:**
- Consumes: nada.
- Produces:
  - `labkit.DefaultModel` — `const string = "gemini-flash-latest"`
  - `func labkit.LoadEnv() error` — sobe a árvore de diretórios até achar `.env`, carrega; variáveis já presentes no ambiente vencem; `.env` ausente não é erro
  - `func labkit.Model(ctx context.Context) (model.LLM, error)`
  - `func labkit.MustModel(ctx context.Context) model.LLM` — `os.Exit(1)` com mensagem em stderr
  - `func labkit.RepoRoot() (string, error)` — diretório que contém o `go.mod`

- [ ] **Step 1: Escrever o teste que falha**

Criar `internal/labkit/labkit_test.go`:

```go
package labkit

import (
	"os"
	"path/filepath"
	"testing"
)

// chdir move o processo para dir durante o teste. t.Chdir restaura no fim.
func writeEnv(t *testing.T, content string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Chdir(dir)
}

// clearEnv garante que a variável não está setada durante o teste E que o
// valor original volta no cleanup. t.Setenv registra a restauração; o
// Unsetenv logo em seguida deixa LoadEnv livre para carregar do arquivo.
func clearEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unsetenv %s: %v", key, err)
	}
}

func TestLoadEnv_ParsesKeyValue(t *testing.T) {
	writeEnv(t, "ADK_TEST_PLAIN=hello\n")
	clearEnv(t, "ADK_TEST_PLAIN")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_PLAIN"); got != "hello" {
		t.Errorf("ADK_TEST_PLAIN = %q, want %q", got, "hello")
	}
}

func TestLoadEnv_SkipsCommentsAndBlanks(t *testing.T) {
	writeEnv(t, "# comentário\n\n   \nADK_TEST_AFTER=ok\n")
	clearEnv(t, "ADK_TEST_AFTER")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_AFTER"); got != "ok" {
		t.Errorf("ADK_TEST_AFTER = %q, want %q", got, "ok")
	}
}

func TestLoadEnv_StripsQuotesAndExportPrefix(t *testing.T) {
	writeEnv(t, "export ADK_TEST_QUOTED=\"quoted value\"\n")
	clearEnv(t, "ADK_TEST_QUOTED")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_QUOTED"); got != "quoted value" {
		t.Errorf("ADK_TEST_QUOTED = %q, want %q", got, "quoted value")
	}
}

// O ambiente do processo tem precedência sobre o arquivo: permite
// `GOOGLE_API_KEY=... go run ./labs/01-tools console` sobrescrever o .env.
func TestLoadEnv_ProcessEnvWins(t *testing.T) {
	writeEnv(t, "ADK_TEST_PRECEDENCE=from_file\n")
	t.Setenv("ADK_TEST_PRECEDENCE", "from_shell")

	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() = %v, want nil", err)
	}
	if got := os.Getenv("ADK_TEST_PRECEDENCE"); got != "from_shell" {
		t.Errorf("ADK_TEST_PRECEDENCE = %q, want %q (env deve vencer o arquivo)", got, "from_shell")
	}
}

func TestLoadEnv_MissingFileIsNotAnError(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := LoadEnv(); err != nil {
		t.Fatalf("LoadEnv() sem .env = %v, want nil", err)
	}
}

func TestLoadEnv_MalformedLineIsAnError(t *testing.T) {
	writeEnv(t, "isto nao tem sinal de igual\n")
	if err := LoadEnv(); err == nil {
		t.Fatal("LoadEnv() = nil, want erro para linha sem '='")
	}
}

func TestModel_NoCredentials(t *testing.T) {
	t.Chdir(t.TempDir()) // sem .env
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "")

	if _, err := Model(t.Context()); err == nil {
		t.Fatal("Model() = nil erro, want erro explicando credenciais ausentes")
	}
}
```

> Nota sobre `t.Chdir`: `LoadEnv` procura o `.env` subindo a partir do cwd. Como `t.TempDir()` fica sob `/tmp`, não há `.env` do repo acima dele — o teste fica isolado. `t.Chdir` marca o teste como não-paralelo automaticamente.

- [ ] **Step 2: Rodar o teste para ver falhar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./internal/labkit/`
Expected: FAIL na compilação — `missing go.sum entry` para `google.golang.org/genai` e demais deps do ADK (o `go mod tidy` ainda não rodou).

- [ ] **Step 3: Resolver as dependências**

```bash
cd /home/fabrizio/code/adk-go-labs
go mod tidy
```

Não editar `internal/labkit/labkit.go` — ele já está escrito. Se `go mod tidy` reclamar que nenhum pacote importa o ADK, é porque só `labkit` importa; isso é suficiente.

- [ ] **Step 4: Rodar os testes para ver passar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./internal/labkit/ -v`
Expected: PASS em todos os 7 testes. `go.mod` deve conter `require google.golang.org/adk/v2 v2.1.0` (sem `// indirect`) e `google.golang.org/genai`.

- [ ] **Step 5: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add go.mod go.sum .gitignore .env.example internal/labkit/
git commit -m "chore: scaffold do módulo com adk-go v2.1.0 e internal/labkit"
```

---

### Task 2: Lab 00 — Setup e quickstart

Primeiro agente rodando. Tudo explícito, sem `labkit`: o objetivo do lab É o wiring.

**Files:**
- Create: `labs/00-setup/main.go`
- Create: `labs/00-setup/README.md`
- Create: `labs/00-setup/solucao/exercicio-1-persona/main.go`
- Create: `labs/00-setup/solucao/exercicio-3-vertex/main.go`
- Create: `labs/00-setup/solucao/README.md`

Os exercícios 2 e 4 são de diagnóstico, não de código: as respostas ficam em prosa no `solucao/README.md`, sem diretório próprio. Por isso a numeração dos diretórios pula de 1 para 3.

**Interfaces:**
- Consumes: nada (deliberadamente não usa `labkit`).
- Produces: nada consumido por labs posteriores. Estabelece o padrão de `main.go` que os Labs 01+ encurtam.

- [ ] **Step 1: Escrever `labs/00-setup/main.go`**

```go
// Lab 00 — Setup e quickstart.
//
// Este é o único lab que faz o setup à mão. Do Lab 01 em diante,
// internal/labkit encapsula as linhas de .env + gemini.NewModel para que
// cada main.go mostre só o conceito novo. Aqui o wiring É o conteúdo.
//
//	go run ./labs/00-setup console
//	go run ./labs/00-setup web webui
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model/gemini"
)

func main() {
	ctx := context.Background()

	// 1. Credenciais. O ADK não lê .env sozinho — quem carrega é você.
	//    Aqui exigimos a variável já exportada no ambiente para deixar o
	//    contrato explícito; `make run-00` faz o `set -a; . ./.env` por você.
	apiKey := os.Getenv("GOOGLE_API_KEY")
	if apiKey == "" {
		log.Fatal("GOOGLE_API_KEY não definida.\n" +
			"  cp .env.example .env  # e preencha a chave do AI Studio\n" +
			"  make run-00           # o Makefile exporta o .env por você")
	}

	// 2. O modelo. gemini.NewModel devolve um model.LLM — a interface que o
	//    agente consome. Trocar Gemini por outro backend é trocar esta linha.
	model, err := gemini.NewModel(ctx, "gemini-flash-latest", &genai.ClientConfig{
		APIKey: apiKey,
	})
	if err != nil {
		log.Fatalf("failed to create model: %v", err)
	}

	// 3. O agente. Um LlmAgent é: um modelo + uma instrução + (opcionalmente)
	//    tools e sub-agentes. Sem tools, ele é um chat com personalidade fixa.
	//
	//    Name  — identificador único na árvore de agentes. Não pode ser "user".
	//    Description — lida por OUTROS agentes para decidir delegação (Lab 16).
	//    Instruction — o system prompt. É um template: {chave} é resolvido
	//                  contra o session state em runtime (Lab 03).
	a, err := llmagent.New(llmagent.Config{
		Name:        "adk_tutor",
		Model:       model,
		Description: "Explains Google ADK for Go concepts to a senior platform engineer.",
		Instruction: "You are a concise tutor for the Google Agent Development Kit (ADK) for Go v2. " +
			"The user is a senior platform engineer fluent in Go and Kubernetes: never explain Go itself. " +
			"Answer in Brazilian Portuguese. Prefer naming the exact ADK package and symbol over prose. " +
			"If you are not sure an API exists in adk/v2, say so instead of guessing.",
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	// 4. O launcher. full.NewLauncher() traz console + web (webui, REST API,
	//    A2A, pubsub, eventarc). Ele consome os args da linha de comando para
	//    decidir COMO servir o agente — o agente em si não muda.
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(a),
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Compilar e rodar**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
go vet ./labs/00-setup/
set -a && . ./.env && set +a
echo "Qual pacote do adk/v2 tem o launcher de console?" | go run ./labs/00-setup console
```
Expected: `go vet` silencioso; a execução imprime uma resposta do modelo citando `cmd/launcher/console`. Sem `.env`, a mensagem de erro do Step 1 aparece.

- [ ] **Step 3: Escrever `labs/00-setup/README.md`**

Seções obrigatórias, nesta ordem. Conteúdo:

- **Objetivo** — um parágrafo: sair do zero até um agente respondendo no console e na Web UI, entendendo as quatro peças (`model.LLM`, `llmagent`, `launcher.Config`, `Launcher`) e onde as credenciais entram.
- **Conceitos** — tabela com: `model/gemini.NewModel` → `reference/adk-go/model/gemini/gemini.go:49`; `agent/llmagent.New` + `Config` → `reference/adk-go/agent/llmagent/llmagent.go:182`; `agent.NewSingleLoader` → `reference/adk-go/agent/loader.go`; `cmd/launcher.Config` → `reference/adk-go/cmd/launcher/launcher.go:58`; `cmd/launcher/full.NewLauncher` → `reference/adk-go/cmd/launcher/full/full.go:31`. Mais o exemplo oficial equivalente: `reference/adk-go/examples/quickstart/main.go`.
- **Teoria** — explicar que o `Launcher` é uma camada de transporte plugável sobre o mesmo `agent.Agent`, e que `Instruction` é template resolvido contra session state. Incluir este Mermaid:

````markdown
```mermaid
flowchart LR
    ENV[".env<br/>GOOGLE_API_KEY"] --> M["gemini.NewModel<br/>→ model.LLM"]
    M --> A["llmagent.New<br/>→ agent.Agent"]
    A --> SL["agent.NewSingleLoader"]
    SL --> C["launcher.Config"]
    C --> L["full.NewLauncher()"]
    L -->|"arg: console"| CON["REPL no terminal"]
    L -->|"arg: web webui"| WEB["Web UI :8080"]
```
````

- **Passo a passo** — 1) `cp .env.example .env` e preencher `GOOGLE_API_KEY` (link do AI Studio); 2) `make setup` valida Go 1.26+ e a chave e clona a referência; 3) `make run-00` → REPL; 4) `make run-00 ARGS="web webui"` e abrir a URL impressa; 5) ler `main.go` de cima a baixo mapeando cada bloco numerado no diagrama.
- **Exercícios** (4, em ordem crescente):
  1. *(fácil)* Mudar o `Instruction` para o agente recusar qualquer pergunta que não seja sobre ADK Go, e verificar a recusa. Depois remover a frase de recusa e observar a diferença — a instrução é o único controle aqui.
  2. *(médio)* Trocar `gemini-flash-latest` por um alias inválido (`gemini-nao-existe`) e classificar: o erro aparece em `NewModel` ou na primeira chamada? Explicar por quê a partir de `gemini.go:49-81`.
  3. *(médio)* Fazer o lab funcionar via **Vertex AI** em vez de API key: `GOOGLE_GENAI_USE_VERTEXAI=true` + `GOOGLE_CLOUD_PROJECT` + `GOOGLE_CLOUD_LOCATION` e `gcloud auth application-default login`. Dica: o que se passa para `cfg` quando a autenticação vem do ambiente?
  4. *(difícil)* Substituir `full.NewLauncher()` por `prod.NewLauncher()` (ver `reference/adk-go/cmd/launcher/prod/`). O que deixa de funcionar? Por que um binário de produção não deveria embarcar a Web UI?
- **Critérios de sucesso** — (a) `make run-00` responde a uma pergunta sobre ADK no terminal; (b) `ARGS="web webui"` serve a UI e a conversa aparece no navegador; (c) você consegue apontar, sem olhar o README, qual linha do `main.go` decide *o que* o agente é e qual decide *como* ele é servido; (d) rodar sem `GOOGLE_API_KEY` produz a mensagem de erro, não um panic.
- **Troubleshooting** — tabela erro → causa:
  - `GOOGLE_API_KEY não definida` → `.env` não foi exportado; use `make run-00` ou `set -a && . ./.env && set +a`.
  - `go: ... requires go >= 1.26.5` → `GOTOOLCHAIN` está fixo; use `GOTOOLCHAIN=auto`.
  - `Error 400 ... API key not valid` → chave errada ou de projeto sem a Generative Language API habilitada.
  - `Error 404 ... models/... is not found` → alias de modelo inválido (exercício 2).
  - `unknown command "consle"` → subcomando do launcher digitado errado; `go run ./labs/00-setup help` lista os válidos.
  - Web UI abre em branco → confira a porta impressa no log; o webui sobe junto do `web`, o subcomando é `web webui`.
- **Próximo lab** — `[Lab 01 — Tools](../01-tools/README.md)`

- [ ] **Step 4: Escrever as soluções**

`labs/00-setup/solucao/README.md`: aviso de "só leia depois de tentar" + índice apontando qual arquivo resolve qual exercício, e resposta em prosa dos exercícios 2 e 4 (que são de diagnóstico, não de código).

Resposta do exercício 2 a documentar: `gemini.NewModel` só constrói o `genai.Client` e guarda o nome (`gemini.go:49-81`) — não valida o modelo contra o serviço. Logo o erro é `404 models/gemini-nao-existe is not found` **na primeira chamada**, não na construção.

Resposta do exercício 4 a documentar: `prod.NewLauncher()` embarca apenas REST API e A2A — sem console e sem Web UI. Um binário de produção que embarca a UI expande superfície de ataque e peso de imagem sem servir a nenhum caso de uso do runtime.

`labs/00-setup/solucao/exercicio-1-persona/main.go`: variante do lab com o `Instruction` do exercício 1 (recusa fora de escopo) — pacote `main` próprio, compila isolado.

`labs/00-setup/solucao/exercicio-3-vertex/main.go`: variante que escolhe o `*genai.ClientConfig` conforme o backend:

```go
	var cfg *genai.ClientConfig
	if os.Getenv("GOOGLE_GENAI_USE_VERTEXAI") == "true" {
		// Nil: o genai.Client lê GOOGLE_CLOUD_PROJECT, GOOGLE_CLOUD_LOCATION
		// e as Application Default Credentials do ambiente sozinho.
		cfg = nil
	} else {
		cfg = &genai.ClientConfig{APIKey: os.Getenv("GOOGLE_API_KEY")}
	}
	model, err := gemini.NewModel(ctx, "gemini-flash-latest", cfg)
```

- [ ] **Step 5: Verificar que tudo compila**

Run: `cd /home/fabrizio/code/adk-go-labs && go build ./labs/00-setup/...`
Expected: sem saída.

- [ ] **Step 6: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add labs/00-setup/
git commit -m "feat(lab00): setup e quickstart com launcher console e web"
```

---

### Task 3: Lab 01 — Tools

`functiontool` tipado, `geminitool.GoogleSearch`, e a restrição real de combinar os dois.

**Files:**
- Create: `labs/01-tools/main.go`
- Create: `labs/01-tools/sre.go`
- Create: `labs/01-tools/sre_test.go`
- Create: `labs/01-tools/README.md`
- Create: `labs/01-tools/solucao/README.md`
- Create: `labs/01-tools/solucao/exercicio-3-search-agenttool/main.go`

**Interfaces:**
- Consumes: `labkit.MustModel(ctx)` da Task 1.
- Produces (usados pelos testes e pelas soluções deste lab, e reaproveitados conceitualmente no Lab 19):
  - `type ErrorBudgetArgs struct { SLOTarget float64; TotalRequests int; FailedRequests int }`
  - `type ErrorBudgetResult struct { Availability, BudgetTotal, BudgetConsumed, BudgetRemainingPct float64; Breached bool }`
  - `func computeErrorBudget(ErrorBudgetArgs) (ErrorBudgetResult, error)` — função pura, sem `agent.Context`
  - `type ServiceStatusArgs struct { Service string }`
  - `type ServiceStatusResult struct { Service, Status, Region string; ErrorRatePct float64; Found bool }`
  - `func lookupServiceStatus(ServiceStatusArgs) ServiceStatusResult` — função pura sobre um mapa fixo

- [ ] **Step 1: Escrever o teste que falha**

Criar `labs/01-tools/sre_test.go`. A lição de design aqui: **a lógica da tool é uma função pura testável; o `functiontool` é só o adaptador**. Isso é o que torna o lab testável sem LLM.

```go
package main

import (
	"math"
	"testing"
)

func TestComputeErrorBudget(t *testing.T) {
	tests := []struct {
		name           string
		args           ErrorBudgetArgs
		wantAvail      float64
		wantRemaining  float64
		wantBreached   bool
		wantErr        bool
	}{
		{
			name:          "budget pela metade",
			args:          ErrorBudgetArgs{SLOTarget: 99.0, TotalRequests: 10000, FailedRequests: 50},
			wantAvail:     99.5,
			wantRemaining: 50.0, // orçamento de 1% = 100 reqs; gastou 50
			wantBreached:  false,
		},
		{
			name:          "budget intacto",
			args:          ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 100000, FailedRequests: 0},
			wantAvail:     100.0,
			wantRemaining: 100.0,
			wantBreached:  false,
		},
		{
			name:          "budget estourado",
			args:          ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 10000, FailedRequests: 50},
			wantAvail:     99.5,
			wantRemaining: -400.0, // orçamento de 0.1% = 10 reqs; gastou 50
			wantBreached:  true,
		},
		{
			name:    "total de requests zero",
			args:    ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 0, FailedRequests: 0},
			wantErr: true,
		},
		{
			name:    "falhas maiores que o total",
			args:    ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 100, FailedRequests: 101},
			wantErr: true,
		},
		{
			name:    "SLO fora de (0,100)",
			args:    ErrorBudgetArgs{SLOTarget: 100, TotalRequests: 100, FailedRequests: 1},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := computeErrorBudget(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("computeErrorBudget(%+v) = %+v, nil; want erro", tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("computeErrorBudget(%+v) = erro %v; want nil", tc.args, err)
			}
			if math.Abs(got.Availability-tc.wantAvail) > 1e-9 {
				t.Errorf("Availability = %v, want %v", got.Availability, tc.wantAvail)
			}
			if math.Abs(got.BudgetRemainingPct-tc.wantRemaining) > 1e-9 {
				t.Errorf("BudgetRemainingPct = %v, want %v", got.BudgetRemainingPct, tc.wantRemaining)
			}
			if got.Breached != tc.wantBreached {
				t.Errorf("Breached = %v, want %v", got.Breached, tc.wantBreached)
			}
		})
	}
}

func TestLookupServiceStatus(t *testing.T) {
	if got := lookupServiceStatus(ServiceStatusArgs{Service: "checkout-api"}); !got.Found {
		t.Errorf("lookupServiceStatus(checkout-api).Found = false, want true")
	}
	// Case-insensitive: o LLM não garante a caixa que vai mandar.
	if got := lookupServiceStatus(ServiceStatusArgs{Service: "CHECKOUT-API"}); !got.Found {
		t.Errorf("lookupServiceStatus(CHECKOUT-API).Found = false, want true (lookup deve ser case-insensitive)")
	}
	got := lookupServiceStatus(ServiceStatusArgs{Service: "servico-inexistente"})
	if got.Found {
		t.Errorf("lookupServiceStatus(inexistente).Found = true, want false")
	}
	// Contrato importante: serviço desconhecido devolve Found=false, NÃO um
	// erro. Erro de tool vira turno de erro pro LLM; Found=false é um fato
	// que ele sabe interpretar e comunicar.
	if got.Status != "" {
		t.Errorf("Status = %q, want vazio para serviço desconhecido", got.Status)
	}
}
```

- [ ] **Step 2: Rodar o teste para ver falhar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./labs/01-tools/`
Expected: FAIL — `undefined: ErrorBudgetArgs`, `undefined: computeErrorBudget`, `undefined: lookupServiceStatus`.

- [ ] **Step 3: Escrever `labs/01-tools/sre.go`**

```go
package main

import (
	"fmt"
	"strings"
)

// ErrorBudgetArgs são os parâmetros da tool compute_error_budget.
//
// As tags `json` viram os nomes dos campos no schema que o functiontool
// infere por reflection, e é por esses nomes que o LLM preenche os args.
// As tags `jsonschema` viram as descrições no schema — é a única
// documentação que o modelo enxerga, então escreva para ele, não para você.
type ErrorBudgetArgs struct {
	SLOTarget      float64 `json:"sloTarget" jsonschema:"Availability SLO target in percent, exclusive range (0,100). Example: 99.9"`
	TotalRequests  int     `json:"totalRequests" jsonschema:"Total requests observed in the window"`
	FailedRequests int     `json:"failedRequests" jsonschema:"Requests that failed the SLI in the same window"`
}

// ErrorBudgetResult é o que a tool devolve ao modelo.
type ErrorBudgetResult struct {
	Availability       float64 `json:"availabilityPct"`
	BudgetTotal        float64 `json:"budgetTotalRequests"`
	BudgetConsumed     float64 `json:"budgetConsumedRequests"`
	BudgetRemainingPct float64 `json:"budgetRemainingPct"`
	Breached           bool    `json:"breached"`
}

// computeErrorBudget é uma função pura: nada de agent.Context, nada de rede.
// Essa separação é o ponto do lab — o functiontool é só um adaptador em cima
// dela, e é ela que os testes exercitam.
func computeErrorBudget(args ErrorBudgetArgs) (ErrorBudgetResult, error) {
	if args.SLOTarget <= 0 || args.SLOTarget >= 100 {
		return ErrorBudgetResult{}, fmt.Errorf("sloTarget must be in the open interval (0,100), got %v", args.SLOTarget)
	}
	if args.TotalRequests <= 0 {
		return ErrorBudgetResult{}, fmt.Errorf("totalRequests must be > 0, got %d", args.TotalRequests)
	}
	if args.FailedRequests < 0 || args.FailedRequests > args.TotalRequests {
		return ErrorBudgetResult{}, fmt.Errorf("failedRequests must be in [0,%d], got %d", args.TotalRequests, args.FailedRequests)
	}

	total := float64(args.TotalRequests)
	failed := float64(args.FailedRequests)

	availability := (total - failed) / total * 100
	budgetTotal := total * (100 - args.SLOTarget) / 100

	return ErrorBudgetResult{
		Availability:       availability,
		BudgetTotal:        budgetTotal,
		BudgetConsumed:     failed,
		BudgetRemainingPct: (budgetTotal - failed) / budgetTotal * 100,
		Breached:           failed > budgetTotal,
	}, nil
}

// ServiceStatusArgs são os parâmetros da tool get_service_status.
type ServiceStatusArgs struct {
	Service string `json:"service" jsonschema:"Service name, e.g. checkout-api, payments-worker, search-indexer"`
}

// ServiceStatusResult é o retorno da tool. Found distingue "não achei" de
// "achei e está saudável" — sem esse campo o modelo alucina o status.
type ServiceStatusResult struct {
	Service      string  `json:"service"`
	Status       string  `json:"status,omitempty"`
	Region       string  `json:"region,omitempty"`
	ErrorRatePct float64 `json:"errorRatePct,omitempty"`
	Found        bool    `json:"found"`
}

// serviceFleet substitui uma consulta real a Prometheus/status page. Nos labs
// de RAG (05+) esse mapa vira uma busca vetorial de verdade.
var serviceFleet = map[string]ServiceStatusResult{
	"checkout-api":    {Service: "checkout-api", Status: "degraded", Region: "sa-east-1", ErrorRatePct: 4.2, Found: true},
	"payments-worker": {Service: "payments-worker", Status: "healthy", Region: "sa-east-1", ErrorRatePct: 0.01, Found: true},
	"search-indexer":  {Service: "search-indexer", Status: "healthy", Region: "us-east-1", ErrorRatePct: 0.3, Found: true},
	"auth-gateway":    {Service: "auth-gateway", Status: "outage", Region: "sa-east-1", ErrorRatePct: 71.5, Found: true},
}

// lookupServiceStatus devolve Found=false para serviço desconhecido em vez de
// erro. Um erro de tool vira um turno de erro que o modelo tende a repetir;
// um fato negativo ele sabe comunicar ("não encontrei esse serviço").
func lookupServiceStatus(args ServiceStatusArgs) ServiceStatusResult {
	if s, ok := serviceFleet[strings.ToLower(strings.TrimSpace(args.Service))]; ok {
		return s
	}
	return ServiceStatusResult{Service: args.Service, Found: false}
}
```

- [ ] **Step 4: Rodar os testes para ver passar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./labs/01-tools/ -v`
Expected: PASS em `TestComputeErrorBudget` (6 subtestes) e `TestLookupServiceStatus`.

- [ ] **Step 5: Escrever `labs/01-tools/main.go`**

```go
// Lab 01 — Tools.
//
// Um agente sem tools só sabe o que estava no treino. Uma tool é uma função Go
// tipada que o modelo pode escolher chamar: o ADK infere o JSON Schema dos
// parâmetros por reflection sobre TArgs e devolve o resultado como TResults.
//
//	go run ./labs/01-tools console
//
// Perguntas para experimentar no REPL:
//   - "checkout-api está de pé?"                       → 1 tool
//   - "com SLO de 99.9%, 10000 reqs e 50 falhas, estourei o budget?" → 1 tool
//   - "o auth-gateway está fora; calcule o budget com 99.9%, 5000 reqs
//      e a taxa de erro que você encontrar"            → 2 tools em sequência
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx) // .env + gemini.NewModel — ver Lab 00

	// functiontool.New[TArgs, TResults] infere os dois schemas por reflection.
	// A assinatura do handler é fixa: func(agent.Context, TArgs) (TResults, error).
	// O agent.Context traz session state, artifacts e memória — nada disso é
	// usado aqui (Labs 03 e 04), então descartamos com _.
	errorBudgetTool, err := functiontool.New(functiontool.Config{
		Name: "compute_error_budget",
		Description: "Computes the remaining error budget for a service given an availability " +
			"SLO target and the observed request counts in a time window.",
	}, func(_ agent.Context, args ErrorBudgetArgs) (ErrorBudgetResult, error) {
		return computeErrorBudget(args)
	})
	if err != nil {
		log.Fatalf("failed to create compute_error_budget tool: %v", err)
	}

	statusTool, err := functiontool.New(functiontool.Config{
		Name: "get_service_status",
		Description: "Looks up the current operational status, region and error rate of a " +
			"service in the fleet. Returns found=false when the service is unknown.",
	}, func(_ agent.Context, args ServiceStatusArgs) (ServiceStatusResult, error) {
		return lookupServiceStatus(args), nil
	})
	if err != nil {
		log.Fatalf("failed to create get_service_status tool: %v", err)
	}

	// Duas tools no mesmo agente. Quem decide se chama alguma, qual, e em que
	// ordem, é o modelo — guiado pelo Description de cada tool e pelo
	// Instruction do agente. Não há grafo aqui: o Módulo 4 é que torna essa
	// ordem explícita e determinística.
	a, err := llmagent.New(llmagent.Config{
		Name:        "sre_assistant",
		Model:       model,
		Description: "Answers SRE questions about fleet status and error budgets.",
		Instruction: "You are an SRE assistant. " +
			"Always call get_service_status before making any claim about a service's health; " +
			"never guess a status. " +
			"Call compute_error_budget whenever the user asks about error budget, SLO burn or " +
			"whether an SLO was breached — do not do the arithmetic yourself. " +
			"If get_service_status returns found=false, say the service is unknown and list the " +
			"services you do know about. " +
			"Answer in Brazilian Portuguese, briefly.",
		Tools: []tool.Tool{errorBudgetTool, statusTool},
	})
	if err != nil {
		log.Fatalf("failed to create agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(a)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
```

- [ ] **Step 6: Rodar o lab de ponta a ponta**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
go vet ./labs/01-tools/
echo "o auth-gateway está de pé?" | go run ./labs/01-tools console
```
Expected: a resposta menciona `outage`, `sa-east-1` e ~71.5% de erro — números que só existem no `serviceFleet`, provando que a tool foi chamada.

- [ ] **Step 7: Escrever `labs/01-tools/README.md`**

- **Objetivo** — um parágrafo: transformar funções Go tipadas em capacidades do modelo com `functiontool.New`, entender que o schema vem de reflection sobre `TArgs`/`TResults`, ver o modelo escolher entre múltiplas tools, e descobrir por que `geminitool.GoogleSearch` não convive com function tools no mesmo agente.
- **Conceitos** — tabela: `functiontool.New` / `functiontool.Config` / `functiontool.Func` → `reference/adk-go/tool/functiontool/function.go:37,72,79`; `tool.Tool` (a interface: `Name`, `Description`, `IsLongRunning`, `ProcessRequest`) → `reference/adk-go/tool/tool.go`; `geminitool.GoogleSearch` → `reference/adk-go/tool/geminitool/google_search.go:28`; `agenttool.New` → `reference/adk-go/tool/agenttool/`. Exemplo oficial: `reference/adk-go/examples/tools/multipletools/main.go`.
- **Teoria** — como o schema é inferido (`resolvedSchema[T]` em `function.go:267`, tags `json` viram nomes, tags `jsonschema` viram descrições), por que `TArgs` precisa ser struct ou map (`function.go:83-89`), e o loop de tool calling. Mermaid:

````markdown
```mermaid
sequenceDiagram
    participant U as Usuário
    participant A as llmagent (sre_assistant)
    participant M as Gemini
    participant T as functiontool

    U->>A: "o auth-gateway está de pé?"
    A->>M: request + declarations das 2 tools
    M-->>A: FunctionCall get_service_status{service:"auth-gateway"}
    A->>T: Run(ctx, args) → lookupServiceStatus
    T-->>A: {status:"outage", errorRatePct:71.5, found:true}
    A->>M: request + FunctionResponse
    M-->>A: texto final
    A-->>U: "auth-gateway está em outage (71.5% de erro)"
```
````

Explicar também o trade-off de erro vs. campo `found`: um `error` retornado pelo handler vira um turno de erro; um resultado com `found:false` é um fato que o modelo comunica bem.

- **Passo a passo** — 1) ler `sre.go` e notar que nada ali importa o ADK; 2) `go test ./labs/01-tools/` — a lógica é testável sem LLM; 3) ler `main.go` e mapear cada `functiontool.New` para a função pura; 4) `make run-01` e rodar as três perguntas do comentário do `main.go`; 5) observar no output do console qual tool foi chamada em cada caso.
- **Exercícios** (4):
  1. *(fácil)* Adicionar uma terceira tool `list_services` (sem argumentos além de um struct vazio) que devolve os nomes do `serviceFleet`. Dica: `TArgs` **precisa** ser struct ou map — descubra em `function.go:83-89` o que acontece se você tentar `struct{}{}` vs. um tipo nomeado vazio. Escreva o teste da função pura antes.
  2. *(médio)* Piorar de propósito o `Description` de `compute_error_budget` para `"does math"` e as tags `jsonschema` para strings vazias. Rode as mesmas três perguntas. Documente em que ponto o modelo passa a errar os argumentos. Conclusão a escrever no `PROGRESS.md`: a descrição da tool é prompt, não comentário.
  3. *(médio)* Adicionar `geminitool.GoogleSearch{}` ao slice `Tools` junto das duas function tools e rodar. Você vai receber um erro da API. Diagnostique e contorne usando o padrão de `examples/tools/multipletools/main.go`: um sub-agente só de busca exposto ao root via `agenttool.New`.
  4. *(difícil)* Fazer `computeErrorBudget` devolver erro para `totalRequests == 0` (já devolve) e observar como esse erro chega ao modelo. Depois trocar por um `ErrorBudgetResult` com um campo `Error string` preenchido. Compare os dois comportamentos na conversa: em qual deles o modelo se recupera melhor? Por quê?
- **Critérios de sucesso** — (a) `go test ./labs/01-tools/` passa; (b) perguntar sobre `auth-gateway` produz números do `serviceFleet`, não inventados; (c) a pergunta encadeada dispara duas tools na ordem certa; (d) você consegue explicar por que o handler recebe `agent.Context` mesmo sem usá-lo; (e) o exercício 3 roda com search + function tools convivendo via `agenttool`.
- **Troubleshooting**:
  - `input must be a struct or a map ... invalid argument` → `TArgs` é primitivo; ver `function.go:83-89`.
  - `Tool use with function calling is unsupported` (400 da API) → `GoogleSearch` no mesmo agente que function tools; exercício 3.
  - O modelo responde sem chamar a tool → `Description` fraca ou `Instruction` não obriga; exercício 2 é justamente isso.
  - O modelo chama a tool com o argumento na caixa errada → por isso `lookupServiceStatus` normaliza com `strings.ToLower`.
  - `failed to infer input schema` → tipo não serializável em `TArgs` (canal, func, `any`).
- **Próximo lab** — `[Lab 02 — Instructions e structured output](../02-instructions-output/README.md)`

- [ ] **Step 8: Escrever a solução do exercício 3**

`labs/01-tools/solucao/exercicio-3-search-agenttool/main.go` — root agent com dois sub-agentes expostos como tools, seguindo `examples/tools/multipletools/main.go`:

```go
	searchAgent, err := llmagent.New(llmagent.Config{
		Name:        "search_agent",
		Model:       model,
		Description: "Searches the public web.",
		Instruction: "You are a Google Search specialist. Return facts with their sources.",
		Tools:       []tool.Tool{geminitool.GoogleSearch{}},
	})
	// ... sreAgent com as duas function tools ...
	root, err := llmagent.New(llmagent.Config{
		Name:  "root_agent",
		Model: model,
		Instruction: "Use sre_agent for anything about our own fleet status or error budgets. " +
			"Use search_agent only for public information (CVEs, vendor status pages, docs).",
		Tools: []tool.Tool{agenttool.New(searchAgent, nil), agenttool.New(sreAgent, nil)},
	})
```

`labs/01-tools/solucao/README.md` — aviso de spoiler + a resposta em prosa dos exercícios 2 e 4, e o código do exercício 1 (a tool `list_services`, ~15 linhas, cabe no README).

- [ ] **Step 9: Verificar build e testes**

Run: `cd /home/fabrizio/code/adk-go-labs && go build ./labs/01-tools/... && go test ./labs/01-tools/`
Expected: build silencioso, `ok github.com/fmnapoli/adk-go-labs/labs/01-tools`.

- [ ] **Step 10: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add labs/01-tools/
git commit -m "feat(lab01): function tools tipadas, múltiplas tools e a restrição do GoogleSearch"
```

---

### Task 4: Lab 02 — Instructions e structured output

`Instruction` como template, `InputSchema`/`OutputSchema`, e o comportamento **real** de `OutputSchema` + tools no v2.1.0.

**Files:**
- Create: `labs/02-instructions-output/main.go`
- Create: `labs/02-instructions-output/schema.go`
- Create: `labs/02-instructions-output/schema_test.go`
- Create: `labs/02-instructions-output/README.md`
- Create: `labs/02-instructions-output/solucao/README.md`
- Create: `labs/02-instructions-output/solucao/exercicio-2-quebrado/main.go`

**Interfaces:**
- Consumes: `labkit.MustModel(ctx)`.
- Produces:
  - `func incidentReportSchema() *genai.Schema` — schema de saída do estruturador
  - `type IncidentReport struct { Title, Severity, Service, Summary string; SuspectedCause string; NextSteps []string }` — espelho Go do schema
  - `func parseIncidentReport(raw string) (IncidentReport, error)` — parse + validação das invariantes que o JSON Schema não expressa

- [ ] **Step 1: Escrever o teste que falha**

Criar `labs/02-instructions-output/schema_test.go`:

```go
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
```

- [ ] **Step 2: Rodar o teste para ver falhar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./labs/02-instructions-output/`
Expected: FAIL — `undefined: incidentReportSchema`, `undefined: parseIncidentReport`.

- [ ] **Step 3: Escrever `labs/02-instructions-output/schema.go`**

```go
package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/genai"
)

// severities é a lista canônica. Ela aparece em dois lugares — no Enum do
// schema (o modelo lê) e na validação do parse (o Go confia mas verifica).
var severities = []string{"SEV1", "SEV2", "SEV3", "SEV4"}

// IncidentReport é o espelho Go de incidentReportSchema.
//
// Manter os dois em sincronia é manual: OutputSchema é *genai.Schema, não é
// derivado do tipo Go. (O functiontool do Lab 01 faz o contrário — infere o
// schema do tipo. A assimetria é do ADK, e o TODO em llmagent.go:304 mostra
// que os mantenedores sabem disso.)
type IncidentReport struct {
	Title          string   `json:"title"`
	Severity       string   `json:"severity"`
	Service        string   `json:"service"`
	Summary        string   `json:"summary"`
	SuspectedCause string   `json:"suspectedCause"`
	NextSteps      []string `json:"nextSteps"`
}

// incidentReportSchema descreve a saída estruturada do agente estruturador.
//
// Cada Description é lida pelo modelo — são prompt, não documentação. O Enum
// de severity é o que evita receber "P1", "Sev 2", "crítico" e ter que
// normalizar a jusante.
func incidentReportSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"title": {
				Type:        genai.TypeString,
				Description: "One-line incident title, imperative and specific. Max 80 chars.",
			},
			"severity": {
				Type:        genai.TypeString,
				Enum:        slices.Clone(severities),
				Description: "SEV1 = full outage of a critical path; SEV2 = severe degradation; SEV3 = partial or contained impact; SEV4 = cosmetic or internal only.",
			},
			"service": {
				Type:        genai.TypeString,
				Description: "Name of the primary affected service, exactly as the user named it.",
			},
			"summary": {
				Type:        genai.TypeString,
				Description: "Two or three sentences: what broke, observed impact, and when it started.",
			},
			"suspectedCause": {
				Type:        genai.TypeString,
				Description: "Most likely cause given the evidence. Say 'unknown' rather than inventing one.",
			},
			"nextSteps": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Ordered, concrete remediation actions. Each item is a single action.",
			},
		},
		Required: []string{"title", "severity", "service", "summary", "suspectedCause", "nextSteps"},
	}
}

// parseIncidentReport converte a saída do agente em IncidentReport e valida as
// invariantes que o JSON Schema não expressa (não-vazio, array não-vazio).
//
// O ADK valida o schema antes de te entregar o texto (llm_agent_wrapper.go:205),
// mas quem consome a saída de um LLM valida de novo: o schema garante forma,
// não conteúdo.
func parseIncidentReport(raw string) (IncidentReport, error) {
	var r IncidentReport
	if err := json.Unmarshal([]byte(stripFence(raw)), &r); err != nil {
		return IncidentReport{}, fmt.Errorf("output is not valid JSON: %w", err)
	}
	if strings.TrimSpace(r.Title) == "" {
		return IncidentReport{}, fmt.Errorf("title is empty")
	}
	if !slices.Contains(severities, r.Severity) {
		return IncidentReport{}, fmt.Errorf("severity %q is not one of %v", r.Severity, severities)
	}
	if strings.TrimSpace(r.Service) == "" {
		return IncidentReport{}, fmt.Errorf("service is empty")
	}
	if len(r.NextSteps) == 0 {
		return IncidentReport{}, fmt.Errorf("nextSteps is empty: a report with no action is not actionable")
	}
	return r, nil
}

// stripFence remove a cerca de markdown que o modelo às vezes adiciona mesmo
// com ResponseMIMEType=application/json.
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if _, after, ok := strings.Cut(s, "\n"); ok {
		s = after
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}
```

- [ ] **Step 4: Rodar os testes para ver passar**

Run: `cd /home/fabrizio/code/adk-go-labs && go test ./labs/02-instructions-output/ -v`
Expected: PASS em `TestIncidentReportSchema_Contract`, `TestParseIncidentReport`, `TestParseIncidentReport_Rejects` (4 subtestes), `TestParseIncidentReport_StripsMarkdownFence`.

- [ ] **Step 5: Escrever `labs/02-instructions-output/main.go`**

Dois agentes: um investigador com tool (saída livre) e um estruturador `ModeSingleTurn` com `OutputSchema` e sem tools. O root delega.

```go
// Lab 02 — Instructions e structured output.
//
// Duas ideias:
//
//  1. Instruction é um template. {chave} é resolvido contra o session state em
//     runtime; {chave?} torna a resolução opcional. Se a chave não existe e
//     você não usou "?", o agente falha. (O state em si é o Lab 03.)
//
//  2. OutputSchema faz o agente responder JSON validado contra um
//     *genai.Schema — e muda como o ADK monta o request.
//
//     O comentário em llmagent.go:309-311 diz que OutputSchema desabilita
//     tools. Isso NÃO é o que o v2.1.0 faz. O caminho real, em
//     internal/llminternal/basic_processor.go:53 e
//     internal/llminternal/outputschema_processor.go:98-110:
//
//       OutputSchema, sem tools ......... ResponseSchema nativo
//       OutputSchema + tools, Gemini API  tool sintética set_model_response
//       OutputSchema + tools, Vertex AI
//         com gemini-N.N (N>=2) ......... ResponseSchema nativo
//       Mode = ModeTask ................. schema vai pelos args de finish_task
//
//     Ainda assim, o padrão que este lab ensina é separar em dois agentes:
//     um investiga com tools e prosa livre, outro estrutura. Não porque o
//     framework obriga, mas porque um agente com um trabalho só é mais fácil
//     de avaliar, versionar e trocar de modelo. O exercício 2 te faz medir
//     essa diferença em vez de acreditar nela.
//
//	go run ./labs/02-instructions-output console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// timelineArgs/timelineResult é a tool do investigador: os eventos brutos que
// ele precisa para escrever a prosa que o estruturador vai formatar.
type timelineArgs struct {
	Service string `json:"service" jsonschema:"Service name to fetch the deploy and alert timeline for"`
}

type timelineEvent struct {
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

type timelineResult struct {
	Service string          `json:"service"`
	Events  []timelineEvent `json:"events"`
	Found   bool            `json:"found"`
}

var timelines = map[string]timelineResult{
	"checkout-api": {
		Service: "checkout-api",
		Found:   true,
		Events: []timelineEvent{
			{At: "2026-07-27T13:02Z", Kind: "deploy", Detail: "v2.14.0 rolled out to 100% (adds cart lookup by user_id)"},
			{At: "2026-07-27T13:11Z", Kind: "alert", Detail: "p99 latency 200ms -> 3.1s"},
			{At: "2026-07-27T13:14Z", Kind: "alert", Detail: "checkout error rate 0.2% -> 4.2%"},
			{At: "2026-07-27T13:20Z", Kind: "metric", Detail: "postgres seq_scan on table cart up 40x"},
		},
	},
}

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	timelineTool, err := functiontool.New(functiontool.Config{
		Name:        "get_incident_timeline",
		Description: "Returns the ordered deploy, alert and metric events for a service during the current incident window.",
	}, func(_ agent.Context, args timelineArgs) (timelineResult, error) {
		t, ok := timelines[args.Service]
		if !ok {
			return timelineResult{Service: args.Service, Found: false}, nil
		}
		return t, nil
	})
	if err != nil {
		log.Fatalf("failed to create get_incident_timeline tool: %v", err)
	}

	// Agente 1 — investiga. Tem tool, escreve prosa livre. Sem OutputSchema.
	//
	// OutputKey grava o texto final no session state sob "investigation", o
	// que permite ao próximo agente referenciá-lo por template. O mecanismo é
	// o assunto do Lab 03; aqui ele só mostra por que a separação em dois
	// agentes é prática.
	investigator, err := llmagent.New(llmagent.Config{
		Name:        "investigator",
		Model:       model,
		Description: "Investigates an incident using the timeline tool and writes a free-form analysis.",
		Instruction: "You are an SRE investigating a live incident. " +
			"Call get_incident_timeline for the affected service before analysing anything. " +
			"Write a short free-form analysis: what broke, the observed impact, when it started, " +
			"and the most likely cause given the timeline. " +
			"If the timeline returns found=false, say so and stop. " +
			"Do not output JSON. Write in Brazilian Portuguese.",
		Tools:     []tool.Tool{timelineTool},
		OutputKey: "investigation",
	})
	if err != nil {
		log.Fatalf("failed to create investigator: %v", err)
	}

	// Agente 2 — estrutura. Sem tools, com OutputSchema. Como não há tools,
	// needOutputSchemaProcessor é false e o ADK usa ResponseSchema nativo:
	// o caminho mais barato e mais confiável.
	//
	// ModeSingleTurn: completa a tarefa e devolve o controle sem conversar
	// com o usuário — exatamente o que um formatador deve fazer.
	//
	// A Instruction usa {investigation?} — o "?" evita que o agente exploda
	// quando a chave ainda não existe no state (por exemplo, se o usuário
	// invocar o estruturador direto).
	structurer, err := llmagent.New(llmagent.Config{
		Name:         "report_structurer",
		Model:        model,
		Description:  "Turns a free-form incident analysis into a validated IncidentReport JSON.",
		Mode:         llmagent.ModeSingleTurn,
		OutputSchema: incidentReportSchema(),
		Instruction: "Convert the incident analysis below into the required JSON structure. " +
			"Do not add facts that are not in the analysis; if the cause is not stated, use \"unknown\". " +
			"Keep the free-form text's language (Brazilian Portuguese) in the string fields.\n\n" +
			"ANALYSIS:\n{investigation?}",
	})
	if err != nil {
		log.Fatalf("failed to create report_structurer: %v", err)
	}

	// Root coordena. Sub-agentes são alcançados por transfer_to_agent, que o
	// ADK injeta automaticamente — a mecânica completa é o Lab 16.
	root, err := llmagent.New(llmagent.Config{
		Name:      "incident_reporter",
		Model:     model,
		SubAgents: []agent.Agent{investigator, structurer},
		Instruction: "You coordinate incident reporting. " +
			"First transfer to investigator to analyse the incident. " +
			"Once the analysis exists, transfer to report_structurer to produce the final JSON. " +
			"Present the JSON to the user verbatim, without commentary.",
	})
	if err != nil {
		log.Fatalf("failed to create root agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
```

- [ ] **Step 6: Rodar o lab de ponta a ponta**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
go vet ./labs/02-instructions-output/
echo "o checkout-api está lento desde as 13h, monte o relatório" | go run ./labs/02-instructions-output console
```
Expected: o console mostra o investigador chamando `get_incident_timeline`, depois o estruturador devolvendo JSON com `"severity": "SEV2"` (ou SEV1/SEV3) e `nextSteps` como array. O JSON deve passar por `parseIncidentReport` se colado num teste.

- [ ] **Step 7: Escrever `labs/02-instructions-output/README.md`**

- **Objetivo** — um parágrafo: usar `Instruction` como template resolvido contra session state, declarar contratos de entrada e saída com `*genai.Schema`, e entender empiricamente o que o ADK v2.1.0 faz quando `OutputSchema` e tools coexistem — e por que separar investigação de estruturação continua sendo o desenho certo.
- **Conceitos** — tabela: `llmagent.Config.Instruction` (template `{chave}` / `{chave?}` / `{artifact.chave}`) → `reference/adk-go/agent/llmagent/llmagent.go:241-257`; `InstructionProvider` (quando o template não basta) → `llmagent.go:258-267`; `InputSchema`/`OutputSchema` → `llmagent.go:304-311`; `OutputKey` → `llmagent.go:329-334`; `Mode`/`ModeSingleTurn` → `llmagent.go:336-360`; validação da saída → `agent/llmagent/llm_agent_wrapper.go:205-212`; o caminho real do request → `internal/llminternal/basic_processor.go:46-57` e `internal/llminternal/outputschema_processor.go:32-110`. Exemplo oficial: `reference/adk-go/examples/multiagent/single_turn/main.go`.
- **Teoria** — as três seções:
  1. *Instruction é template.* `{chave}` resolve contra state; `{chave?}` é opcional; chave ausente sem `?` é erro. Se você quer `{}` literal, use `InstructionProvider`.
  2. *Schema é contrato, Description é prompt.* Reproduzir a tabela de comportamento do Global Constraints (as 4 linhas) e a pegadinha do regex `^gemini-(\d+(\.\d+)?)` que não casa `gemini-flash-latest`.
  3. *Por que dois agentes.* Mesmo com o workaround disponível, um agente que investiga E formata tem duas funções objetivo competindo no mesmo prompt; ele é mais difícil de avaliar (o que falhou: a análise ou o formato?), e força um único modelo para as duas tarefas quando o formatador poderia ser um modelo menor. Mermaid:

````markdown
```mermaid
flowchart TD
    U["usuário: 'checkout-api lento desde 13h'"] --> R["incident_reporter (root)"]
    R -->|transfer_to_agent| I["investigator<br/>Tools: get_incident_timeline<br/>OutputSchema: nenhum<br/>OutputKey: investigation"]
    I -->|"state['investigation'] = prosa"| R
    R -->|transfer_to_agent| S["report_structurer<br/>Mode: SingleTurn<br/>Tools: nenhuma<br/>OutputSchema: IncidentReport<br/>Instruction: '...{investigation?}'"]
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
````

- **Passo a passo** — 1) `go test ./labs/02-instructions-output/` (o schema é contrato testável); 2) ler `schema.go` e notar que `IncidentReport` e o `*genai.Schema` são mantidos em sincronia à mão — e por quê; 3) `make run-02` com o prompt do incidente; 4) no console, observar a transferência entre os três agentes; 5) copiar o JSON de saída para um teste temporário e passar por `parseIncidentReport` para provar o contrato.
- **Exercícios** (4):
  1. *(fácil)* Trocar `{investigation?}` por `{investigation}` (sem `?`) e invocar o `report_structurer` diretamente, sem passar pelo investigador. Que erro aparece, e em que camada? Depois adicionar `{naoexiste?}` à instrução e confirmar que não quebra.
  2. *(médio — **quebrado de propósito**)* Em `solucao/exercicio-2-quebrado/main.go` há um agente único com `OutputSchema` **e** `Tools`. Rode-o. Antes de ler o código, escreva sua previsão: erro na construção, erro da API, ou funciona? Rode com `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT=true` e descubra pelo request qual dos quatro caminhos da tabela foi tomado. Depois responda: se funciona, por que o lab principal ainda usa dois agentes?
  3. *(médio)* Adicionar `InputSchema` ao `report_structurer` (um objeto com `analysis: string`) e expô-lo como tool do root com `agenttool.New` em vez de sub-agente. Compare: `InputSchema` só tem efeito quando o agente é usado como tool (ver `llmagent.go:304-306`) — comprove isso.
  4. *(difícil)* Trocar o `Mode` do `report_structurer` para `llmagent.ModeTask` e rodar. Segundo `outputschema_processor.go:102-107`, o `OutputSchema` deixa de virar `ResponseSchema` e passa a ser a declaração da tool `finish_task`. Onde a saída estruturada aparece agora? O `parseIncidentReport` ainda funciona sobre ela?
- **Critérios de sucesso** — (a) `go test ./labs/02-instructions-output/` passa; (b) o run produz JSON que `parseIncidentReport` aceita; (c) você sabe dizer, sem consultar, qual dos quatro caminhos da tabela cada agente do lab toma e por quê; (d) o exercício 2 te deu uma previsão testada, certa ou errada — e você sabe onde no código-fonte confirmar.
- **Troubleshooting**:
  - `Context variable not found: investigation` → template sem `?` e chave ausente no state; exercício 1.
  - Saída com cerca ```` ```json ```` mesmo com `ResponseMIMEType` → acontece; por isso `stripFence` existe.
  - `severity` volta como `"P1"` → o `Enum` sumiu do schema, ou a `Description` do enum foi removida.
  - `400 ... response_schema is not supported with tools` → você está num caminho em que o ADK não injetou o workaround (modelo não-Gemini, por exemplo).
  - O estruturador conversa em vez de devolver JSON → falta `Mode: llmagent.ModeSingleTurn`.
  - JSON válido mas com fatos que não estavam na análise → o modelo preencheu buracos; endureça a `Instruction` ("do not add facts"). Schema garante forma, não veracidade.
- **Próximo lab** — `[Lab 03 — Sessions e estado](../03-sessions-estado/README.md)`

- [ ] **Step 8: Escrever a solução do exercício 2 (quebrado de propósito)**

`labs/02-instructions-output/solucao/exercicio-2-quebrado/main.go` — agente único, `OutputSchema` + `Tools`, com um comentário no topo dizendo apenas "rode antes de ler o resto" e a explicação completa no fim do arquivo, depois do `main`. Deve compilar e rodar.

`labs/02-instructions-output/solucao/README.md` — respostas dos 4 exercícios. Ponto central do exercício 2 a documentar: **funciona**, porque o ADK injeta `set_model_response`; a lição não é "não pode", é "pode, mas o custo é um turno extra de tool call, uma instrução extra competindo com a sua, e um agente com duas funções objetivo".

- [ ] **Step 9: Verificar build e testes**

Run: `cd /home/fabrizio/code/adk-go-labs && go build ./labs/... && go test ./labs/...`
Expected: build silencioso; `ok` em `labs/01-tools` e `labs/02-instructions-output`; `no test files` nos demais.

- [ ] **Step 10: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add labs/02-instructions-output/
git commit -m "feat(lab02): instructions como template e structured output com OutputSchema"
```

---

### Task 5: Esqueletos dos Labs 03–19

Só `## Objetivo` e `## Conceitos`. Cada um deve nomear pacotes e arquivos reais do v2.1.0 — nada de placeholder.

**Files:**
- Create: `labs/03-sessions-estado/README.md` … `labs/19-capstone-sre/README.md` (17 arquivos)

**Interfaces:**
- Consumes: nada.
- Produces: os links de "Próximo lab" que os Labs 00–02 já apontam. Nomes de diretório fixados aqui e não renomeáveis depois sem quebrar links:

```
labs/03-sessions-estado          labs/12-rag-hibrido-avaliacao
labs/04-memoria-longo-prazo      labs/13-rag-agentico-grafo
labs/05-rag-fundamentos          labs/14-resiliencia-reflexao
labs/06-workflow-agents          labs/15-guardrails
labs/07-graph-basico             labs/16-modos-multiagente
labs/08-routing                  labs/17-mcp
labs/09-fanout-fanin             labs/18-telemetria
labs/10-dynamic-nodes            labs/19-capstone-sre
labs/11-human-in-the-loop
```

- [ ] **Step 1: Confirmar que cada símbolo citado existe no v2.1.0**

Antes de escrever, rodar as verificações. Nenhum README deve citar algo que não apareça aqui:

```bash
cd /home/fabrizio/code/adk-go-labs/reference/adk-go
git describe --tags   # deve imprimir v2.1.0

# Módulo 2
ls session/ session/database/ memory/ memory/inmemory.go
ls tool/loadmemorytool/ tool/preloadmemorytool/
grep -rn "func NewEvent" session/session.go

# Módulo 3
ls agent/workflowagents/ tool/exitlooptool/

# Módulo 4
grep -n "^func NewFunctionNode\|^func Chain\|^func Concat\|^func NewDynamicNode\|^func NewJoinNode\|^func RunNode" workflow/*.go
grep -n "^func.*EdgeBuilder\|^func StringRoute\|^func IntRoute\|^func BoolRoute\|^func Default\|AddFanOut\|AddFanIn\|AddRoutes\|WithMaxConcurrency" workflow/edgebuilder.go workflow/graph.go workflow/config.go
grep -n "^func\|^var Err" workflow/request_input.go workflow/resume.go workflow/errors.go
grep -n "WithRunID\|WithUseSubBranch\|WithIsolationScope" workflow/run_node.go

# Módulo 6
ls plugin/retryandreflect/ plugin/loggingplugin/ tool/toolconfirmation/ tool/mcptoolset/ telemetry/
grep -n "RetryConfig\|Timeout" workflow/config.go
grep -n "^func New\|^type Config" agent/workflowagent/*.go
```

Se algum símbolo não aparecer, corrigir o README para o nome real **antes** de escrevê-lo. Registrar divergências numa seção "Notas de verificação" no fim deste plano.

- [ ] **Step 2: Escrever os 17 esqueletos**

Cada arquivo segue este molde, com conteúdo específico:

```markdown
# Lab NN — <Tema>

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

<um parágrafo>

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| ... | ... | `reference/adk-go/<caminho>` |

<2-4 bullets sobre a questão central do lab>

## Próximo lab

[Lab NN+1 — ...](../NN+1-.../README.md)
```

Conteúdo do **Objetivo** de cada um (resumo; expandir para um parágrafo cada):

- **03 — Sessions e estado:** distinguir o que vive num turno do que vive numa conversa; trocar `session/inmemory` por `session/database` (SQLite) e retomar uma conversa por session ID após matar o processo; ler a trilha de `session.Event`.
- **04 — Memória de longo prazo:** `memory.Service` como conhecimento que atravessa sessões; `loadmemorytool` (o modelo decide buscar) vs `preloadmemorytool` (busca sempre, antes do turno) e o custo de cada escolha.
- **05 — RAG fundamentos (Qdrant):** o ADK Go não abstrai vector store — construir chunking, embeddings, ingestão e retrieval à mão, expondo a busca como `functiontool` atrás de uma interface `Retriever` própria; provar a agnosticidade reimplementando-a sobre pgvector.
- **06 — Workflow agents clássicos:** `agent/workflowagents` sequential/parallel/loop como a orquestração pré-2.0, e `exitlooptool` — a ponte conceitual para os grafos do Módulo 4.
- **07 — Graph workflow básico:** `workflow.NewFunctionNode` + `workflow.Chain` + `workflowagent.New`; o princípio "um grafo é um agente" e por que isso torna grafos componíveis.
- **08 — Routing:** `EdgeBuilder.AddRoutes` com `StringRoute`/`IntRoute`/`BoolRoute`/`Default`; o padrão LLM-as-router, em que um `LlmAgent` só classifica e o grafo despacha deterministicamente.
- **09 — Fan-out/fan-in:** `AddFanOut`/`AddFanIn`, join nodes, `WithMaxConcurrency`, e o isolamento de histórico entre branches paralelos.
- **10 — Dynamic nodes:** `NewDynamicNode` + `RunNode[T]` para orquestrar em Go puro quando o grafo é conhecido só em runtime; `WithRunID`, `WithUseSubBranch`, `WithIsolationScope`.
- **11 — Human-in-the-loop:** `NewRequestInputEvent`/`session.RequestInput`, InterruptID, e as duas formas de retomar — handoff vs re-entry (`ctx.ResumedInput`) — com durabilidade após restart do processo.
- **12 — Hybrid search, reranking e avaliação:** fusão RRF de busca densa e esparsa via Query API do Qdrant, reranking por LLM, e um golden set medindo hit rate@k e MRR sobre três configurações — a conclusão sai dos números.
- **13 — RAG agêntico como grafo:** corrective/self-RAG montado com o Módulo 4 — query rewriting → retrieval → grader que emite rota → loop com limite de iterações e `Default` de fallback; teoria de GraphRAG, contextual retrieval e multi-query sem implementação.
- **14 — Resiliência e reflexão:** `NodeConfig` com `RetryConfig` e `Timeout` por nó, os erros `ErrInvalidResumeResponse`/`ErrNothingToResume`, e o plugin `retryandreflect`.
- **15 — Guardrails:** os seis callbacks do `llmagent`, o sistema de `plugin`, e `tool/toolconfirmation` para aprovar tools sensíveis; bloquear PII na entrada e vetar uma tool destrutiva.
- **16 — Modos de agente e multi-agente:** `ModeChat`/`ModeTask`/`ModeSingleTurn`, coordenador + sub-agentes, as tools automáticas `finish_task`/`task`, e `agenttool`.
- **17 — MCP:** `tool/mcptoolset` conectando um MCP server externo, e o que muda quando as tools não são mais código seu.
- **18 — Telemetria:** o pacote `telemetry` e os spans OpenTelemetry de uma execução de grafo — ler um trace para responder "onde foi o tempo".
- **19 — Capstone SRE:** mini-fleet de triagem de incidentes exercitando tudo: router LLM → fan-out de investigadores (um com hybrid search do Lab 12) → join → grader (Lab 13) → guardrail → HITL → executor com retry → documentador com `OutputSchema` que grava na memória e reingere no Qdrant.

O Lab 19 termina com `## Próximo lab` → "Não há. A partir daqui o próximo lab é o seu sistema em produção."

- [ ] **Step 3: Verificar que todos os links entre labs resolvem**

```bash
cd /home/fabrizio/code/adk-go-labs
# Todo link relativo ../XX-.../README.md em labs/ deve apontar para arquivo existente
grep -rho '\.\./[0-9][0-9][^)]*README\.md' labs/*/README.md | sort -u | while read -r l; do
  test -f "labs/${l#../}" || echo "LINK QUEBRADO: $l"
done
```
Expected: nenhuma linha "LINK QUEBRADO".

- [ ] **Step 4: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add labs/
git commit -m "docs: esqueletos dos labs 03-19 com objetivo e conceitos"
```

---

### Task 6: Arquivos da raiz — README, CLAUDE.md, PROGRESS.md, Makefile, docker-compose

**Files:**
- Create: `README.md`
- Create: `CLAUDE.md`
- Create: `PROGRESS.md`
- Create: `Makefile`
- Create: `docker-compose.yml`
- Create: `.golangci.yml`

**Interfaces:**
- Consumes: a lista de diretórios da Task 5.
- Produces: alvos `make setup`, `make run-NN [ARGS=...]`, `make test`, `make lint`, `make infra-up`, `make infra-down`, `make infra-up-pgvector`.

- [ ] **Step 1: Escrever o `Makefile`**

```makefile
# adk-go-labs — atalhos dos labs.
#
#   make setup                     valida Go, clona a referência, checa .env
#   make run-00                    roda o lab 00 no console
#   make run-02 ARGS="web webui"   roda o lab 02 na Web UI
#   make test / lint
#   make infra-up / infra-down     Qdrant (e pgvector com PROFILE=pgvector)

SHELL := /bin/bash
.DEFAULT_GOAL := help

GO         ?= go
ARGS       ?= console
ADK_VERSION := v2.1.0
REFERENCE  := reference/adk-go

.PHONY: help
help: ## Lista os alvos disponíveis
	@grep -hE '^[a-zA-Z0-9_%-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk -F':.*?## ' '{printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

.PHONY: setup
setup: ## Valida toolchain e credenciais, clona/atualiza o repo de referência
	@echo "→ Go: $$($(GO) version)"
	@$(GO) version | grep -qE 'go1\.(2[6-9]|[3-9][0-9])' \
		|| { echo "ERRO: Go 1.26+ necessário (adk/v2 exige >= 1.26.5)."; exit 1; }
	@if [ ! -d "$(REFERENCE)/.git" ]; then \
		echo "→ clonando google/adk-go em $(REFERENCE)"; \
		git clone --quiet https://github.com/google/adk-go.git $(REFERENCE); \
	fi
	@cd $(REFERENCE) && git fetch --quiet --tags origin && git checkout --quiet $(ADK_VERSION)
	@echo "→ referência em $(ADK_VERSION): $$(cd $(REFERENCE) && git rev-parse --short HEAD)"
	@test -f .env || { echo "AVISO: .env ausente. Rode: cp .env.example .env"; exit 1; }
	@set -a && . ./.env && set +a; \
		if [ -z "$$GOOGLE_API_KEY" ] && [ "$$GOOGLE_GENAI_USE_VERTEXAI" != "true" ]; then \
			echo "ERRO: defina GOOGLE_API_KEY no .env ou GOOGLE_GENAI_USE_VERTEXAI=true"; exit 1; \
		fi
	@echo "→ credenciais OK"
	@$(GO) mod download
	@echo "✓ setup completo"

.PHONY: run-%
run-%: ## Roda um lab: make run-07 [ARGS="web webui"]
	@dir=$$(find labs -maxdepth 1 -type d -name '$**' | head -1); \
	if [ -z "$$dir" ]; then echo "ERRO: nenhum lab casa com 'labs/$**'"; exit 1; fi; \
	if [ ! -f "$$dir/main.go" ]; then echo "ERRO: $$dir ainda é um esqueleto (sem main.go)"; exit 1; fi; \
	if [ -f .env ]; then set -a && . ./.env && set +a; fi; \
	echo "→ $(GO) run ./$$dir $(ARGS)"; \
	$(GO) run ./$$dir $(ARGS)

.PHONY: test
test: ## Roda todos os testes (nenhum precisa de LLM)
	$(GO) test ./...

.PHONY: lint
lint: ## golangci-lint sobre o módulo
	@command -v golangci-lint >/dev/null || { echo "ERRO: golangci-lint não encontrado"; exit 1; }
	golangci-lint run ./...

.PHONY: infra-up
infra-up: ## Sobe o Qdrant (labs 05, 12, 13, 19)
	docker compose up -d qdrant
	@echo "→ Qdrant REST :6333  gRPC :6334  UI http://localhost:6333/dashboard"

.PHONY: infra-up-pgvector
infra-up-pgvector: ## Sobe também o PostgreSQL + pgvector (exercício do lab 05)
	docker compose --profile pgvector up -d
	@echo "→ pgvector em localhost:5433 (db adklabs, user adk)"

.PHONY: infra-down
infra-down: ## Derruba a infra e apaga os volumes
	docker compose --profile pgvector down -v
```

- [ ] **Step 2: Testar os alvos do Makefile**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
make help
make test
make run-99 || echo "erro esperado: lab inexistente"
make run-03 || echo "erro esperado: esqueleto sem main.go"
```
Expected: `help` lista os alvos; `test` passa; `run-99` falha com "nenhum lab casa"; `run-03` falha com "ainda é um esqueleto".

- [ ] **Step 3: Escrever `docker-compose.yml`**

```yaml
# Infra dos labs de RAG. Nada aqui é usado antes do Lab 05.
#
#   make infra-up            só o Qdrant
#   make infra-up-pgvector   Qdrant + PostgreSQL/pgvector
#   make infra-down          derruba tudo e apaga os volumes

services:
  qdrant:
    image: qdrant/qdrant:v1.15.5
    container_name: adk-labs-qdrant
    ports:
      - "6333:6333"   # REST + dashboard
      - "6334:6334"   # gRPC — é o que o github.com/qdrant/go-client usa
    volumes:
      - qdrant-data:/qdrant/storage
    healthcheck:
      test: ["CMD-SHELL", "exec 3<>/dev/tcp/127.0.0.1/6333 && echo -e 'GET /readyz HTTP/1.1\\r\\nHost: localhost\\r\\nConnection: close\\r\\n\\r\\n' >&3 && cat <&3 | head -1 | grep -q 200"]
      interval: 5s
      timeout: 3s
      retries: 12

  # Só sobe com --profile pgvector. Existe para o exercício final do Lab 05:
  # a mesma interface Retriever sobre outro backend.
  pgvector:
    image: pgvector/pgvector:pg17
    container_name: adk-labs-pgvector
    profiles: ["pgvector"]
    environment:
      POSTGRES_USER: adk
      POSTGRES_PASSWORD: adk
      POSTGRES_DB: adklabs
    ports:
      - "5433:5432"   # 5433 no host para não colidir com um postgres local
    volumes:
      - pgvector-data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U adk -d adklabs"]
      interval: 5s
      timeout: 3s
      retries: 12

volumes:
  qdrant-data:
  pgvector-data:
```

Verificar a sintaxe: `docker compose config >/dev/null && echo OK`.

- [ ] **Step 4: Escrever `.golangci.yml`**

Config v2 (golangci-lint 2.12.2 instalado). Habilitar `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, `misspell`, `revive`. Excluir `reference/`. Nos diretórios `solucao/`, relaxar nada — as soluções também devem passar no lint.

```yaml
version: "2"

run:
  timeout: 3m

linters:
  enable:
    - errcheck
    - govet
    - ineffassign
    - staticcheck
    - unused
    - misspell
    - revive
  exclusions:
    paths:
      - reference
```

Verificar: `golangci-lint run ./...` sai limpo. Se `revive` reclamar de comentários de pacote em cada `labs/NN/main.go`, cada `main.go` já começa com `// Lab NN — ...` seguido de `package main`, o que satisfaz a regra.

- [ ] **Step 5: Escrever `README.md` da raiz**

Seções:
1. **O que é** — dois parágrafos: repo de labs progressivos sobre `google.golang.org/adk/v2 v2.1.0`; público-alvo é engenheiro de plataforma sênior fluente em Go, então nada de Go 101; o foco é ADK e padrões de agentes/RAG.
2. **Pré-requisitos** — Go 1.26.5+ (com nota sobre `GOTOOLCHAIN=auto`), Docker + Compose (só do Lab 05 em diante), `golangci-lint` (opcional), e uma chave do AI Studio ou ADC do Vertex AI.
3. **Começando** — `git clone`, `cp .env.example .env`, `make setup`, `make run-00`.
4. **Trilha** — tabela completa, colunas *Módulo / Lab / Tema / Pacotes principais*, 20 linhas do Lab 00 ao 19, com o nome do lab linkando para `labs/NN-nome/README.md`.
5. **Progressão** — Mermaid dos 7 módulos:

````markdown
```mermaid
flowchart TD
    subgraph M1["Módulo 1 — Fundamentos"]
        L00["00 setup"] --> L01["01 tools"] --> L02["02 instructions<br/>+ output schema"]
    end
    subgraph M2["Módulo 2 — Estado, memória e conhecimento"]
        L03["03 sessions"] --> L04["04 memória"] --> L05["05 RAG + Qdrant"]
    end
    subgraph M3["Módulo 3 — Ponte"]
        L06["06 workflow agents 1.x"]
    end
    subgraph M4["Módulo 4 — Graph workflows"]
        L07["07 grafo básico"] --> L08["08 routing"] --> L09["09 fan-out/fan-in"]
        L09 --> L10["10 dynamic nodes"] --> L11["11 HITL"]
    end
    subgraph M5["Módulo 5 — RAG avançado"]
        L12["12 híbrido + avaliação"] --> L13["13 RAG agêntico"]
    end
    subgraph M6["Módulo 6 — Produção"]
        L14["14 resiliência"] --> L15["15 guardrails"] --> L16["16 multi-agente"]
        L16 --> L17["17 MCP"] --> L18["18 telemetria"]
    end
    subgraph M7["Módulo 7"]
        L19["19 capstone SRE"]
    end

    L02 --> L03
    L05 --> L06 --> L07
    L11 --> L12
    L05 -.->|"Retriever"| L12
    L13 --> L14
    L18 --> L19
    L12 -.-> L19
    L13 -.-> L19
```
````

6. **Como cada lab é organizado** — as 8 seções obrigatórias do README, a convenção `solucao/`, e a regra dos exercícios "quebrados de propósito" do Lab 07 em diante.
7. **Fonte de verdade** — `reference/adk-go` no tag v2.1.0 (não versionado; `make setup` traz), `pkg.go.dev/google.golang.org/adk/v2`, https://google.github.io/adk-docs/get-started/go/, https://adk.dev/2.0/, e `reference/adk-go/README-v2.md` para migração 1.x→2.0.
8. **Comandos** — saída do `make help`.

- [ ] **Step 6: Escrever `CLAUDE.md` (modo tutor)**

Seções:
- **Este repo é de aprendizado, não de entrega.** A regra que sobrepõe todas as outras: quando Fabrizio está resolvendo um exercício, você **não escreve a solução**. Guia por perguntas e dicas incrementais, uma de cada vez, do mais geral para o mais específico. Só mostra código de solução se ele pedir explicitamente ("me mostra a solução", "desisto", "mostra o código"). Um pedido de dica não é um pedido de solução.
- **Escada de dicas** — nível 1: apontar o conceito ("isso é sobre como o ADK resolve o template da Instruction"); nível 2: apontar o arquivo de referência ("olhe `llmagent.go:241-257`"); nível 3: apontar a linha exata e a pergunta que ela responde; nível 4 (só sob pedido): o código.
- **Nunca invente API.** Antes de sugerir qualquer chamada do ADK ou do Qdrant, confirme em `reference/adk-go/` (tag v2.1.0) ou no pkg.go.dev. Se um lab não compila, a primeira hipótese é API incorreta, não bug do Go. Diga qual arquivo você conferiu.
- **Verificação de entendimento** — ao fim de cada lab, antes de liberar o próximo, faça 2–3 perguntas conceituais (não de sintaxe) e espere as respostas. Exemplos por lab, começando pelos três implementados:
  - Lab 00: "Qual linha decide *o que* o agente é e qual decide *como* ele é servido?"; "Por que `NewModel` não falha com um nome de modelo inexistente?"
  - Lab 01: "Por que o handler recebe `agent.Context` mesmo quando não usa?"; "Quando devolver `error` e quando devolver um campo `found:false`?"
  - Lab 02: "Dado um agente com `OutputSchema` e tools rodando contra a Gemini API, o que exatamente vai no request?"; "Se funciona, por que separar em dois agentes?"
- **PROGRESS.md** — atualize a cada sessão: lab atual, exercícios concluídos (com data), dúvidas em aberto, e decisões tomadas. Não apague histórico; acrescente.
- **Convenções do repo** — estrutura das 8 seções do README de lab; soluções só em `solucao/`; prosa em pt-BR e código em inglês; um conceito novo por lab; do Lab 07 em diante, todo lab tem pelo menos um exercício quebrado de propósito.
- **Comandos** — `make test`, `make lint`, `make run-NN`, `make setup`, `make infra-up`.
- **O que NÃO fazer** — não refatorar labs anteriores "de passagem" (a progressão é didática, não técnica); não introduzir dependências novas sem perguntar; não usar API do ADK que um lab anterior ainda não ensinou; não commitar `.env` nem `reference/`.

- [ ] **Step 7: Escrever `PROGRESS.md`**

```markdown
# Progresso

> Mantido pelo Claude Code a cada sessão. Ver `CLAUDE.md`.

## Estado atual

- **Lab atual:** 00 — Setup e quickstart
- **Último lab concluído:** nenhum
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado | 0/4 | — |
| 01 — Tools | implementado, não cursado | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado | 0/4 | — |
| 03–19 | esqueleto | — | — |

## Dúvidas em aberto

_(nenhuma ainda)_

## Decisões e descobertas

- **2026-07-27** — O comentário de `llmagent.Config.OutputSchema` ("cannot use any
  tools") está desatualizado no v2.1.0. `internal/llminternal/outputschema_processor.go`
  implementa um workaround via a tool sintética `set_model_response` quando há tools
  e o backend é Gemini API. O Lab 02 ensina o comportamento real, não o comentário.
- **2026-07-27** — `geminiModelVersionRegex` (`^gemini-(\d+(\.\d+)?)`) não casa o alias
  `gemini-flash-latest`, então `IsGemini2OrAbove` é `false` para ele mesmo em Vertex AI.
- **2026-07-27** — Boilerplate de setup fica em `internal/labkit` a partir do Lab 01;
  o Lab 00 faz à mão de propósito.
```

- [ ] **Step 8: Commit**

```bash
cd /home/fabrizio/code/adk-go-labs
git add README.md CLAUDE.md PROGRESS.md Makefile docker-compose.yml .golangci.yml
git commit -m "docs: README com a trilha, CLAUDE.md em modo tutor, Makefile e infra"
```

---

### Task 7: Validação final ponta a ponta

Nada é declarado pronto sem output. Esta task só produz evidência.

**Files:**
- Modify: `PROGRESS.md` (registrar o resultado da validação)

**Interfaces:**
- Consumes: tudo das Tasks 1–6.
- Produces: nada de código.

- [ ] **Step 1: Build, vet e testes**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
go build ./... && echo "BUILD OK"
go vet ./... && echo "VET OK"
go test ./... 2>&1 | tail -25
```
Expected: `BUILD OK`, `VET OK`, e `ok` para `internal/labkit`, `labs/01-tools`, `labs/02-instructions-output`. Nenhum `FAIL`.

- [ ] **Step 2: Lint**

Run: `cd /home/fabrizio/code/adk-go-labs && golangci-lint run ./...`
Expected: sem findings. Se houver, corrigir o código — não afrouxar a config.

- [ ] **Step 3: Rodar os três labs contra a API real**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
set -a && . ./.env && set +a
echo "Em que pacote fica o launcher de console do adk/v2?" | go run ./labs/00-setup console
echo "o auth-gateway está de pé? e o checkout-api?"        | go run ./labs/01-tools console
echo "checkout-api está lento desde as 13h, monte o relatório" | go run ./labs/02-instructions-output console
```
Expected, verificado à mão e não presumido:
- Lab 00: resposta cita `cmd/launcher/console`.
- Lab 01: cita `outage`/71.5% para `auth-gateway` e `degraded`/4.2% para `checkout-api` — números que só existem no `serviceFleet`, provando a tool call.
- Lab 02: JSON com as 6 chaves obrigatórias, `severity` dentro do enum e `nextSteps` como array.

Se algum falhar, **não** ajustar o critério: consertar o lab.

- [ ] **Step 4: Compilar todas as soluções**

Run: `cd /home/fabrizio/code/adk-go-labs && go build ./labs/*/solucao/... && echo "SOLUÇÕES OK"`
Expected: `SOLUÇÕES OK`. Soluções que não compilam são pior que nenhuma solução.

- [ ] **Step 5: Verificar a higiene do repo**

Run:
```bash
cd /home/fabrizio/code/adk-go-labs
git status --porcelain
git ls-files | grep -E '^(\.env$|reference/)' && echo "FALHA: segredo ou referência versionados" || echo "GITIGNORE OK"
```
Expected: working tree limpo; `GITIGNORE OK`.

- [ ] **Step 6: Atualizar `PROGRESS.md` e commitar**

Registrar em "Decisões e descobertas" a data da validação e o que foi verificado (build, vet, test, lint, os três runs reais, soluções compilando).

```bash
cd /home/fabrizio/code/adk-go-labs
git add PROGRESS.md
git commit -m "docs: registra validação ponta a ponta do módulo 1"
```

---

## Notas de verificação

Registrar aqui qualquer símbolo citado nos esqueletos que **não** exista no v2.1.0, junto do nome real encontrado. Preenchido na Task 5, Step 1.

Confirmado: `git -C reference/adk-go describe --tags` imprime `v2.1.0`.

Todos os comandos do Step 1 rodaram e todo símbolo citado nos 17 esqueletos
existe no v2.1.0 sob o nome dado. As divergências abaixo são todas sobre
**onde** o símbolo mora (arquivo/pacote diferente do que o Step 1 do brief
presumia) ou sobre **precisão** de uma afirmação do brief, não sobre
símbolos inexistentes:

1. **`StringRoute`/`IntRoute`/`BoolRoute`/`Default`/`WithMaxConcurrency` não estão em `edgebuilder.go`, `graph.go` ou `config.go`.** O comando do Step 1 grepava esses três arquivos; os quatro símbolos (mais o tipo `Route` e `MultiRoute[T]`) estão todos em `workflow/workflow.go`. `graph.go` existe mas só define o tipo interno (não exportado) `graph` — não há um tipo `Graph` público. Usado `workflow/workflow.go` como fonte nos Labs 08, 09, 13.

2. **`AddRoutes` só entende `StringRoute`.** `EdgeBuilder.AddRoutes(from Node, routes map[string]Node)` internamente faz `b.AddRoute(from, to, StringRoute(route))` para cada chave — não é genérico sobre `Route`. Para `IntRoute`/`BoolRoute`/`MultiRoute` é preciso chamar `AddRoute` (singular) manualmente, edge por edge. Documentado no Lab 08.

3. **`session/inmemory` não é um pacote nem um símbolo importável.** O brief (resumo do Lab 03) fala em "trocar `session/inmemory` por `session/database`", mas o construtor in-memory é `session.InMemoryService()`, declarado em `session/service.go` (não em `session/inmemory.go`, que só contém a struct interna `inMemoryService`). Corrigido no Lab 03 para citar `session.InMemoryService` como símbolo, com `session/service.go` como fonte.

4. **`session/database` não é "o backend SQLite"** — é genérico sobre `gorm.Dialector`. `NewSessionService(dialector gorm.Dialector, opts ...gorm.Option) (session.Service, error)` funciona com qualquer dialect do GORM; o SQLite (`glebarez/sqlite`) aparece só no teste do próprio SDK como exemplo. Nota adicionada no Lab 03 para não implicar que o pacote é SQLite-specific.

5. **Não existe uma tool literalmente nomeada `task`.** O brief (resumo do Lab 16) fala em "as tools automáticas `finish_task`/`task`". `finish_task` existe como constante (`workflowinternal.FinishTaskToolName = "finish_task"`, em `internal/workflowinternal/finish_task_tool.go:32`) e é real. A tool equivalente para sub-agentes em `ModeTask` é construída por `workflowinternal.NewTaskAgentTool(sub)` (`internal/workflowinternal/task_agent_tool.go:36`), mensagem de erro `"failed to install \`task\` agent tool"` em `agent/llmagent/llmagent.go` — mas **todo esse mecanismo vive no pacote interno `internal/workflowinternal`, não é importável fora do módulo ADK**. O Lab 16 foi escrito citando o mecanismo real (`installTaskTools` em `agent/llmagent/llmagent.go`, que dispara `NewFinishTaskTool`/`NewSingleTurnTool`/`NewTaskAgentTool` conforme o `Mode` de cada sub-agente) e deixando explícito que essas três funções são internas — o caminho público equivalente para compor agentes como tool é `tool/agenttool.New`.

6. **`agent/workflowagent` (singular) e `agent/workflowagents` (plural) são pacotes diferentes, ambos reais.** O Step 1 do brief já verifica os dois separadamente (Módulo 3 usa o plural para `sequentialagent`/`parallelagent`/`loopagent`; Módulo 6 usa o singular para `workflowagent.New(cfg Config)`, que envelopa um `[]workflow.Edge` como agente). Confirmado que ambos existem e citados corretamente nos Labs 06 e 07 — registrado aqui porque a semelhança de nome é uma armadilha fácil de errar ao escrever código depois.

7. **Nenhum tipo `Graph` exportado.** O brief usa a frase "um grafo é um agente" (Lab 07) só como conceito — não há um tipo público `workflow.Graph`. `workflowagent.Config.Edges` é um `[]workflow.Edge` puro; o grafo "existe" apenas como a lista de edges passada para `workflow.New`. Nenhuma mudança de conteúdo necessária, só uma ressalva no Lab 07 para não sugerir a existência de um tipo que não existe.

8. **Nomes de span de telemetria (`invoke_agent`, `invoke_workflow`, `execute_tool`) não são constantes públicas.** Vivem em `internal/telemetry/telemetry.go` (`execute_tool`) e são mencionados em comentário de `workflow/config.go` (`invoke_agent`/`invoke_workflow`). O pacote público `telemetry` (citado no brief) cobre a configuração do SDK OTel (`telemetry.New`, `Providers`, `Option`s), não os nomes de span em si. Lab 18 documenta os nomes como "o texto que aparece no trace", não como símbolos importáveis.

Nenhum símbolo citado no brief precisou ser trocado por um nome real
diferente — todas as correções acima foram de localização/precisão, não de
existência.

## Fora do escopo deste plano

- Labs 03–19 implementados (só os esqueletos entram aqui).
- Cliente Qdrant, corpus SRE, pipeline de embeddings — Módulo 2, plano próprio.
- CI (GitHub Actions).
