# Soluções — Lab 19

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — o router ignorando um alerta saudável | Diagnóstico, ver `../README.md` (Exercícios) — sem diretório próprio, é uma pergunta a rodar contra o pipeline principal |
| 2 — o guardrail vetando sem depender do modelo se comportar mal | Diagnóstico, ver `../README.md` (Exercícios) — roda `TestGraph_GuardVetoesForbiddenAction` (`../main_test.go`) e lê `../guard.go` |
| 3 — HITL aprovando/negando, executor idempotente sob retry | Diagnóstico, ver `../README.md` (Exercícios) — roda o pipeline principal duas vezes (aprovado, negado) e uma terceira com `ADK_LAB_EXEC_FLAKE=2` |
| 4 — reingestão sem ID determinístico (quebrado de propósito) | [`exercicio-4-duplicacao-sem-uuid/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/19-capstone-sre/solucao/exercicio-4-duplicacao-sem-uuid) |

Os exercícios 1-3 são experimentos contra o pipeline principal — sem
"programa certo" à parte, só um comando pra rodar ou um teste pra ler. O
exercício 4 é o único com um diretório próprio: precisa de uma cópia da
reingestão com a garantia de idempotência removida de propósito, não dá
para reproduzir mudando uma flag do lab principal.

## Exercício 4 — reingestão sem ID determinístico

### O que existe

[`exercicio-4-duplicacao-sem-uuid/main.go`](exercicio-4-duplicacao-sem-uuid/main.go)
é um programa standalone que embeda um texto FIXO e faz upsert direto contra
Qdrant via `github.com/qdrant/go-client`, com uma única mudança cirúrgica em
relação a `../closeloop.go`'s `reingestPostmortem` (que delega a
`rag.QdrantStore`/`HybridStore.Ingest`, `labs/05-rag-fundamentos/rag`): o ID
do ponto é `uuid.New().String()` — aleatório, v4 — em vez de
`uuid.NewSHA1(namespace, []byte(chunkID))` (Lab 05's `chunkPointID`,
`qdrant.go:43`). Não é que a deduplicação esteja com um bug — é que ela não
existe: o programa não tem NENHUM jeito de saber que já viu este conteúdo
antes, porque o ID que ele gera não depende do conteúdo.

### Rodando de verdade

```bash
make infra-up
env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./exercicio-4-duplicacao-sem-uuid
env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./exercicio-4-duplicacao-sem-uuid
env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./exercicio-4-duplicacao-sem-uuid
```

Saída real, as três execuções (contagem de pontos com `doc_id` fixo, antes e
depois de cada upsert):

```
=== run 1 ===
pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 0
upsert ok: point id=43631673-0d8e-499e-8b78-e69538498aa6 (aleatório, uuid.New()) — NÃO derivado do conteúdo
pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 1
DUPLICOU: o mesmo conteúdo, reingerido, virou um ponto A MAIS — rode de novo para ver crescer.
=== run 2 ===
pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 1
upsert ok: point id=dd568c61-d515-4834-8070-1dc835c9bf24 (aleatório, uuid.New()) — NÃO derivado do conteúdo
pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 2
=== run 3 ===
pontos com doc_id="postmortem-exercicio-4-fixo" ANTES desta execução: 2
upsert ok: point id=b8722c8d-f11a-4ccf-90e3-098ffb0258d7 (aleatório, uuid.New()) — NÃO derivado do conteúdo
pontos com doc_id="postmortem-exercicio-4-fixo" DEPOIS desta execução: 3
```

**0 → 1 → 2 → 3.** O mesmo texto, byte a byte, reingerido três vezes,
virou três pontos distintos na mesma collection — cada execução paga uma
chamada real de embedding para reingerir algo que já estava lá.

### O contraste, também rodado de verdade

`../closeloop_integration_test.go`'s
`TestReingestPostmortem_SameInvocationDoesNotDuplicate` prova o oposto
contra a MESMA infra: chamar `reingestPostmortem` (produção) duas vezes com
o mesmo `invocationID` produz **1** ponto, não 2 — porque
`rag.HybridStore.Ingest` deriva o ID do ponto a partir de `Chunk.ID`
(estável, construído a partir do `invocationID`), não de um valor novo a
cada chamada.

```bash
env -u GOOGLE_API_KEY -u GEMINI_API_KEY go test -tags=integration \
  ../../ -run TestReingestPostmortem_SameInvocationDoesNotDuplicate -v
```
```
--- PASS: TestReingestPostmortem_SameInvocationDoesNotDuplicate (1.68s)
    reingested twice, same invocationID: 1 matching point(s) (want 1)
```

### Verificação de ponta a ponta

```bash
go build ./labs/19-capstone-sre/... && go vet ./labs/19-capstone-sre/...
golangci-lint run ./labs/19-capstone-sre/...
```
```
(sem output do build/vet — limpos)
0 issues.
```
