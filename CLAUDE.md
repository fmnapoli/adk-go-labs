# CLAUDE.md

Fatos sobre este repositório. O **comportamento** de tutoria não mora aqui:

- **Papel de tutor**, escada de dicas, regra da solução e regra de verificar
  API → output style `tutor-adk` (`.claude/output-styles/tutor-adk.md`),
  ativado por `.claude/settings.json` e sempre carregado.
- **Conduzir um lab** (perguntas de verificação, exercício quebrado,
  progresso) → skill `tutoring-labs`.
- **Editar README de lab ou o site** → skill `editing-course-docs`.

## O que é

Curso de 20 labs (00–19) sobre o Google ADK para Go v2,
`google.golang.org/adk/v2 v2.1.0`. Todos implementados, revisados e
validados. Publicado em <https://fmnapoli.github.io/adk-go-labs/>.

O aluno é engenheiro de plataforma sênior, fluente em Go e Kubernetes. O
material nunca explica Go — só ADK e padrões de agentes/RAG.

## Layout

- `labs/NN-nome/` — um `main.go` completo e funcional por lab, mais os
  testes. Os exercícios pedem para modificá-lo.
- `labs/NN-nome/solucao/` — soluções de referência, **nunca** substituindo o
  `main.go` principal do lab.
- `docs/labs/*` — symlinks para `labs/*`; não há conteúdo duplicado.
- `reference/adk-go` — clone oficial fixado na tag `v2.1.0`. Gitignored,
  recriado por `make setup`. É a fonte de verdade da API.
- `internal/labkit` — boilerplate de setup compartilhado, a partir do Lab 01.
  O Lab 00 faz à mão de propósito.

## Comandos

- `make setup` — valida toolchain e credenciais, clona/atualiza a referência.
- `make run-NN [ARGS="web webui api"]` — roda um lab. A Web UI precisa dos
  dois sublaunchers: `webui` serve o front em `/ui/`, `api` serve a REST API
  em `/api`. Só `webui` carrega a página e dá 404 em `/api/list-apps`.
- `make test` — testes (nenhum depende de LLM).
- `make lint` — `golangci-lint run ./...`.
- `make infra-up` / `make infra-up-pgvector` / `make infra-up-jaeger` /
  `make infra-down` — infra dos labs de RAG e telemetria.

## Convenções

- Prosa (READMEs, comentários de alto nível) em pt-BR; identificadores de
  código em inglês, como o resto do ecossistema Go.
- `PROGRESS.md` é o diário do aluno (lab atual, exercícios, dúvidas);
  `HISTORICO.md` é o registro de como o curso foi construído. Acrescente nos
  dois, nunca apague. Numa sessão de tutoria só o `PROGRESS.md` interessa.
- Um conceito novo por lab.

## O que NÃO fazer

- Não refatorar labs anteriores "de passagem" — a progressão é didática, não
  técnica; um lab anterior "melhorado" quebra a comparação que o lab atual
  depende dele fazer.
- Não introduzir dependências novas no `go.mod` sem perguntar.
- Não usar API do ADK que um lab anterior ainda não ensinou, mesmo que seja a
  forma "mais correta" de resolver o problema atual.
- Não commitar `.env` nem `reference/` (ambos no `.gitignore` — mantenha
  assim).
