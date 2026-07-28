# Soluções — Lab 05

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — fixed vs. section chunker | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — `topK` baixo vs. alto | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 3 — `TaskType` errado na query | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 4 — `rag.Retriever` sobre pgvector | [`exercicio-4-pgvector/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/05-rag-fundamentos/solucao/exercicio-4-pgvector) |

Os exercícios 1–3 são de diagnóstico — não há um "programa certo" para
escrever, só um experimento para rodar e uma conclusão para tirar da saída
real; ver a seção Exercícios do README do lab, que já traz os achados
observados durante a implementação.

## Exercício 4 — `rag.Retriever` sobre PostgreSQL + pgvector

### O que existe

- [`exercicio-4-pgvector/pgvector.go`](exercicio-4-pgvector/pgvector.go) —
  `Store`, implementando `rag.Retriever` e `rag.Ingester`.
- [`exercicio-4-pgvector/pgvector_test.go`](exercicio-4-pgvector/pgvector_test.go) —
  `//go:build integration`; roda `rag.RetrieverContract` (o mesmo teste que
  `rag.QdrantStore` passa) contra `Store`, mais um teste de idempotência de
  ingestão.
- [`exercicio-4-pgvector/main.go`](exercicio-4-pgvector/main.go) — o
  `main.go` do lab (`../../main.go`), copiado quase byte a byte. A tool
  `search_runbooks`, a `Instruction` do agente e o wiring do launcher são
  idênticos; a única diferença é a linha de construção do store:

  ```go
  // lab (Qdrant):
  store, err := rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
  // este arquivo (pgvector):
  store, err := New(ctx, pgvectorConfig(), embedder)
  ```

  Tudo o resto — a tool, a `Instruction`, o launcher — nem sabe que o
  backend trocou, porque tudo depende só de `rag.Retriever`.

### Por que esta prova exigiu mexer em `rag/`, e não só em `solucao/`

Ao tentar chamar `rag.RetrieverContract` de dentro de
`exercicio-4-pgvector` (um pacote diferente de `rag`), a build falhou com
`undefined: rag.RetrieverContract`, apesar do símbolo ser exportado. A causa:
`RetrieverContract` vivia em `rag/retriever_test.go` — um arquivo
`_test.go`. Go nunca compila arquivos `_test.go` de um pacote no artefato
que outros pacotes importam, exportado ou não; isso não é uma
particularidade deste repositório, é uma regra do toolchain. Um
`RetrieverContract` definido ali só era alcançável de dentro do próprio
pacote `rag` (como `qdrant_integration_test.go` já fazia, chamando-o sem
qualificador porque está no mesmo pacote) — nunca de um pacote de
implementação externo, como este.

A correção: `RetrieverContract` (e `contractCorpus`, seu fixture interno)
foram movidos para [`../rag/contract.go`](../rag/contract.go) — um arquivo
regular, não `_test.go`, no mesmo pacote `rag`. É o mesmo padrão que a
biblioteca padrão do Go usa para exatamente este problema (por exemplo,
`testing/fstest.TestFS`, um "conformance test" para `fs.FS` empacotado como
código regular, especificamente para que outros pacotes possam chamá-lo dos
seus próprios arquivos `_test.go`). `rag/retriever_test.go` ficou só com
`fakeEmbedder`, `TestSliceRetriever_Contract` e `TestCosine` — nenhum teste
foi removido, só reorganizado; `go test ./labs/05-rag-fundamentos/rag/`
continua verde, e agora `rag.RetrieverContract` é de fato chamável de
qualquer pacote, como o Exercício 4 (e qualquer implementação futura de
`Retriever`, nesta ou em outra lab) precisa.

### Driver Postgres: `pgx/v5`, não GORM

O módulo já depende de `gorm.io/gorm` (Lab 03 usa `session/database` sobre
SQLite via `glebarez/sqlite`), então a primeira pergunta foi se dava para
reaproveitar GORM aqui em vez de trazer uma dependência nova. Resposta:
não sem trazer uma dependência nova de qualquer jeito — só o dialector
SQLite está no `go.mod`, não `gorm.io/driver/postgres`. E esse dialector,
por baixo, é construído sobre `pgx/v5` no modo `stdlib` (`database/sql`) —
ou seja, escolher GORM aqui significaria adicionar duas dependências
diretas (GORM-Postgres e, transitivamente, `pgx/v5` de qualquer forma) para
acabar rodando sobre a mesma biblioteca de baixo nível, com uma camada de
ORM/query builder no meio que este código não precisa: `Store` só faz
`CREATE EXTENSION`/`CREATE TABLE`/`CREATE INDEX` na criação e duas queries
parametrizadas (`INSERT ... ON CONFLICT` em lote, `SELECT ... ORDER BY
embedding <=> $1 LIMIT $2`). Ir direto a `pgx/v5` — a mesma decisão que
`rag/qdrant.go` já toma para Qdrant, falando com o `github.com/qdrant/
go-client` diretamente em vez de por trás de uma abstração genérica de
banco — é uma dependência a menos para o mesmo resultado, e dá acesso cru
ao operador `<=>` do pgvector e a `pgx.Batch`, que um query builder só
atrapalharia.

`github.com/pgvector/pgvector-go` entra só para
`pgvector.Vector.String()`/`.Parse()` — formatar `[]float32` como o literal
de texto `"[0.1,0.2,...]"` que a função de entrada do pgvector espera.
Registrar o codec binário do pgvector no `pgx.TypeMap` (a rota "mais
produção", evitando o round-trip texto→binário por vetor) foi
deliberadamente descartada: exigiria ensinar o `pgx` sobre um tipo de
extensão do Postgres antes de qualquer query rodar, cerimônia de
infraestrutura que este lab evita nos dois backends (Qdrant também não
precisa de nada parecido). O `id TEXT PRIMARY KEY` usa `Chunk.ID`
diretamente — ao contrário do Qdrant, que exige derivar um UUID
(`chunkPointID`), Postgres não tem essa restrição, então `ON CONFLICT (id)
DO UPDATE` basta para a mesma idempotência.

### Verificação de ponta a ponta (rodada de verdade)

```bash
make infra-up-pgvector
```
```
 Container adk-labs-pgvector Started
```

```bash
PGVECTOR_DSN="postgres://adk:adk@localhost:5433/adklabs?sslmode=disable" \
  go test -tags=integration ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/ -v -count=1
```
```
--- PASS: TestPgvectorStore_Contract (0.03s)
    --- PASS: TestPgvectorStore_Contract/topK_is_respected (0.00s)
    --- PASS: TestPgvectorStore_Contract/results_are_ordered_by_descending_score (0.00s)
    --- PASS: TestPgvectorStore_Contract/topK_larger_than_the_corpus_returns_everything,_no_error (0.00s)
    --- PASS: TestPgvectorStore_Contract/partial_topK_returns_the_best_K,_not_merely_a_sorted_K (0.00s)
    --- PASS: TestPgvectorStore_Contract/topK_<=_0_is_an_error (0.00s)
    --- PASS: TestPgvectorStore_Contract/empty_query_is_an_error (0.00s)
    --- PASS: TestPgvectorStore_Contract/every_returned_chunk_exists_in_the_ingested_corpus (0.00s)
    --- PASS: TestPgvectorStore_Contract/the_exact_text_of_a_chunk_ranks_that_chunk_first (0.00s)
--- PASS: TestPgvectorStore_IngestIsIdempotent (0.01s)
    pgvector_test.go:166: row count after ingest #1: 3, after ingest #2: 3
PASS
ok  	github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/solucao/exercicio-4-pgvector	0.043s
```

8/8 subtestes do contrato — incluindo `partial_topK_returns_the_best_K`, o
que teria pego um `ORDER BY embedding <=> $1 DESC` invertido por engano
(cosine distance ascendente é o correto; descendente devolveria o pior K,
não o melhor). Idempotência confirmada por contagem de linhas, não "no
olho": 3 → 3.

Agente real, mesma pergunta do lab, servido inteiramente por pgvector:

```bash
go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector ingest
```
```
ingest ok: 6 documentos, 36 chunks (chunker=section), tabela "adk_labs_05_runbooks"
```

```bash
printf 'como mitigo latência alta no checkout-api?\n' \
  | go run ./labs/05-rag-fundamentos/solucao/exercicio-4-pgvector console
```

Resposta observada — mesma citação de fonte/seção e mesmo fato distintivo
(`DB_POOL_MAX_CONNS` 50→200) que a versão Qdrant do lab:

> De acordo com o `runbook-checkout-latency.md`, seção `Mitigation`, as
> ações para mitigar a alta latência no `checkout-api` são: 1. Aumentar o
> limite do pool de conexões... Eleve `DB_POOL_MAX_CONNS` de 50 (padrão)
> para 200 via valores do Helm (`db.pool.maxConns=200`). [...]

Idempotência confirmada também no pipeline real (embeddings Gemini, não o
`fakeEmbedder` dos testes): reingestão do corpus completo sobre uma tabela
já populada manteve **36** linhas (`SELECT COUNT(*) FROM
adk_labs_05_runbooks`), a mesma contagem do primeiro ingest.

```bash
make infra-down
```

Nenhuma linha de `main.go` (tool, `Instruction`, launcher) precisou mudar
entre a versão Qdrant e esta — só a linha de construção do store, como o
Exercício 4 pede.
