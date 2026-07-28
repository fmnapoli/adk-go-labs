# Progresso do curso

> Diário do aluno, mantido pelo Claude Code a cada sessão: em que lab está,
> exercícios concluídos, dúvidas em aberto. **Acrescente, nunca apague.**
>
> O registro de *como o curso foi construído* — decisões de implementação,
> baterias de validação, as 8 divergências de API do ADK v2.1.0 — está em
> [`HISTORICO.md`](HISTORICO.md).

## Estado atual

- **Curso completo.** Os 20 labs (00–19) estão implementados, revisados e
  validados de ponta a ponta — build, vet, lint, testes (unitários e de
  integração com infra real), `mkdocs build --strict` e a suíte de
  integração completa contra Qdrant/pgvector/Gemini reais. Ver Task 7 (course
  wrap-up) em [`HISTORICO.md`](HISTORICO.md) para a validação final e o
  relatório completo em
  `.superpowers/sdd/m67-task-7-report.md`.
- **Último lab concluído:** 19 — Capstone SRE (fecha o curso; ver Task 7 do
  Módulo 6/7 em [`HISTORICO.md`](HISTORICO.md)).
- **Site publicado:** <https://fmnapoli.github.io/adk-go-labs/> (MkDocs
  Material, `docs/labs/*` symlinks para `labs/*`, deploy via
  `.github/workflows/docs.yml` para `gh-pages`).
- **ADK:** `google.golang.org/adk/v2 v2.1.0` (referência em `reference/adk-go` @ `v2.1.0`)

## Labs

| Lab | Estado | Exercícios | Concluído em |
|---|---|---|---|
| 00 — Setup e quickstart | implementado, não cursado — run real passou os 4 critérios de sucesso do lab; achado de alucinação virou conteúdo do README (ver `HISTORICO.md`) | 0/4 | — |
| 01 — Tools | implementado, não cursado — run real contra a API confirmou tool call | 0/4 | — |
| 02 — Instructions e structured output | implementado, não cursado — run real (2 turnos) confirmou JSON válido | 0/4 | — |
| 03 — Sessions e estado | implementado, não cursado — testes unitários passam; validação de módulo (Task 6) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 04 — Memória de longo prazo | implementado, não cursado — testes unitários passam; validação de módulo (Task 6) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 05 — RAG fundamentos (Qdrant) | implementado, não cursado — suíte de integração (`-tags=integration`) passou 8/8 subtestes do `RetrieverContract` contra Qdrant real e contra pgvector real (Task 6) | 0/4 | — |
| 06 — Workflow agents clássicos | implementado, não cursado — testes unitários passam; validação de módulo (Task 7) cobriu build/vet/lint, não um run interativo contra a API | 0/4 | — |
| 07 — Graph workflow básico | implementado, não cursado — não usa LLM; testes unitários passam (Task 7) | 0/4 | — |
| 08 — Routing | implementado, não cursado — testes unitários passam; validação de módulo (Task 7) cobriu build/vet/lint, não um run interativo contra a API (modo LLM) | 0/4 | — |
| 09 — Fan-out/fan-in | implementado, não cursado — testes unitários passam, incluindo `TestFanOut_MaxConcurrencyTiming` (Task 7) | 0/4 | — |
| 10 — Dynamic nodes | implementado, não cursado — não usa LLM; testes unitários passam (Task 7) | 0/4 | — |
| 11 — Human-in-the-loop | implementado, não cursado — não usa LLM; testes unitários passam, incluindo a prova automatizada de persistência entre duas instâncias de `session/database` (Task 7) | 0/4 | — |
| 12 — Hybrid search, reranking e avaliação | implementado, não cursado — `go test ./labs/05-rag-fundamentos/rag/ -v` e `go test ./labs/12-rag-hibrido-avaliacao/ -v` passam sem rede/infra; suíte de integração (`-tags=integration`, `TestEval_Configurations`) rodou de verdade contra Qdrant real e mediu hit@3=hit@5=1.000 nas três configurações (efeito teto no corpus de 36 chunks) com MRR 0.796 (denso) → 0.898 (híbrido) → 1.000 (híbrido+rerank); a mesma tool `search_runbooks` do Lab 05 respondeu certo sob os três valores de `ADK_LAB_RETRIEVER` via console real (Task 4) | 0/4 | — |
| 13 — RAG agêntico como grafo | implementado, não cursado — `go test ./labs/13-rag-agentico-grafo/ -v` passa sem rede/infra (`TestDecideRoute`, `TestParseGradeOutput`, `TestRenderDegraded`, `TestGraph_RoutesEachGradeCorrectly`); as três perguntas de ponta a ponta rodaram contra Qdrant + Gemini reais (acerto de primeira, retry que converge, e esgotamento de orçamento terminando em `answer_degraded` sem loop); o exercício quebrado (item 4) foi rodado sob `timeout 60s` e fez 19 chamadas reais de grade em 60s sem nada interno parar o loop (Task 4) | 0/4 | — |
| 14 — Resiliência e reflexão | implementado, não cursado — `go test ./labs/14-resiliencia-reflexao/ -v` passa sem rede/infra; os quatro modos offline (`none`/`default`/`tuned`/`timeout`) e o modo `reflect` (LLM real) rodaram de ponta a ponta; o exercício quebrado (`ShouldRetry` sempre `true`) rodou de verdade — 5 tentativas, 3s de parede, zero chance de sucesso (Task 7 — este fechamento) | 0/4 | — |
| 15 — Guardrails | implementado, não cursado — `go test ./labs/15-guardrails/ -v` passa sem rede/infra (23 subtestes de `TestDetectPII`, ordenação de callback offline); os dois guardrails obrigatórios (PII antes do modelo, tool destrutiva vetada) rodaram ao vivo nos dois modos (`callback`/`plugin`); o exercício quebrado (guardrail só em `Instruction`) rodou de verdade — a regra de CPF segurou contra 6 tentativas de jailbreak, mas um vazamento de e-mail/telefone (fora do escopo da frase) passou direto (Task 7 — este fechamento) | 0/4 | — |
| 16 — Modos de agente e multi-agente | implementado, não cursado — `go test ./labs/16-modos-multiagente/ -v` passa sem rede/infra; os três fluxos do console (delegação, tool `ModeTask`, tool `ModeSingleTurn`) e o script `contraste` (delegação × chamada, 3 cenários) rodaram contra o modelo real; o exercício quebrado (transferir para um `ModeSingleTurn`) rodou de verdade três vezes — `AGENT_ERROR: failed to find agent: report_formatter`, idêntico nas três (Task 7 — este fechamento) | 0/4 | — |
| 17 — MCP | implementado, não cursado — `go test ./labs/17-mcp/... -v` passa sem rede/infra, incluindo o round-trip por subprocesso real (`TestMCPToolSet_Subprocess`, reexecuta o próprio binário de teste); o agente chamou as três tools do `sre_fleet_server` contra o modelo real, via subprocesso MCP real; o exercício quebrado rodou nos dois modos (`badschema` → `400 INVALID_ARGUMENT` real da API Gemini; `crash` → processo morre e o reconnect automático falha de novo, determinístico) (Task 7 — este fechamento) | 0/4 | — |
| 18 — Telemetria | implementado, não cursado — `go test ./labs/18-telemetria/ -v -race -count=3 -shuffle=on` passa sem rede/infra/LLM; o grafo rodou sem coletor e com Jaeger via OTLP real (1 trace / 7 spans confirmado via `curl` na API do Jaeger); `WithMaxConcurrency(1)` vs `(3)` bateu com os números do Lab 09 medidos no relógio de parede; o exercício quebrado (sem `Shutdown`) rodou 5x — terminal sempre perfeito, Jaeger sempre com 0 spans novos (Task 7 — este fechamento) | 0/4 | — |
| 19 — Capstone SRE | implementado, não cursado — `go test ./labs/19-capstone-sre/ -v` passa sem rede/infra (32 funções de teste, grafo inteiro com router/grader falsos); as três execuções de ponta a ponta (aprovação com ticket, negação sem ticket, segunda triagem citando o postmortem da primeira) rodaram contra Gemini + Qdrant reais; `TestLoopCloses_PostmortemBecomesSearchableAfterReingest` e `TestReingestPostmortem_SameInvocationDoesNotDuplicate` passaram contra Qdrant real (Task 7 — ver saída literal em `HISTORICO.md`); HITL durável (`ADK_LAB_SESSION=sqlite` + `resume`) sobreviveu matar o processo de verdade, documentado no próprio README do lab | 0/4 | — |

## Dúvidas em aberto

- **Nenhuma dúvida em aberto herdada da Task 7 sobre o Lab 00.** A
  investigação inicial tratou a alucinação do modelo na pergunta de
  smoke-test como uma falha do lab a resolver; não é. Os 4 critérios de
  sucesso do `labs/00-setup/README.md` são sobre mecânica (responder no
  terminal, servir a Web UI, o learner apontar a linha certa em `main.go`,
  erro legível sem API key) e nenhum exige exatidão factual — os quatro
  passaram. O que estava errado era a expectativa extra escrita no *plano*
  da Task 7. Ver "Decisões e descobertas" em [`HISTORICO.md`](HISTORICO.md) para o
  achado completo, que agora
  também é conteúdo pedagógico no próprio README do Lab 00.

## O que fazer a seguir (para quem retomar este curso)

- **Cursar os labs de verdade.** Todo lab está marcado "implementado, não
  cursado" na tabela acima — o trabalho desta e das tasks anteriores foi
  escrever, revisar e validar os 20 labs, não resolver os exercícios como
  aluno. Comece pelo Lab 00 (`make run-00`) e siga a Trilha do `README.md`;
  a "escada de dicas" deste `CLAUDE.md` é para essa fase.
- **Rotacionar as credenciais listadas no achado acima** antes de
  qualquer sessão futura de trabalho neste repositório ou em qualquer
  outro que compartilhe o mesmo shell.
- **Habilitar o GitHub Pages uma vez**, em Settings → Pages → Source
  → branch `gh-pages` (o workflow já publica a branch a cada push relevante
  em `main`; falta só apontar o Pages para ela — é uma configuração de
  repositório, não algo que um commit resolve).
- **Módulo 6 (Labs 14-18) e o Capstone (Lab 19) só têm valor cursados.**
  Em particular, o Lab 19 é o único lugar do curso onde os padrões dos
  Labs 01-18 aparecem compostos sob pressão de um cenário realista — vale
  rodar o `console` de ponta a ponta (Passo a passo 3-5) antes de mexer em
  qualquer outra coisa do repositório.
- **Nenhum lab novo está planejado.** O `README.md`'s "Progressão" cobre os
  sete módulos por completo; a próxima extensão natural (se houver) seria
  um Lab 20 sobre um tópico ainda não coberto pelo v2.1.0 do ADK — não algo
  para inventar sem necessidade real primeiro.
