# Soluções — Lab 11

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — provocar `ErrInvalidResumeResponse` | Diagnóstico, ver `../README.md` (Exercícios e Troubleshooting — sem diretório próprio) |
| 2 — provocar `ErrNothingToResume` | Diagnóstico, ver `../README.md` (Exercícios e Troubleshooting — sem diretório próprio) |
| 3 — migrar de handoff para re-entry | [`exercicio-3-reentry/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/11-human-in-the-loop/solucao/exercicio-3-reentry) |
| 4 — resume não idempotente (quebrado de propósito) | [`exercicio-4-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/11-human-in-the-loop/solucao/exercicio-4-quebrado) |

Os exercícios 1 e 2 são reprodução de um erro específico contra o grafo do
lab principal, cobertos por teste (`TestGraph_ErrInvalidResumeResponse`,
`TestGraph_ErrNothingToResume` em `../approval_test.go`) e pela seção
Exercícios do README do lab — não têm um "programa certo" à parte.

## Exercício 3 — migrar de handoff para re-entry

### O que existe

[`exercicio-3-reentry/main.go`](exercicio-3-reentry/main.go) duplica
`RestartPlan`/`Approval`/`planFn`/`approveFn`/`executeFn` de `../../main.go`
byte a byte — a mesma convenção de duplicação intencional dos Labs 07-10 —
e roda o MESMO cenário (`auth-gateway`, `decision: approve`, **sem**
`reason`) contra os dois valores de `NodeConfig.RerunOnResume`, no mesmo
processo, imprimindo os dois `ExecuteResult` lado a lado.

### Rodando de verdade

```bash
go run ./labs/11-human-in-the-loop/solucao/exercicio-3-reentry
```

Saída real:

```
Mesmo cenário nos dois modos — auth-gateway, decision=approve, SEM reason:
  handoff (RerunOnResume=&false) -> {Decision:approve Detail:decision=approve reason=""}
  reentry (RerunOnResume=&true)  -> {Decision:approve Detail:decision=approve reason="no reason given (defaulted by approve node — only runs in re-entry mode)"}

DIFERENTE, como esperado:
  - handoff:  Resume() entrega a resposta validada DIRETO pro execute (resume.go:167-179);
              approveFn NUNCA roda de novo, então o default de Reason nunca aplica.
  - reentry:  approve é reativado do zero; approveFn roda de novo, vê Reason vazio via
              ctx.ResumedInput, e aplica o default — que chega até execute.
```

### Por que a diferença é essa, e só essa

O `plan` e o `execute` do cenário são idênticos nos dois modos — a única
variável é `NodeConfig.RerunOnResume` no nó `approve`. Em handoff,
`Workflow.Resume` (`resume.go:167-179`) trata a resposta validada como o
Output do nó que pausou e a entrega DIRETO ao sucessor; `approveFn` nunca
roda de novo, então o `if approval.Reason == "" { ... default ... }` dentro
dela nunca executa. Em re-entry (`resume.go:155-166`), o nó é reativado do
zero — `approveFn` roda de novo, `ctx.ResumedInput` devolve a mesma
resposta validada, e desta vez o código depois dela roda, aplicando o
default. Não é um bug em nenhum dos dois modos — é a definição literal da
diferença entre eles: handoff pula o corpo do nó no resume, re-entry não.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/11-human-in-the-loop/... && go vet ./labs/11-human-in-the-loop/...
```
```
(sem output — build e vet limpos)
```

```bash
golangci-lint run ./labs/11-human-in-the-loop/...
```
```
0 issues.
```

## Exercício 4 — resume não idempotente (quebrado de propósito)

### O que existe

[`exercicio-4-quebrado/main.go`](exercicio-4-quebrado/main.go) é um
programa standalone com um ÚNICO nó re-entry
(`NodeConfig{RerunOnResume: &true}`) que junta "pedir aprovação" e
"executar":

```go
func restartFn(ctx agent.Context, service string, emit func(*session.Event) error) (string, error) {
    act := atomic.AddInt32(&activations, 1)
    if !fix {
        preDetail = doRestart() // efeito colateral — ANTES de perguntar
    }
    reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{...})
    ...
    approved := strings.EqualFold(fmt.Sprint(reply), "yes")
    if !approved { return "", fmt.Errorf("rejected by operator") }
    if fix {
        detail = doRestart() // efeito colateral — DEPOIS de aprovar
    }
    ...
}
```

`doRestart` incrementa `restartCount` (atômico) só quando o "restart"
realmente dispara. `activations` conta quantas vezes o CORPO do nó rodou
nesta invocation — sempre 2 quando o humano responde "yes" (1 pass
inicial que pausa, 1 reativação depois do resume), nos dois modos
(quebrado e `FIX=1`).

### Pergunta do exercício

Um nó `RerunOnResume = &true` cujo efeito colateral está ANTES do ponto de
pausa no corpo da função. O que acontece quando ele é reativado no
resume — o efeito colateral roda de novo, ou só a parte depois de
`ResumeOrRequestInput`?

### A resposta — confirmada rodando de verdade

Re-entry re-roda a FUNÇÃO INTEIRA do zero — não "retoma de onde parou".
Qualquer código ANTES do `ResumeOrRequestInput` roda de novo, mesmo que já
tenha rodado com sucesso na primeira ativação:

```bash
printf 'auth-gateway\nyes\n' | go run ./labs/11-human-in-the-loop/solucao/exercicio-4-quebrado console
```

Saída real (stdout — `Agent ->` mistura texto de `log.Print`, que vai pra
stderr, com o output do nó; rodando com `2>/dev/null` só a linha final
`BROKEN: ...` aparece):

```
User -> 
Agent -> 2026/07/28 02:50:19 activation #1: side effect fired — restart real-execution #1 for auth-gateway

Agent -> Approve restart of auth-gateway? (yes/no)
User -> 
Agent -> 2026/07/28 02:50:19 activation #2: side effect fired — restart real-execution #2 for auth-gateway
2026/07/28 02:50:19 BROKEN: node reactivated 2 time(s), side effect fired 2 time(s) for 1 approved restart — restart real-execution #2 for auth-gateway
BROKEN: node reactivated 2 time(s), side effect fired 2 time(s) for 1 approved restart — restart real-execution #2 for auth-gateway
User -> 
EOF detected, exiting...
```

O nó reativou 2 vezes (`activation #1`, `activation #2`) e o "restart"
disparou de verdade 2 vezes, PARA UMA ÚNICA aprovação do operador — a
primeira execução aconteceu ANTES do humano sequer ver o prompt. Não é um
erro (`err == nil`, o processo termina normalmente), não é uma
sobrescrita — é um efeito colateral físico repetido: se `restart` fosse
uma chamada de API de verdade, o serviço teria sido reiniciado duas vezes
por uma aprovação só.

### Como consertar — e a comparação lado a lado

Mover o mesmo bloco de código (`doRestart()`) pra DEPOIS da checagem de
aprovação — `FIX=1` aplica exatamente essa mudança, sem precisar de um
segundo binário:

```bash
printf 'auth-gateway\nyes\n' | FIX=1 go run ./labs/11-human-in-the-loop/solucao/exercicio-4-quebrado console
```

```
User -> 
Agent -> 
Agent -> Approve restart of auth-gateway? (yes/no)
User -> 
Agent -> 2026/07/28 02:50:22 activation #2: side effect fired — restart real-execution #1 for auth-gateway
2026/07/28 02:50:22 FIXED: node reactivated 2 time(s), side effect fired 1 time(s) for 1 approved restart — restart real-execution #1 for auth-gateway
FIXED: node reactivated 2 time(s), side effect fired 1 time(s) for 1 approved restart — restart real-execution #1 for auth-gateway
User -> 
EOF detected, exiting...
```

Com `FIX=1`, a ativação #1 não dispara mais o restart (ela só pergunta e
pausa) — só a ativação #2, depois de confirmar `approved`, dispara. O
nó ainda reativa 2 vezes (isso é inerente a re-entry, não muda), mas o
EFEITO COLATERAL só acontece 1 vez.

| | Quebrado (padrão) | `FIX=1` |
|---|---|---|
| Reativações do nó | 2 | 2 |
| Execuções reais do "restart" | **2** | **1** |
| Quando o restart dispara | Ativação #1 (ANTES de perguntar) e #2 | Só na #2 (DEPOIS de aprovar) |

### A lição geral (não específica deste exercício)

Em qualquer nó `RerunOnResume = &true`, tudo ANTES da chamada a
`ResumeOrRequestInput` (ou de um `ctx.ResumedInput` manual) roda em TODA
reativação — não só na primeira. A regra prática: efeitos colaterais
(chamadas de API, escritas em banco, mensageria) só podem ficar ANTES do
ponto de pausa se forem idempotentes por construção (uma chave de
idempotência estável entre reativações, checada antes de agir) ou se o nó
for handoff em vez de re-entry — handoff nunca reativa o corpo do nó, então
esse problema simplesmente não existe nele (ver `../README.md`, seção
Teoria, tabela "Handoff × re-entry").

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/11-human-in-the-loop/... && go vet ./labs/11-human-in-the-loop/...
```
```
(sem output — build e vet limpos)
```

```bash
golangci-lint run ./labs/11-human-in-the-loop/...
```
```
0 issues.
```
