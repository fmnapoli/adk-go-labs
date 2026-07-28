# ADK Go Labs

Trilha prática de **20 labs** sobre o [Google Agent Development Kit para Go v2](https://github.com/google/adk-go)
(`google.golang.org/adk/v2`), do primeiro agente respondendo no terminal até
um sistema de triagem de incidentes que fecha o próprio ciclo de conhecimento.

O público é engenheiro de plataforma sênior, fluente em Go. **Nada aqui
explica Go** — o assunto é o ADK e os padrões de agentes e RAG.

## Como isto é diferente de um tutorial

Três decisões que valem saber antes de começar:

- **Toda afirmação sobre o ADK foi verificada no código-fonte**, no tag
  `v2.1.0`, e cada citação aponta para a linha da declaração. Onde a
  documentação do próprio SDK está desatualizada, os labs ensinam o que o
  código faz — e dizem que estão discordando do comentário.
- **As conclusões saem de números, não de intuição.** O Lab 12 mede três
  configurações de busca sobre um golden set e reporta o resultado real,
  inclusive quando ele é menos empolgante do que a expectativa.
- **A maior parte dos labs roda sem LLM.** Grafos, roteamento, fan-out,
  chunking e métricas são determinísticos, então os critérios de sucesso são
  asserções de teste, não "a resposta pareceu boa".

A partir do Lab 07 cada lab tem um **exercício quebrado de propósito**: um
bug conceitual para você diagnosticar, com a solução separada para consultar
só depois de tentar.

## A trilha

| Módulo | Labs | Do que trata |
|---|---|---|
| **1 — Fundamentos** | [00](labs/00-setup/README.md) · [01](labs/01-tools/README.md) · [02](labs/02-instructions-output/README.md) | Primeiro agente, function tools tipadas, `Instruction` como template e structured output |
| **2 — Estado e conhecimento** | [03](labs/03-sessions-estado/README.md) · [04](labs/04-memoria-longo-prazo/README.md) · [05](labs/05-rag-fundamentos/README.md) | Sessão vs. memória, e RAG construído do zero — o ADK Go não tem abstração de vector store |
| **3 — Ponte** | [06](labs/06-workflow-agents/README.md) | A orquestração declarativa do 1.x, e por que ela não expressa um condicional |
| **4 — Graph workflows** | [07](labs/07-graph-basico/README.md) · [08](labs/08-routing/README.md) · [09](labs/09-fanout-fanin/README.md) · [10](labs/10-dynamic-nodes/README.md) · [11](labs/11-human-in-the-loop/README.md) | O núcleo do 2.0: um grafo é um agente. Roteamento, paralelismo com barreira, topologia dinâmica e pausa durável |
| **5 — RAG avançado** | [12](labs/12-rag-hibrido-avaliacao/README.md) · [13](labs/13-rag-agentico-grafo/README.md) | Busca híbrida com fusão RRF, reranking, e a medição que decide se valeu — depois RAG corretivo como grafo |
| **6 — Produção** | [14](labs/14-resiliencia-reflexao/README.md) · [15](labs/15-guardrails/README.md) · [16](labs/16-modos-multiagente/README.md) · [17](labs/17-mcp/README.md) · [18](labs/18-telemetria/README.md) | Retry e timeout, guardrails que se aplicam em código, modos de agente, MCP e observabilidade |
| **7 — Capstone** | [19](labs/19-capstone-sre/README.md) | Tudo junto: triagem de incidentes que gera o postmortem, o reingere e o torna recuperável |

```mermaid
flowchart LR
    M1["Módulo 1<br/>Fundamentos"] --> M2["Módulo 2<br/>Estado e conhecimento"]
    M2 --> M3["Módulo 3<br/>Ponte"] --> M4["Módulo 4<br/>Graph workflows"]
    M4 --> M5["Módulo 5<br/>RAG avançado"]
    M5 --> M6["Módulo 6<br/>Produção"] --> M7["Módulo 7<br/>Capstone"]
    M2 -. "Retriever" .-> M5
    M4 -. "grafo" .-> M7
```

## Começando

```bash
git clone https://github.com/fmnapoli/adk-go-labs
cd adk-go-labs
cp .env.example .env      # e preencha GOOGLE_API_KEY
make setup                # valida Go 1.26+, clona a referência do ADK, checa credenciais
make run-00
```

Pré-requisitos: **Go 1.26.5+** (o ADK v2 exige; `GOTOOLCHAIN=auto` resolve),
uma chave do [AI Studio](https://aistudio.google.com/apikey) ou ADC do Vertex
AI, e **Docker** a partir do Lab 05 (Qdrant, pgvector, Jaeger).

## Modo tutor

O repositório traz um `CLAUDE.md` que instrui sessões do Claude Code a agir
como **tutor, não executor**: guiar por dicas incrementais, só mostrar a
solução quando você pedir, verificar API no clone de referência antes de
sugerir código, e fazer perguntas de entendimento ao fim de cada lab.

## Fonte de verdade

- [`github.com/google/adk-go`](https://github.com/google/adk-go) no tag
  [`v2.1.0`](https://github.com/google/adk-go/tree/v2.1.0) — todas as citações
  de linha nos labs apontam para lá
- [`pkg.go.dev/google.golang.org/adk/v2`](https://pkg.go.dev/google.golang.org/adk/v2)
- [Docs oficiais do ADK para Go](https://google.github.io/adk-docs/get-started/go/)
