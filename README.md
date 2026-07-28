# adk-go-labs

## O que é

`adk-go-labs` é uma trilha de 20 labs práticos sobre o **Agent Development
Kit (ADK) para Go**, `google.golang.org/adk/v2 v2.1.0`. Cada lab é um
programa Go pequeno e independente que ensina um conceito novo do ADK —
tools, sessions, memória, RAG, grafos de workflow, guardrails, MCP,
telemetria — construído em cima do que os labs anteriores já ensinaram. Os
20 labs (00–19) estão implementados, revisados e validados de ponta a ponta.

O curso também está publicado como site navegável em
**<https://fmnapoli.github.io/adk-go-labs/>** — gerado via MkDocs Material a
partir dos mesmos READMEs deste repositório (`docs/labs/*` são symlinks para
`labs/*`; não há conteúdo duplicado). Para acompanhar os exercícios,
`git clone` continua sendo o caminho certo — o site é para leitura e
referência.

Este repositório assume um engenheiro de plataforma sênior já fluente em Go
e em Kubernetes: não há explicação de sintaxe de Go, de módulos, de
concorrência ou de padrões básicos da linguagem. O foco inteiro é a
superfície de API do ADK — o que ela resolve, onde ela diverge do que a
documentação promete, e os padrões de agentes e RAG que dela emergem em
produção.

## Pré-requisitos

- **Go 1.26.5+.** O ADK v2 exige `go >= 1.26.5` (ver `go.mod`). Se seu Go
  instalado for mais antigo mas tiver `GOTOOLCHAIN=auto` (o default), o `go`
  baixa e usa a toolchain correta sozinho na primeira build.
- **Docker + Docker Compose** — necessário a partir do Lab 05. Nenhum lab
  dos módulos 1–2 (00 a 04) precisa de infra. A partir do Lab 05: Qdrant
  (Labs 05, 12, 13, 19 — `make infra-up`), opcionalmente PostgreSQL +
  pgvector (exercício do Lab 05 — `make infra-up-pgvector`) e Jaeger
  (backend de trace do Lab 18 — `make infra-up-jaeger`).
- **`golangci-lint`** (opcional) — para rodar `make lint` localmente.
- **Uma credencial para a Gemini API**: uma chave do
  [Google AI Studio](https://aistudio.google.com/apikey) (`GOOGLE_API_KEY`)
  ou Application Default Credentials do Vertex AI
  (`GOOGLE_GENAI_USE_VERTEXAI=true` + `GOOGLE_CLOUD_PROJECT` +
  `GOOGLE_CLOUD_LOCATION`, via `gcloud auth application-default login`).

## Começando

```bash
git clone <este-repo> adk-go-labs
cd adk-go-labs
cp .env.example .env        # preencha GOOGLE_API_KEY (ou as variáveis do Vertex AI)
make setup                  # valida o Go, clona reference/adk-go, checa credenciais
make run-00                 # Lab 00 no REPL de terminal
```

## Trilha

| Módulo | Lab | Tema | Pacotes principais |
|---|---|---|---|
| 1 — Fundamentos | [00 — Setup e quickstart](labs/00-setup/README.md) | `model.LLM`, `llmagent`, `Launcher` — as quatro peças de qualquer programa ADK Go | `model/gemini`, `agent/llmagent`, `cmd/launcher` |
| 1 — Fundamentos | [01 — Tools](labs/01-tools/README.md) | Function calling com `functiontool`, tools nativas e agente-como-tool | `tool/functiontool`, `tool/geminitool`, `tool/agenttool` |
| 1 — Fundamentos | [02 — Instructions e structured output](labs/02-instructions-output/README.md) | Templates de `Instruction`, `OutputSchema`, `Mode` e o custo real de misturar tools com saída estruturada | `agent/llmagent`, `internal/llminternal` |
| 2 — Estado, memória e conhecimento | [03 — Sessions e estado](labs/03-sessions-estado/README.md) | `session.Service`, trocar in-memory por SQLite via GORM, e a trilha de `session.Event` | `session`, `session/database` |
| 2 — Estado, memória e conhecimento | [04 — Memória de longo prazo](labs/04-memoria-longo-prazo/README.md) | `memory.Service`; `loadmemorytool` (o modelo decide) vs `preloadmemorytool` (sempre busca) | `memory`, `tool/loadmemorytool`, `tool/preloadmemorytool` |
| 2 — Estado, memória e conhecimento | [05 — RAG fundamentos (Qdrant)](labs/05-rag-fundamentos/README.md) | Chunking, embeddings, ingestão e retrieval à mão atrás de uma interface `Retriever` própria | `tool/functiontool`, Qdrant Query API |
| 3 — Ponte | [06 — Workflow agents clássicos](labs/06-workflow-agents/README.md) | Orquestração pré-2.0: sequential/parallel/loop, e `exitlooptool` como ponte conceitual para grafos | `agent/workflowagents/{sequential,parallel,loop}agent`, `tool/exitlooptool` |
| 4 — Graph workflows | [07 — Graph workflow básico](labs/07-graph-basico/README.md) | `NewFunctionNode` + `Chain` + `workflowagent.New` — "um grafo é um agente" | `workflow`, `agent/workflowagent` |
| 4 — Graph workflows | [08 — Routing](labs/08-routing/README.md) | `EdgeBuilder.AddRoute(s)` e o padrão LLM-as-router | `workflow` |
| 4 — Graph workflows | [09 — Fan-out/fan-in](labs/09-fanout-fanin/README.md) | `AddFanOut`/`AddFanIn`, join nodes, `WithMaxConcurrency`, isolamento de branch | `workflow`, `session` |
| 4 — Graph workflows | [10 — Dynamic nodes](labs/10-dynamic-nodes/README.md) | `NewDynamicNode` + `RunNode[T]` para orquestrar em Go puro quando o grafo só existe em runtime | `workflow` |
| 4 — Graph workflows | [11 — Human-in-the-loop](labs/11-human-in-the-loop/README.md) | `RequestInput`/`InterruptID`, handoff vs re-entry, durabilidade após restart | `workflow`, `session`, `agent` |
| 5 — RAG avançado | [12 — Hybrid search, reranking e avaliação](labs/12-rag-hibrido-avaliacao/README.md) | Fusão RRF denso+esparso, reranking por LLM, golden set com hit rate@k e MRR | `tool/functiontool`, Qdrant Query API |
| 5 — RAG avançado | [13 — RAG agêntico como grafo](labs/13-rag-agentico-grafo/README.md) | Corrective/self-RAG como grafo: rewrite → retrieval → grader → loop com fallback | `workflow` |
| 6 — Produção | [14 — Resiliência e reflexão](labs/14-resiliencia-reflexao/README.md) | `RetryConfig`/`Timeout` por nó e o plugin `retryandreflect` | `workflow`, `plugin/retryandreflect` |
| 6 — Produção | [15 — Guardrails](labs/15-guardrails/README.md) | Os seis callbacks do `llmagent`, `plugin`, e `toolconfirmation` para aprovar tools sensíveis | `agent/llmagent`, `plugin`, `tool/toolconfirmation` |
| 6 — Produção | [16 — Modos de agente e multi-agente](labs/16-modos-multiagente/README.md) | `ModeChat`/`ModeTask`/`ModeSingleTurn`, coordenador + sub-agentes, `agenttool` | `agent/llmagent`, `tool/agenttool` |
| 6 — Produção | [17 — MCP](labs/17-mcp/README.md) | `mcptoolset` conectando um MCP server externo | `tool/mcptoolset` |
| 6 — Produção | [18 — Telemetria](labs/18-telemetria/README.md) | O pacote `telemetry` e os spans OpenTelemetry de uma execução de grafo | `telemetry` |
| 7 — Capstone | [19 — Capstone SRE](labs/19-capstone-sre/README.md) | Mini-fleet de triagem de incidentes: router → fan-out de investigadores → join → grader → guardrail → HITL → executor com retry → documentador | `agent/workflowagent`, `memory`, `workflow` |

## Progressão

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
    subgraph M7["Módulo 7 — Capstone"]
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

## Como cada lab é organizado

Todo `labs/NN-nome/README.md` segue as mesmas oito seções, nesta ordem:
**Objetivo**, **Conceitos** (tabela símbolo → arquivo de referência),
**Teoria**, **Passo a passo**, **Exercícios**, **Critérios de sucesso**,
**Troubleshooting** e **Próximo lab**. Todos os 20 labs (00–19) estão
implementados, com as oito seções completas e quatro exercícios cada.

Cada lab implementado tem um `main.go` na raiz do diretório e, quando os
exercícios têm solução de referência, um subdiretório `solucao/` com um
`main.go` por exercício. O `main.go` do lab é sempre um programa completo e
funcional; os exercícios pedem para modificá-lo (trocar uma `Instruction`,
adicionar uma terceira tool, alternar um `Mode`). A solução nunca substitui o
exercício: soluções de referência só existem em `labs/NN/solucao/`. **A
partir do Lab 07**, todo lab tem adicionalmente pelo menos um exercício
"quebrado de propósito" — código que compila mas se comporta errado até você
consertar o ponto ensinado naquele lab.

## Como cursar

O ciclo de cada lab:

1. **Leia o README do lab** — comece por **Objetivo** (o que você vai saber
   no fim) e **Teoria** (o mecanismo, com link para a linha exata do
   código-fonte do ADK que sustenta cada afirmação).
2. **`make run-NN`** e siga o **Passo a passo**.
3. **Faça os quatro exercícios** antes de abrir `solucao/`.
4. **Confira os Critérios de sucesso** — são observáveis de propósito. Na
   maioria dos labs, um `go test` que passa, não "a resposta pareceu boa".

A trilha é sequencial de verdade: cada lab só usa o que os anteriores
ensinaram, e o Lab 19 pressupõe roteamento, fan-out, HITL e retry. Se
precisar de um caminho curto para uma dor específica: **00 → 01 → 02** dá
base para qualquer coisa; **+ 05** se o problema é RAG; **+ 07, 08** se é
orquestração. Reserve mais tempo para o **05** (RAG do zero) e o **19**
(capstone); os demais são de uma sentada.

Infra só é necessária a partir do Lab 05 — ver **Comandos**.

### Claude Code em modo tutor

Este repositório traz um harness de tutoria versionado em
[`.claude/`](https://github.com/fmnapoli/adk-go-labs/tree/main/.claude) que
faz sessões do [Claude Code](https://claude.com/claude-code) agirem como
**tutor, não executor**. Abra uma sessão nesta pasta e diga em que lab está —
na primeira vez, aceite o prompt de confiança da pasta, que é o que ativa as
configurações do projeto. A sessão vai:

- guiar por **dicas incrementais**, numa escada de quatro níveis — aponta o
  conceito, depois o arquivo de referência, depois a linha exata, e só então
  o código;
- **não** escrever a solução a menos que você peça explicitamente. Pedir
  dica não é pedir solução;
- **verificar toda API** no clone em `reference/adk-go` (tag `v2.1.0`) antes
  de sugerir código, e dizer qual arquivo conferiu — a regra existe porque a
  construção deste curso encontrou oito divergências reais entre o que a
  documentação do ADK sugere e o que o v2.1.0 implementa;
- fazer **2–3 perguntas conceituais** ao fim de cada lab antes de liberar o
  próximo;
- registrar onde você parou em [`PROGRESS.md`](PROGRESS.md) — o diário do
  aluno. (O registro de como o curso foi construído, com as oito
  divergências de API encontradas no caminho, está em
  [`HISTORICO.md`](HISTORICO.md).)

Como está montado, se você quiser adaptar para o seu próprio material:

| Peça | Onde | O que carrega |
|---|---|---|
| Papel de tutor, escada de dicas, regra da solução | output style `tutor-adk` | sempre |
| Conduzir um lab: perguntas de verificação, exercício quebrado | skill `tutoring-labs` | sob demanda |
| As perguntas de um lab específico | `references/lab-NN.md` da skill | só o lab corrente |
| Regras de autoria do site | skill `editing-course-docs` | só ao editar README |
| Comandos, layout, convenções | [`CLAUDE.md`](CLAUDE.md) | sempre |

O papel fica no output style porque essa é a camada que **não é compactada**
em sessão longa; as perguntas de verificação dos 20 labs ficam fora do
contexto até você chegar no lab, o que corta ~74% do que a versão anterior
carregava em toda sessão.

Sessão nova por lab funciona melhor que uma sessão longa: contexto limpo, e
o `PROGRESS.md` carrega o histórico entre elas.

## Fonte de verdade

Nenhuma chamada de API do ADK deste repositório deveria ser tomada de
memória. As fontes de verdade, em ordem de prioridade:

1. **`reference/adk-go`** — clone oficial do
   [`google/adk-go`](https://github.com/google/adk-go) fixado na tag
   `v2.1.0`. Não é versionado neste repo (está no `.gitignore`); `make setup`
   clona/atualiza automaticamente.
2. [`pkg.go.dev/google.golang.org/adk/v2`](https://pkg.go.dev/google.golang.org/adk/v2)
   — documentação gerada da mesma versão.
3. [`google.github.io/adk-docs/get-started/go/`](https://google.github.io/adk-docs/get-started/go/)
   — guia oficial de getting started.
4. [`adk.dev/2.0/`](https://adk.dev/2.0/) — visão geral da API 2.0.
5. `reference/adk-go/README-v2.md` — guia de migração 1.x → 2.0, útil sempre
   que um lab compara o padrão clássico (`agent/workflowagents`) com o
   equivalente em grafo (`workflow`).

## Se o editor reclamar de símbolos que existem

Depois de `make setup`, o clone do ADK em `reference/adk-go` traz **dois
`go.mod` próprios** (o do SDK e o do submódulo `plugin/agentanalytics`). Com
três módulos na árvore, o `gopls` pode não decidir qual é o workspace e passa
a reportar erros falsos — tipicamente:

```
This file is within module "../..", which is not included in your workspace.
undefined: labkit.GenaiClient
```

**Nada disso é real:** `go build ./...`, `go test ./...` e `golangci-lint`
não são afetados; o problema é só do language server. Se acontecer, filtre o
diretório da referência. No VS Code, em `.vscode/settings.json`:

```json
{
  "gopls": { "build.directoryFilters": ["-reference", "-site"] }
}
```

Em outros editores, a configuração equivalente é `build.directoryFilters` do
`gopls`. Como `.vscode/` costuma estar em gitignore global, este arquivo não
vai versionado no repositório — cada um cria o seu.

## Comandos

```
$ make help
  help                   Lista os alvos disponíveis
  setup                  Valida toolchain e credenciais, clona/atualiza o repo de referência
  run-%                  Roda um lab: make run-07 [ARGS="web webui api"]
  test                   Roda todos os testes (nenhum precisa de LLM)
  lint                   golangci-lint sobre o módulo
  infra-up               Sobe o Qdrant (labs 05, 12, 13, 19)
  infra-up-pgvector      Sobe também o PostgreSQL + pgvector (exercício do lab 05)
  infra-up-jaeger        Sobe também o Jaeger (backend de trace do lab 18)
  infra-down             Derruba a infra e apaga os volumes
```
