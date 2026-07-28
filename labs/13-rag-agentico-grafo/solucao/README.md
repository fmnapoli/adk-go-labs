# Soluções — Lab 13

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — o par-armadilha com um grader em cima | Diagnóstico, ver `../README.md` (Exercícios) — sem diretório próprio, é uma pergunta a rodar contra o grafo principal |
| 2 — `maxIterations = 0` | Diagnóstico, ver `../README.md` (Exercícios) — edite a constante em `../main.go` e rode de novo |
| 3 — `retryTopKStep`/`defaultTopK` | Diagnóstico, ver `../README.md` (Exercícios) — edite as constantes em `../main.go` e rode de novo |
| 4 — o grader em loop sem limite de iterações (quebrado de propósito) | [`exercicio-4-loop-sem-limite/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite) |

Os exercícios 1-3 são experimentos contra o grafo do lab principal — sem
"programa certo" à parte, só uma constante para mudar ou uma pergunta para
rodar. O exercício 4 é o único com um diretório próprio: precisa de uma
cópia do grafo com a proteção removida de propósito, não dá para reproduzir
mudando uma constante do lab principal.

## Exercício 4 — o grader em loop sem limite de iterações

### O que existe

[`exercicio-4-loop-sem-limite/main.go`](exercicio-4-loop-sem-limite/main.go)
duplica `loopState`/`rewriteQuery`/`retrieveChunks`/o grader/`routeGrade`
de `../main.go` — mesma convenção de duplicação intencional dos Labs
07-12 — com uma mudança cirúrgica: `decideRouteUnbounded(g grade) string`
é `decideRoute` (`../grade.go`) com os parâmetros `iter`/`maxIter`
REMOVIDOS da assinatura. Não é que o corte de orçamento esteja com um bug
— é que ele não existe: a função não tem NENHUM jeito de saber quantas
vezes o loop já rodou, porque ninguém a informa.

### Rodando de verdade

O programa não impõe nenhum limite interno — de propósito, é o ponto do
exercício. Quem chama precisa impor um de fora:

```bash
timeout 60s go run ./labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite
```

Saída real (pergunta deliberadamente fora do corpus — rotação de chaves
IAM da AWS, que não existe em nenhum dos 6 runbooks):

```
iteration 1: verdict="retry" reasoning="..." -> route="retry"
iteration 2: verdict="retry" reasoning="..." -> route="retry"
...
iteration 19: verdict="retry" reasoning="..." -> route="retry"
```

**19 chamadas reais de grade em 60 segundos, todas `retry`, nenhuma jamais
`sufficient`.** O processo só parou porque `timeout` matou o processo
(`exit code 124`) — nada dentro do programa jamais pediu para parar.
Transcrição completa e discussão no relatório m5-task-3 e em
[`../README.md`](../README.md) (Exercícios, item 4).

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/13-rag-agentico-grafo/... && go vet ./labs/13-rag-agentico-grafo/...
```
```
(sem output — build e vet limpos)
```

```bash
golangci-lint run ./labs/13-rag-agentico-grafo/...
```
```
0 issues.
```
