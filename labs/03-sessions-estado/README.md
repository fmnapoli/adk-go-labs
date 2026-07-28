# Lab 03 — Sessions e estado

## Objetivo

Separar o que vive só num turno do que vive numa conversa inteira: uma tool
grava um fato no `session.State`, e um turno seguinte, na MESMA sessão, lê
esse fato de volta através de um template na `Instruction`. Trocar
`session.InMemoryService()` por `session/database.NewSessionService`
(SQLite via GORM) sem tocar uma linha do agente — as duas implementam a
mesma interface `session.Service`. E provar durabilidade de verdade: matar o
processo, subir um processo novo, retomar pelo mesmo session ID, e ver que a
conversa continua de onde parou — coisa que uma sessão em RAM não sobrevive.

## Conceitos

| Símbolo | Onde |
|---|---|
| `session.Service` (interface) | [`session/service.go:25`](https://github.com/google/adk-go/blob/v2.1.0/session/service.go#L25) |
| `session.InMemoryService` | [`session/service.go:35`](https://github.com/google/adk-go/blob/v2.1.0/session/service.go#L35) |
| `database.NewSessionService` | [`session/database/service.go:44`](https://github.com/google/adk-go/blob/v2.1.0/session/database/service.go#L44) |
| `session.Event` | [`session/session.go:94`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L94) |
| `session.EventActions.StateDelta` | [`session/session.go:236-238`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L236-L238) |
| `agent.Context.State()` | [`agent/context.go:148`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L148) |
| `agent.Context.Actions()` | [`agent/context.go:159`](https://github.com/google/adk-go/blob/v2.1.0/agent/context.go#L159) |
| `launcher.Config.SessionService` | [`cmd/launcher/launcher.go:59`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/launcher.go#L59) |

Não existe pacote `session/inmemory` importável — é fácil chutar esse nome
porque é o padrão de outros SDKs (e do adk-python). No adk-go,
`InMemoryService` mora dentro do próprio pacote `session`
(`session.InMemoryService()`), lado a lado com a interface `Service` que ela
implementa.

## Teoria

### Três camadas de escopo

O `session.State` é um `map[string]any`, mas as chaves não são todas iguais.
O prefixo decide o escopo (`reference/adk-go/session/session.go:255-269`):

| Prefixo | Escopo | Sobrevive a |
|---|---|---|
| (nenhum) | Sessão | turnos da mesma sessão — **não** entre sessões |
| `app:` | App inteiro | todas as sessões, todos os usuários do app |
| `user:` | Usuário | todas as sessões desse `user_id`, mesmo app |
| `temp:` | Invocação | descartada ao fim do turno — nunca persiste |

Este lab só usa o escopo de sessão (`incidents_seen`, sem prefixo). Os
outros dois existem no mesmo mapa e uma tool os leria/escreveria do mesmo
jeito — é um detalhe de nomenclatura de chave, não uma API diferente.

### State é a soma dos deltas dos eventos, não uma variável

A parte contraintuitiva: uma tool **não** tem uma referência mutável direta
ao mapa de state da sessão. `agent.Context.State().Set(chave, valor)`
(implementado por `callbackContextState.Set`,
`reference/adk-go/agent/common_context.go:441`) faz duas coisas:

1. grava em `ctx.Actions().StateDelta[chave]` — um mapa pendurado no
   `session.Event` que este turno está montando
   (`session.EventActions.StateDelta`, `session/session.go:236-238`);
2. grava também no mapa "ao vivo" da sessão em memória, para que uma leitura
   subsequente no MESMO turno já veja o valor novo.

Quando o turno termina, o runner chama `session.Service.AppendEvent` com
esse evento — e é aí que o delta vira parte do state persistido de verdade:
o backend in-memory faz `maps.Copy(session.state, event.Actions.StateDelta)`
dentro de `updateSessionState` (`session/inmemory.go:460-470`); o backend
`session/database` faz o equivalente numa transação SQL. Ou seja: **o
"estado da sessão" é a soma, na ordem, de todos os `StateDelta` que os
eventos daquela sessão carregam** — não uma variável que qualquer código
muta livremente. Essa indireção é o que torna a sessão inteira substituível
(trocar `InMemoryService` por `database.NewSessionService` não perde nada,
porque os dois só sabem aplicar deltas de eventos) e é a mesma mecânica que
sustenta isolamento de branch (Lab 09, campo `Event.Branch`) e HITL (Lab 11,
`Event.RequestedInput`): tudo no ADK que precisa ser replay-safe é
representado como evento + delta, nunca como mutação direta.

```mermaid
flowchart LR
    subgraph turno["um turno"]
        P["prompt"] --> LLM["modelo"] --> EV["session.Event"]
    end
    EV -->|"StateDelta"| ST["state da sessão<br/>map[string]any"]
    ST -->|"{incidents_seen?}"| P
    EV --> SVC{"session.Service"}
    SVC -->|InMemoryService| RAM["RAM — morre com o processo"]
    SVC -->|database.NewSessionService| DB["SQLite — sobrevive ao restart"]
```

### O round-trip que muda de tipo

`InMemoryService` guarda o valor Go exato que a tool escreveu: um
`[]string` volta como `[]string`. `session/database` serializa o state para
JSON antes de gravar (é assim que um `map[string]any` cabe numa coluna
relacional) e, na leitura, decodifica de volta com `encoding/json` — que não
sabe reconstruir `[]string`, só `[]any` cujos elementos são `string`. Código
que só trata `v.([]string)` funciona perfeitamente com `InMemoryService` e
quebra ao trocar para `session/database` — é exatamente o caso que
`state_test.go` cobre e que `appendIncident`/`toStringSlice` (`state.go`)
tratam.

### O que o console launcher não faz

Nenhum launcher do ADK (`console`, `web`, `universal` — conferido em
`reference/adk-go/cmd/launcher/**`) aceita um session ID por flag. O
console launcher sempre cria uma sessão nova, com ID gerado, a cada
processo — sem exceção
(`reference/adk-go/cmd/launcher/console/console.go:89-97`, o `Create` ali
nunca recebe `SessionID`). Isso é suficiente para provar "dois turnos, mesma
sessão, mesmo processo" (Passo 1) e "processo novo esquece" com
`InMemoryService` (Passo 2) — mas não dá pra retomar uma sessão específica
depois de matar o processo. Para isso, `main.go` deste lab implementa seu
próprio mecanismo mínimo (`runResume`): `session.Service.Get` com um ID
escolhido por quem chama; se não existir, `Create` com
`CreateRequest.SessionID` igual a esse mesmo ID
(`session/service.go:46-48`). Dali em diante ele fala com `runner.Run` como
qualquer launcher falaria — a única parte "sua" é a escolha do ID.

## Passo a passo

1. **In-memory, dois turnos, mesma sessão.**

   ```bash
   printf 'registre um incidente SEV2 no checkout-api\nquais incidentes você já viu nesta conversa?\n' \
     | make run-03
   ```

   O segundo turno responde com o incidente do primeiro — mesma sessão,
   mesmo processo, `session.State` fazendo a ponte.

2. **Matar e rodar de novo — sessão nova esquece.**

   ```bash
   printf 'quais incidentes você já viu nesta conversa?\n' | make run-03
   ```

   Processo novo, sessão nova (ID gerado, aleatório) — a resposta é que
   nenhum incidente foi visto. `InMemoryService` não tinha como lembrar: a
   sessão do passo 1 morreu com aquele processo.

3. **`ADK_LAB_SESSION=sqlite`, retomar pelo mesmo session ID.**

   ```bash
   # processo 1 — cria (ou retoma) a sessão "incident-42" e grava um incidente
   ADK_LAB_SESSION=sqlite go run ./labs/03-sessions-estado resume incident-42 \
     <<< "registre um incidente SEV1 no auth-gateway"

   # processo 2 — binário novo, mesma sessão pelo ID
   ADK_LAB_SESSION=sqlite go run ./labs/03-sessions-estado resume incident-42 \
     <<< "quais incidentes você já viu nesta conversa?"
   ```

   O segundo processo imprime `sessão "incident-42" retomada — N evento(s)
   já gravado(s)` e a resposta lista o incidente do processo 1 — que já
   tinha terminado (EOF fecha o processo) antes do segundo começar. É a
   prova de durabilidade: o estado não estava em nenhuma variável Go viva,
   estava no arquivo `data/sessions.db`.

4. **Inspecionar as tabelas do SQLite.**

   ```bash
   go run ./labs/03-sessions-estado/solucao/exercicio-3-inspetor
   ```

   Lista as sessões gravadas, os eventos de cada uma em ordem (com o
   `StateDelta` de cada evento) e o state final — sem agente, sem LLM, só
   `session.Service.List`/`Get`. Repare no tipo impresso ao lado de
   `incidents_seen`: `[]interface {}`, não `[]string` — o round-trip da
   seção Teoria, ao vivo.

## Exercícios

1. *(fácil)* Trocar `{incidents_seen?}` por `{incidents_seen}` em `main.go`
   e invocar numa sessão nova (`go run ./labs/03-sessions-estado console`,
   primeira mensagem). Qual erro aparece, e em que camada ele acontece —
   antes ou depois de qualquer tool ser chamada?

2. *(médio)* Em `state.go`, remover o `case []any:` de `toStringSlice`
   (deixando só `nil`, `[]string` e o `default` de erro). Rodar
   `go test ./labs/03-sessions-estado/` (ainda passa? por quê — ou por que
   não passa, se for o caso). Depois rodar de verdade: um turno com
   `ADK_LAB_SESSION=memory`, e dois turnos na mesma sessão com
   `ADK_LAB_SESSION=sqlite` via `resume`. O que acontece no segundo turno
   sqlite não é necessariamente um crash visível — é o mesmo padrão do
   Lab 01 (erro de tool vira `FunctionResponse` de erro; o modelo reage a
   isso, às vezes tentando de novo, às vezes confirmando ao usuário mesmo
   sem ter conseguido gravar). Confira com o inspetor do exercício 3 se o
   incidente do segundo turno realmente ficou no state ou não — é essa
   discrepância, não uma mensagem de erro, que é o bug de verdade.

3. *(médio)* Escrever um programa que use `session.Service` **fora** de um
   agente: listar as sessões gravadas, imprimir os eventos de uma delas em
   ordem e mostrar o state final. (Já resolvido em
   [`solucao/exercicio-3-inspetor/main.go`](solucao/exercicio-3-inspetor/main.go)
   — tente sem olhar primeiro.)

4. *(difícil)* Trocar o dialector de SQLite por PostgreSQL — o `pgvector`
   do `docker-compose.yml` serve, é Postgres puro (`make infra-up-pgvector`,
   `localhost:5433`, db `adklabs`, user/senha `adk`). `NewSessionService` é
   genérico sobre `gorm.Dialector`; prove que só a linha
   `database.NewSessionService(sqlite.Open(dbPath), ...)` muda — o resto de
   `main.go` (a tool, o agente, `runResume`) fica intacto.

## Critérios de sucesso

- (a) `go test ./labs/03-sessions-estado/` passa (5 subtestes de
  `TestAppendIncident` + `TestAppendIncident_RejectsUnknownShape`).
- (b) Com `InMemoryService`, um processo novo (sessão nova) não lembra do
  incidente de um processo anterior; com `session/database` (SQLite),
  retomar pelo mesmo session ID (`resume <id>`) faz um processo novo
  recuperar o incidente gravado por um processo anterior já encerrado.
- (c) `data/sessions.db` existe, tem tamanho > 0, e
  `go run ./labs/03-sessions-estado/solucao/exercicio-3-inspetor` lista a(s)
  sessão(ões) gravada(s), os eventos em ordem e o state final.
- (d) Você sabe explicar por que `incidents_seen` volta como `[]any` do
  SQLite e como `[]string` do `InMemoryService` — e por que isso é
  consequência de como cada backend serializa o `StateDelta`, não um bug de
  um dos dois.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `failed to append instructions: failed to inject session state into instruction: state key does not exist` | Faltou o `?` num template (`{chave}` em vez de `{chave?}`) numa sessão onde a chave ainda não existe — exercício 1. |
| Segundo turno sqlite "esquece", ou o modelo confirma um registro que não ficou gravado (confira com o inspetor) | `appendIncident`/`toStringSlice` só tratando `[]string`, sem o caso `[]any` do round-trip por SQLite — exercício 2. |
| `create ./data: ...` ou erro ao abrir o `.db` | Rodando de um diretório sem permissão de escrita, ou `./data/` existe como arquivo em vez de diretório. |
| `database error while fetching session: ... record not found` ao usar `resume` | Não é bug — é o caminho normal quando o ID ainda não existe; `runResume` trata esse erro criando a sessão. Se aparecer para um ID que você espera já existir, confira se está apontando para o mesmo `ADK_LAB_SESSION=sqlite` e o mesmo `data/sessions.db` da vez anterior. |
| `unknown ADK_LAB_SESSION "..."` | Só `memory` (ou vazio) e `sqlite` são aceitos. |

## Próximo lab

[Lab 04 — Memória de longo prazo](../04-memoria-longo-prazo/README.md)
