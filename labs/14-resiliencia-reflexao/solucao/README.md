# Soluções — Lab 14

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — `none` vs. `default` vs. `tuned`, custo real | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — `retryandreflect` sem `ShouldRetry`, sobre um erro permanente | Diagnóstico, ver `../README.md` (transcrição real na Teoria) |
| 3 — `ShouldRetry` sempre `true`, quebrado de propósito | [`exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/14-resiliencia-reflexao/solucao/exercicio-3-quebrado) |

Os exercícios 1 e 2 são de observação/diagnóstico sem um "programa certo" à
parte — a seção Exercícios e a Teoria do README do lab já trazem os
comandos e as transcrições reais que respondem as perguntas.

## Exercício 3 — `ShouldRetry` sempre `true`

### O que existe

[`exercicio-3-quebrado/main.go`](exercicio-3-quebrado/main.go) é um
programa standalone (não importa nada de `../../flaky.go` ou `../../main.go`
— um `package main` não pode importar outro `package main`; a duplicação da
semântica de `ErrPermanent` aqui é intencional) com um único nó
(`always-fails`) cujo `RetryConfig.ShouldRetry` é `alwaysRetry`:

```go
func alwaysRetry(error) bool { return true }
```

aplicado a um erro que NUNCA muda, porque o input nunca muda:

```go
return "", fmt.Errorf("restart_service: unknown service %q: %w", service, errAlwaysUnknownService)
```

### O custo, medido de verdade

```bash
go run ./labs/14-resiliencia-reflexao/solucao/exercicio-3-quebrado
```
```
attempts made: 5 (MaxAttempts=5 — every single one of them, since ShouldRetry never says no)
wall-clock elapsed: 3.002985804s (200ms + 400ms + 800ms + 1600ms backoff between attempts 1-5, spent for zero chance of success)
final error: restart_service: unknown service "shadow-billing": permanent client error: service does not exist
was it ever going to succeed? no — errAlwaysUnknownService never changes, and neither does the input
```

`MaxAttempts=5`, `InitialDelay=200ms`, `BackoffFactor=2.0` — as 4 esperas
entre as 5 tentativas somam `200+400+800+1600 = 3000ms`, e o número medido
(`3.002985804s`) bate quase exato. Cinco tentativas, cinco falhas idênticas,
3 segundos inteiros de espera — tudo isso para um resultado que a PRIMEIRA
tentativa já sabia. O consertos é trivial: trocar `alwaysRetry` por algo
como `classifyErr` (`../../flaky.go`), que teria devolvido `false` na
primeira falha e economizado as 4 esperas inteiras.

### Diferente do exercício quebrado do Lab 13

O Lab 13 (`labs/13-rag-agentico-grafo/solucao/exercicio-4-loop-sem-limite`)
gasta dinheiro de verdade — cada iteração é uma chamada paga de LLM, e só um
`timeout` externo (não nada dentro do programa) interrompe. Este exercício é
100% offline e determinístico: sem LLM, sem rede, sem custo real além do
tempo de parede medido acima — seguro rodar sem `timeout` externo, e o
processo termina sozinho depois dos 3 segundos.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/14-resiliencia-reflexao/... && go vet ./labs/14-resiliencia-reflexao/...
```
```
(sem output — build e vet limpos)
```
