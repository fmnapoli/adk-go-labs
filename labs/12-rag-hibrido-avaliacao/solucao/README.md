# Soluções — Lab 12

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — trocar `ADK_LAB_RETRIEVER` e observar o par-armadilha | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — `rerankBatch`/`rerankOverFetch` pequenos vs. grandes | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 3 — ler a tabela medida e escolher uma configuração | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 4 — golden set enviesado | [`exercicio-4-golden-enviesado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/12-rag-hibrido-avaliacao/solucao/exercicio-4-golden-enviesado) |

Os exercícios 1–3 são de diagnóstico — não há um "programa certo" para
escrever, só um experimento para rodar (trocar uma env var, reler a tabela
medida) e uma conclusão para tirar da saída real; ver a seção Exercícios do
README do lab, que já traz os achados observados durante a implementação.

## Exercício 4 — golden set enviesado

### O que existe

[`exercicio-4-golden-enviesado/main_test.go`](exercicio-4-golden-enviesado/main_test.go) —
`//go:build integration`, `package main` (não importa `../../golden.go`:
outro binário, símbolo não exportado — duplicação intencional, mesmo padrão
de `labs/05-rag-fundamentos/solucao/exercicio-4-pgvector/main.go`).

O arquivo faz duas coisas:

1. `honestSample()` — uma cópia de 8 dos 18 casos REAIS de
   [`../golden.go`](../golden.go), com `RelevantIDs` lidos do corpus, exatamente
   como o golden set de verdade do lab.
2. `buildBiasedGoldenSet(ctx, r, cases)` — a exercício em si: para cada
   pergunta de `honestSample`, chama `r.Retrieve(query, 1)` e grava o
   **top-1 do retriever atual** como se fosse a resposta certa. Essa é a
   ÚNICA diferença entre os dois golden sets: mesmas perguntas, `RelevantIDs`
   vindos de lugares diferentes (o corpus vs. o próprio retriever).

`TestBiasedGoldenSetIsTautologicallyPerfect` roda `rag.Evaluate` com o
MESMO retriever (a collection `adk_labs_12_dense`, já ingerida por
`go run ./labs/12-rag-hibrido-avaliacao ingest`) contra os dois golden sets.

### Rodado de verdade

```bash
make infra-up
go run ./labs/12-rag-hibrido-avaliacao ingest
QDRANT_URL=localhost:6334 go test -tags=integration \
  ./labs/12-rag-hibrido-avaliacao/solucao/exercicio-4-golden-enviesado/ -v -run Biased
```
```
=== RUN   TestBiasedGoldenSetIsTautologicallyPerfect
    main_test.go:168: honest golden set (RelevantIDs read from the corpus):        hit@3=1.000 MRR=0.812 (N=8)
    main_test.go:170: biased golden set (RelevantIDs = the retriever's own top-1): hit@3=1.000 MRR=1.000 (N=8)
--- PASS: TestBiasedGoldenSetIsTautologicallyPerfect (12.94s)
PASS
```

### Por que isso é o vício, não uma coincidência

`hit@3` não separa os dois golden sets aqui — o retriever denso já acerta
100% das 8 perguntas dentro do top-3, então tanto o honesto quanto o
enviesado batem 1.000 nessa métrica, e é fácil olhar só para essa linha e
concluir "os dois golden sets concordam, não tem problema". O `MRR` é onde
o vício fica visível: o honesto mede 0.812 — em pelo menos uma pergunta, o
chunk certo (o que uma pessoa lendo o corpus apontaria) não veio em
primeiro lugar, só dentro do top-3. O enviesado mede exatamente **1.000**,
sempre, e isso não é sorte: por construção, `RelevantIDs` do caso enviesado
É `results[0].Chunk.ID` da MESMA chamada `Retrieve` que `Evaluate` vai fazer
de novo internamente para pontuar aquele caso — perguntar "o top-1 do
retriever é o chunk certo?" quando o chunk certo FOI DEFINIDO como o top-1
do retriever é uma tautologia, não uma medição. Rode com um retriever pior
de propósito (por exemplo, `ADK_LAB_EMBED_MODEL` errado, ou um `topK` de 1
antes de reranking) e o MRR do golden set enviesado continua 1.000 — porque
ele mede "o retriever concorda consigo mesmo", que é verdade por definição,
não "o retriever está certo".

### A lição para golden sets reais

Um golden set cujo `RelevantIDs` vem de rodar o sistema e gravar o que ele
respondeu não detecta regressão nenhuma: se um deploy piorar o retriever,
as respostas "corretas" gravadas pioram junto, e a métrica continua
mostrando 100%. É exatamente o vício que [`../golden.go`](../golden.go)
evita, de propósito, derivando cada `RelevantIDs` de LER
`labs/05-rag-fundamentos/corpus/*.md` — nunca de rodar um retriever.

```bash
make infra-down
```
