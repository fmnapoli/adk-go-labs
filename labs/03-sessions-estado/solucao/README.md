# Soluções — Lab 03

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — `{incidents_seen?}` → `{incidents_seen}` | Diagnóstico, ver abaixo (sem diretório próprio) |
| 2 — remover o caso `[]any` de `toStringSlice` | Diagnóstico, ver abaixo (sem diretório próprio) |
| 3 — inspecionar o SQLite fora de um agente | [`exercicio-3-inspetor/main.go`](exercicio-3-inspetor/main.go) — `go run ./labs/03-sessions-estado/solucao/exercicio-3-inspetor [db-path]` |
| 4 — trocar SQLite por PostgreSQL | Diagnóstico, ver abaixo (sem diretório próprio) |

Os exercícios 1, 2 e 4 são de diagnóstico — não há um "programa certo" para
escrever, só uma pergunta para responder rodando o lab e observando o
comportamento real.

## Exercício 1 — diagnóstico

Trocando `{incidents_seen?}` por `{incidents_seen}` e invocando numa sessão
nova (`go run ./labs/03-sessions-estado console`, primeira mensagem), o erro
real observado (rodando de verdade, backend in-memory) é:

```
AGENT_ERROR: failed to append instructions: failed to inject session state into instruction: state key does not exist
```

A camada é a de resolução de template da `Instruction`, **antes** de
qualquer chamada ao modelo e antes de qualquer tool ser considerada:
`instructionsRequestProcessor` → `appendInstructions` → `InjectSessionState`
→ `replaceMatch`
(`reference/adk-go/internal/llminternal/instruction_processor.go:41`,
`:121-160`). O `?` é detectado em `:124-127`, que o remove do nome da
variável e liga a flag `optional`. Sem o `?`, `replaceMatch` propaga o erro
que `ctx.Session().State().Get(varName)` devolve —
`session.ErrStateKeyNotExist` (`session/session.go:271-272`) — sem tentar
suavizar; com `?`, o mesmo erro vira só `("", nil)`
(`instruction_processor.go:137`). Ou seja: o erro nem chega a montar o
request para o Gemini. É um erro 100% do lado ADK, de contrato de template
mal formado contra o state — o mesmo tipo de erro que Lab 02 descreve para
`{investigation?}` faltando o `?`.

## Exercício 2 — diagnóstico

Removendo o `case []any:` de `toStringSlice` (só sobra `nil`, `[]string` e o
`default` de erro), `go test ./labs/03-sessions-estado/` continua **passando**
para os dois primeiros casos de `TestAppendIncident` (`raw` `nil` ou já
`[]string`) e `TestAppendIncident_RejectsUnknownShape` também passa — mas os
dois subtestes que passam `[]any` (`"state vindo do SQLite devolve []any"` e
`"deduplica repetido"`) falham, porque agora caem no `default` e voltam erro
em vez do `[]string` esperado. Ou seja: **o teste já cobre exatamente esse
bug** — não é preciso rodar o lab de verdade para descobrir que ele existe,
só para ver a forma que ele toma em produção.

Rodando de verdade (evidência real, capturada com o inspetor do exercício
3):

- **In-memory, um turno**: passa sem problema — `raw` nunca é `[]any` nesse
  backend, então o `case` removido nunca fazia falta.
- **SQLite, dois turnos na mesma sessão** (`resume`): o primeiro turno grava
  normalmente (`raw` é `nil`, cai no primeiro `case`). No segundo turno,
  `ctx.State().Get("incidents_seen")` devolve `[]any{"checkout-api/SEV2"}` —
  o round-trip por JSON — e cai no `default`, devolvendo
  `fmt.Errorf("state[\"incidents_seen\"] is []interface {}, want []string or []any", ...)`
  como `error` da tool. **Isso não aparece como um crash nem como uma
  mensagem de erro visível ao usuário.** O `error` da tool vira uma
  `FunctionResponse` de erro (mesmo mecanismo do Lab 01: "esse erro sobe até
  o handler do `functiontool`... o modelo vê algo equivalente a uma
  exceção"); na prática observada, o modelo tentou a tool de novo mais de
  uma vez (vários eventos com texto vazio na sequência) e terminou
  respondendo ao usuário **"Incidente SEV1 no serviço `auth-gateway` foi
  registrado com sucesso."** — uma afirmação falsa. Conferindo com o
  inspetor do exercício 3, o `state final` da sessão continuava só com
  `checkout-api/SEV2`: o segundo incidente nunca foi persistido, apesar do
  modelo ter dito que sim.

A lição dobra sobre a do Lab 01: erro de protocolo (`error` de Go) vira
`FunctionResponse` de erro, e o modelo tende a tentar se recuperar — mas
"se recuperar" pode significar simplesmente desistir de chamar a tool de
novo e confabular um resultado de sucesso para não deixar o usuário sem
resposta. **Não dá para confiar na resposta em prosa do agente como prova de
que um `Set` no state funcionou** — é preciso checar o state (ou, em
produção, o log/evento) de verdade, exatamente o que o inspetor do
exercício 3 faz.

## Exercício 3 — inspetor de sessões

Ver [`exercicio-3-inspetor/main.go`](exercicio-3-inspetor/main.go).

Roda contra o `data/sessions.db` produzido pelo Passo a passo 3 do lab
principal (ou qualquer outro `.db` passado como argumento). Usa só
`session.Service.List` e `.Get` — a mesma interface que `runner.Run` usa por
baixo — e imprime, por sessão: os eventos em ordem com o `StateDelta` de
cada um, e o state final com o tipo Go concreto de cada valor (`%T`), que é
o que deixa o round-trip `[]string` → `[]any` visível sem precisar instrumentar
nada.

Saída real, contra a sessão `incident-42` criada no Passo a passo 3 do lab:

```
=== app="sessions_lab_resume" user="sre_user" — 1 sessão(ões) ===

--- sessão incident-42 (última atualização 2026-07-27T20:35:49-03:00) ---
eventos, em ordem:
  [1] author=user               stateDelta=map[] texto="registre um incidente SEV1 no auth-gateway"
  [2] author=incident_recorder  stateDelta=map[] texto=""
  [3] author=incident_recorder  stateDelta=map[incidents_seen:[auth-gateway/SEV1]] texto=""
  [4] author=incident_recorder  stateDelta=map[] texto="Incidente SEV1 no serviço `auth-gateway` foi registrado com sucesso."
  [5] author=user               stateDelta=map[] texto="quais incidentes você já viu nesta conversa?"
  [6] author=incident_recorder  stateDelta=map[] texto="Até o momento, o único incidente registrado nesta conversa é:\n\n* **auth-gateway** (SEV1)"
state final:
  incidents_seen = []interface {}{"auth-gateway/SEV1"} ([]interface {})
```

O evento `[3]` é o `record_incident` gravando — repare que o `StateDelta`
está no evento da CHAMADA da tool (o turno de function-response), não no
evento de texto final `[4]`: é a prova direta de que `ctx.State().Set`
pendura o delta no evento que está sendo montado naquele momento, como a
seção Teoria do README descreve.

## Exercício 4 — diagnóstico

`session/database.NewSessionService` tem esta assinatura
(`reference/adk-go/session/database/service.go:44`):

```go
func NewSessionService(dialector gorm.Dialector, opts ...gorm.Option) (session.Service, error)
```

Nada no resto do pacote `session/database` — nem `AutoMigrate`, nem
`Create`/`Get`/`List`/`Delete`/`AppendEvent` — depende de SQLite
especificamente; tudo passa pelo `*gorm.DB` que `gorm.Open(dialector, ...)`
devolve. A troca em `newSessionService` (`main.go`) é só a linha do
dialector:

```go
// antes
svc, err := database.NewSessionService(sqlite.Open(dbPath), quietGorm)

// depois — gorm.io/driver/postgres é a única dependência nova
import "gorm.io/driver/postgres"

dsn := "host=localhost user=adk password=adk dbname=adklabs port=5433 sslmode=disable"
svc, err := database.NewSessionService(postgres.Open(dsn), quietGorm)
```

`AutoMigrate(svc)` continua idêntico — ele só faz um type assertion para
`*databaseService` e chama `db.AutoMigrate(...)` do GORM, que sabe gerar
DDL apropriado para o dialect configurado. A tool `record_incident`, o
agente, o `runResume` — nada disso enxerga ou precisa saber qual banco está
por trás de `session.Service`. É a mesma prova do Lab 01 sobre
`tool.Tool` (trocar a implementação não muda quem a consome), agora um
nível abaixo, na camada de persistência.

Não faz parte desta solução baixar `gorm.io/driver/postgres` como
dependência nova do módulo só para este exercício — ele muda o `go.mod` do
lab inteiro por um exercício opcional. Se for rodar de verdade: `make
infra-up-pgvector` sobe o Postgres em `localhost:5433` (db `adklabs`, user
`adk`, senha `adk`); `go get gorm.io/driver/postgres` antes de compilar.
