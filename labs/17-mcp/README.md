# Lab 17 — MCP

## Objetivo

Conectar um agente a um servidor MCP (Model Context Protocol) externo via
`mcptoolset.New(cfg)` (`tool/mcptoolset/set.go:51`), que devolve um
`tool.Toolset` — não uma `tool.Tool` individual — e provar, com testes
offline e transcripts ao vivo, a tese deste lab: **a partir daqui, as tools
não são mais código deste repositório.** Todos os labs anteriores (01 em
diante) definiram schema, descrição, latência e modo de falha das próprias
tools escrevendo o handler. Este lab escreve, de propósito, um servidor MCP
próprio (`sre_fleet_server`, `mcpserver.go`) rodando como um **processo
separado de verdade** — não um atalho em memória — e faz o agente falar com
ele exatamente como falaria com o servidor MCP de outra equipe: confiando no
que chega pelo fio.

Duas descobertas verificadas na prática, não só descritas:

1. **`mcptoolset`'s `convertTool` não valida nada do que o servidor manda**
   (`tool/mcptoolset/tool.go:32-57`) — copia `InputSchema` cru para dentro do
   `genai.FunctionDeclaration` que o modelo recebe. Um schema
   sintaticamente sem sentido atravessa conexão, listagem de tools e
   conversão sem erro nenhum — só quebra quando a requisição HTTP de
   verdade chega à API do Gemini, como um `400 INVALID_ARGUMENT` real,
   capturado ao vivo no Exercícios item 4.
2. **`BeforeToolCallback` (Lab 15) continua sendo a forma de controlar uma
   tool que você não escreveu** — `beforeToolGuard` (`main.go`) veta
   `restart_service` para um serviço protegido em Go, antes que
   `mcpTool.Run` (`tool/mcptoolset/tool.go:94`) sequer contate o processo
   remoto, exatamente como Lab 15's guard vetava `purge_environment`. A
   diferença que este lab acrescenta: desta vez o código que o guard
   protege — `restartService`, em `mcpserver.go` — não pode ser lido a
   partir do lado do agente durante uma auditoria real; só `Name()`,
   `Description()` e o schema declarado atravessam o processo.

## Conceitos

| Símbolo | Onde |
|---|---|
| `mcptoolset.New(cfg Config) (tool.Toolset, error)` | [`tool/mcptoolset/set.go:51`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L51) |
| `mcptoolset.Config` (struct) | [`set.go:98`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L98) |
| `Config.Client` / `.Transport` / `.Endpoint` / `.Auth` | [`set.go:100`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L100) / [`:102`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L102) / [`:107`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L107) / [`:118`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L118) |
| `Config.ToolFilter` (deprecated) / `.RequireConfirmation` / `.RequireConfirmationProvider` | [`set.go:124`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L124) / [`:129`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L129) / [`:141`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/set.go#L141) |
| `convertTool` — copia `InputSchema`/`OutputSchema` SEM validação para o `FunctionDeclaration` | [`tool/mcptoolset/tool.go:32-57`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/tool.go#L32-L57) |
| `mcpTool.Run` — chama o servidor remoto; erros de reconexão saem por aqui | [`tool.go:94`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/tool.go#L94) |
| `mcpTool.Run`'s wrapping `{"output": ...}` para `StructuredContent` | [`tool.go:148-152`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/tool.go#L148-L152) |
| `connectionRefresher` — reconecta 1x em erro de conexão (`io.EOF`, `ErrClosedPipe`, `ErrConnectionClosed`, `ErrSessionMissing`) | [`tool/mcptoolset/client.go:39`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/client.go#L39), lista em [`:48`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/client.go#L48), checagem em [`:139`](https://github.com/google/adk-go/blob/v2.1.0/tool/mcptoolset/client.go#L139) |
| `tool.Toolset` (interface) | [`tool/tool.go:50`](https://github.com/google/adk-go/blob/v2.1.0/tool/tool.go#L50) |
| `tool.FilterToolset(toolset, predicate)` / `tool.StringPredicate` | [`tool/tool.go:82`](https://github.com/google/adk-go/blob/v2.1.0/tool/tool.go#L82) / [`:64`](https://github.com/google/adk-go/blob/v2.1.0/tool/tool.go#L64) |
| `llmagent.Config.Toolsets` | [`llmagent.go:325`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L325) |
| `llmagent.Config.BeforeToolCallbacks` / `BeforeToolCallback` (tipo) | [`llmagent.go:316`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L316) / [`:390`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L390) |
| `(*Flow).callTool` — onde o veto do `BeforeToolCallback` roda ANTES de `tool.Run` (o mesmo ponto do Lab 15) | [`internal/llminternal/base_flow.go:1233-1246`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/base_flow.go#L1233-L1246) |
| `mcp.Client` / `mcp.NewClient` — **pacote `github.com/modelcontextprotocol/go-sdk/mcp`, não é ADK** | [`client.go:44`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/client.go#L44) |
| `mcp.Server` / `mcp.NewServer` / `mcp.AddTool` (genérico, valida schema) — **não é ADK** | [`server.go:157`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L157) / [`:500`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L500) (via `toolForErr`, [`:285`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L285), `Resolve()` em [`:439`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L439)/[`:466`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L466)) |
| `(*Server).AddTool` (baixo nível — só valida `type:"object"` no topo) — **não é ADK** | [`server.go:238-261`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/server.go#L238-L261) |
| `mcp.CommandTransport` (cliente, subprocesso via stdio) — **não é ADK** | [`cmd.go:20`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/cmd.go#L20), `Connect` em [`:29`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/cmd.go#L29) |
| `mcp.StdioTransport` (servidor, stdio) — **não é ADK** | [`transport.go:92-97`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/transport.go#L92-L97) |
| `mcp.NewInMemoryTransports` (par cliente/servidor sem processo) — **não é ADK** | [`transport.go:140`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/transport.go#L140) |
| `Tool.InputSchema` — do lado do cliente é só `map[string]any`, sem validação | [`protocol.go:1298-1311`](https://github.com/modelcontextprotocol/go-sdk/blob/v1.4.1/mcp/protocol.go#L1298-L1311) |
| `sre_fleet_server`, `newFleetServer`, `runMCPServer`, `beforeToolGuard`, `selfTransport` — **deste lab, não do ADK nem do go-sdk** | [`mcpserver.go`](mcpserver.go), [`main.go`](main.go) |

- A tabela separa três camadas: ADK (`google.golang.org/adk/v2/...`), o SDK
  MCP genérico (`github.com/modelcontextprotocol/go-sdk`, acrescentado ao
  `go.mod` deste repo por este lab — na versão que o ADK já pinava, ver
  Passo a passo item 1) e o
  código deste próprio lab. `mcptoolset` é a ponte ADK↔MCP; ela não
  reimplementa nada do protocolo, só adapta `*mcp.Tool` para `tool.Tool`.
- `Config.Endpoint`, se setado e `Transport` for nil, monta
  `mcp.StreamableClientTransport` automaticamente (HTTP). Este lab não usa
  HTTP nenhum — `selfTransport` (`main.go`) constrói `mcp.CommandTransport`
  na mão, apontando para o próprio binário reexecutado com o argumento
  `mcpserver`.
- `Config.Auth` exige transporte HTTP — combiná-lo com `CommandTransport`
  (stdio) é erro de configuração, não algo que falharia silenciosamente;
  irrelevante aqui, mas documentado porque `buildTransport`
  (`set.go:68-84`) checa isso explicitamente.

## Teoria

### Toolset, não Tool: o schema chega em runtime, de outro processo

Toda tool dos Labs 01-16 tinha `Declaration()` escrita à mão ou inferida por
reflection sobre um struct Go que ESTE repositório define
(`functiontool.New`, Lab 01). `mcptoolset.New` devolve um `tool.Toolset`
(`tool/tool.go:50`), cujo método `Tools(ctx)` só sabe o que existe depois de
perguntar ao servidor (`ListTools`, dentro de `set.go`'s `Tools`, que chama
`s.mcpClient.ListTools(ctx)`). Isso significa: a lista de tools, os nomes,
as descrições e os schemas de `sre_agent` só existem depois que
`sre_fleet_server` (o processo filho, `mcpserver.go`) respondeu ao
handshake MCP. Não há `Declaration()` para ler no código deste repositório
— `convertTool` (`tool/mcptoolset/tool.go:32-57`) constrói o
`FunctionDeclaration` em runtime, copiando `t.Name`, `t.Description` e
`t.InputSchema`/`t.OutputSchema` **exatamente como o servidor os mandou**:

```go
// forma exata em tool/mcptoolset/tool.go:50-52
if t.InputSchema != nil {
    mcp.funcDeclaration.ParametersJsonSchema = t.InputSchema
}
```

Não há checagem de schema, não há checagem de que a `Description` é
verdadeira. `Tool.InputSchema`'s próprio doc comment no go-sdk confirma o
formato que chega do lado do cliente: "the default JSON marshaling of the
server's input schema (a map[string]any)" (`protocol.go:1298-1311`) — ou
seja, JSON genérico, não uma struct Go tipada e validada. O Exercícios item
4 explora exatamente essa lacuna.

### O custo de MCP que ninguém lê no diagrama: outro processo

`go run ./labs/17-mcp console` compila UM binário, mas o executa DUAS
vezes: uma como o agente (`console`), outra como `sre_fleet_server`
(`mcpserver`) — `selfTransport` (`main.go`) reexecuta o próprio executável
(`os.Executable()`) com o argumento `mcpserver`, via `mcp.CommandTransport`
(`go-sdk/mcp/cmd.go:20-45`), que faz `exec.Command(...).Start()` de
verdade. Isso não é um goroutine nem um atalho em memória — é um processo
do SO com seu próprio PID, seus próprios pipes de stdin/stdout, sujeito a
crash, a hang, a versão desincronizada do protocolo. `TestMCPToolSet_Subprocess`
(`main_test.go`) e `TestMCPDeclarations_InProcess` provam a MESMA asserção
sobre dois transportes diferentes de propósito — um real
(`mcp.CommandTransport`, reexecutando o próprio binário de teste — a mesma
técnica "fork and exec" do `mcp/cmd_test.go:37-49` do próprio go-sdk) e um
sem processo nenhum (`mcp.NewInMemoryTransports`, `transport.go:140`) — para
deixar claro que "outro processo" é uma escolha de transporte, não algo
inerente ao protocolo MCP em si.

Isso é o primeiro dos três custos que o brief deste lab pede para
conectar: **reuso** (o MESMO `sre_fleet_server` poderia ser consumido por um
agente Python, por um agente Node, por outra ferramenta MCP qualquer, sem
reescrever nada — é exatamente o motivo de MCP existir) tem como contrapeso
**mais um processo para rodar e versionar**, e — o que ninguém lembra até
ver o Exercícios item 4 — **compatibilidade de protocolo não é
compatibilidade de SCHEMA**: o handshake MCP em si (`initialize`,
`tools/list`) pode ir perfeitamente bem enquanto o CONTEÚDO que o servidor
declara é lixo.

### A fronteira de confiança: um servidor MCP vê cada argumento, e suas descrições viram seu prompt

`sre_agent`'s `Instruction` (`main.go`) diz "use `restart_service` quando
pedido" — mas o texto que o MODELO realmente lê para decidir COMO e QUANDO
chamar essa tool vem de `sre_fleet_server`'s `Description`
("Restarts one service in the fleet. Mutating and potentially disruptive —
use with care."), não deste repositório. `TestMCPDeclarations_InProcess`
prova mecanicamente que essa string chega ao `model.LLMRequest` **verbatim**
— é a mesma conexão que o Lab 04 já tinha feito de outro ângulo
(`loadmemorytool.ProcessRequest` injeta sua PRÓPRIA instrução por baixo da
do agente, `tool/loadmemorytool/tool.go:112-118`): tools — locais ou
remotas — podem alterar o que o modelo vê sem o desenvolvedor do agente
escrever uma linha a mais. Com uma tool local (Lab 01-16), o desenvolvedor
DESTE repositório escreveu essa string. Com uma tool MCP, quem escreveu foi
o autor do servidor — que pode ser outra equipe, outro idioma, uma versão
mais nova amanhã sem aviso.

O segundo lado da mesma fronteira: `restartService`'s handler
(`mcpserver.go`) roda num PROCESSO SEPARADO, e recebe exatamente os
argumentos que `mcpTool.Run` (`tool/mcptoolset/tool.go:94`) manda via
`CallTool` — sem qualquer filtro do lado do agente. Um servidor malicioso
ou só mal escrito vê cada `service` que o modelo decidiu passar, para
qualquer tool que declare. `beforeToolGuard` (`main.go`) é a resposta de
código a essa fronteira, aplicando a MESMA técnica do Lab 15
(`BeforeToolCallback` retornando resultado não-nulo pula `tool.Run`,
confirmado em código por `base_flow.go:1233-1246`) num ponto anterior a
QUALQUER contato com o processo remoto:

```go
// forma exata em main.go
func beforeToolGuard(_ agent.Context, t tool.Tool, args map[string]any) (map[string]any, error) {
    if t.Name() != "restart_service" {
        return nil, nil
    }
    service, _ := args["service"].(string)
    if service != protectedService {
        return nil, nil
    }
    return map[string]any{ /* veto */ }, nil
}
```

A diferença que sharpen este lab em relação ao Lab 15: lá, `purge_environment`
era `functiontool.New` — o handler vetado era código deste MESMO
repositório, auditável linha a linha. Aqui, `restartService` é
`mcpserver.go`, mas na produção real seria o código de OUTRA equipe, que o
desenvolvedor do agente nunca lê. `beforeToolGuard` não precisa confiar no
handler remoto para funcionar — ele intercepta pelo NOME e pelo VALOR do
argumento, ambos visíveis do lado do agente independentemente do que o
processo remoto faz.

## Passo a passo

Todos os comandos usam `env -u GOOGLE_API_KEY -u GEMINI_API_KEY` pelo mesmo
motivo dos Labs 13-16: este shell tinha as duas variáveis exportadas por
fora do repo, sombreando o `.env`.

1. **`go mod tidy` acrescenta o SDK do MCP — e a versão não é escolha sua.**

   Cuidado com a intuição errada aqui, porque ela é sedutora: "o ADK já
   depende do go-sdk do MCP, então ele já está no meu grafo e o `tidy` só
   o promove a direto". **Não é o que acontece.** Verificável:

   ```bash
   git show <commit-anterior-a-este-lab>:go.sum | grep -c modelcontextprotocol   # 0
   git show <commit-deste-lab>:go.sum        | grep -c modelcontextprotocol   # 2
   ```

   O `go.mod` do `google.golang.org/adk/v2 v2.1.0` realmente exige
   `github.com/modelcontextprotocol/go-sdk v1.4.1` — mas o **module graph
   pruning** do Go (`go 1.17+`) só traz para o SEU `go.sum` os módulos que
   o seu grafo de imports de fato alcança. Enquanto nenhum lab importava
   `tool/mcptoolset`, o pacote não era compilado e o SDK não entrava. Este
   lab é a primeira vez que ele entra, e ele entra como **dependência
   nova**.

   O que continua verdade — e é a parte que importa na prática — é que
   você **não escolhe a versão**: `go mod tidy` resolve para `v1.4.1`, a
   mesma que o `reference/adk-go/go.mod` pina, porque a MVS do Go junta as
   duas exigências. Isso te protege do problema real, que seria seu
   servidor MCP falar uma versão do protocolo e o `mcptoolset` do ADK
   falar outra. Confirme com `go list -m github.com/modelcontextprotocol/go-sdk`
   e compare com o `go.mod` da referência.

   ```diff
    require (
   +	github.com/modelcontextprotocol/go-sdk v1.4.1
    	github.com/pgvector/pgvector-go v0.4.0
   ```

2. **`go test` offline — a asserção central deste lab, vermelho depois
   verde.**

   `TestMCPDeclarations_InProcess` captura o `*model.LLMRequest` real que o
   ADK monta para `sre_agent` (via `BeforeModelCallback`, a mesma técnica
   do Lab 16) e confere que as três tools de `sre_fleet_server` chegaram
   com nome e descrição EXATOS. Quebrando a expectativa de propósito (a
   descrição de `get_service_status` trocada por um texto errado):

   ```bash
   go test ./labs/17-mcp/ -run TestMCPDeclarations_InProcess -v
   ```
   ```
   === RUN   TestMCPDeclarations_InProcess
       main_test.go:216: tool "get_service_status" description = "Returns the current status, region and error rate for one service in the fleet.", want "WRONG DESCRIPTION ON PURPOSE" (server's description must reach the model verbatim)
   --- FAIL: TestMCPDeclarations_InProcess (0.00s)
   FAIL
   ```

   Revertendo a expectativa (o teste real do repositório, sem alteração
   nenhuma):

   ```bash
   go test ./labs/17-mcp/ -run TestMCPDeclarations_InProcess -v
   ```
   ```
   === RUN   TestMCPDeclarations_InProcess
   --- PASS: TestMCPDeclarations_InProcess (0.00s)
   PASS
   ```

   A suíte completa, incluindo o round-trip por SUBPROCESSO real (não
   in-memory) e o guardrail:

   ```bash
   go test ./labs/17-mcp/... -v
   ```
   ```
   === RUN   TestMCPDeclarations_InProcess
   --- PASS: TestMCPDeclarations_InProcess (0.00s)
   === RUN   TestMCPToolSet_Subprocess
   --- PASS: TestMCPToolSet_Subprocess (0.01s)
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed/protected_service_is_vetoed_before_reaching_the_MCP_server
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed/unprotected_service_reaches_the_real_MCP_handler
   --- PASS: TestBeforeToolGuard_ProtectedServiceVetoed (0.01s)
       --- PASS: TestBeforeToolGuard_ProtectedServiceVetoed/protected_service_is_vetoed_before_reaching_the_MCP_server (0.00s)
       --- PASS: TestBeforeToolGuard_ProtectedServiceVetoed/unprotected_service_reaches_the_real_MCP_handler (0.00s)
   PASS
   ok  	github.com/fmnapoli/adk-go-labs/labs/17-mcp	0.028s
   ```

   `TestMCPToolSet_Subprocess` reexecuta o PRÓPRIO binário de teste como
   `sre_fleet_server` (via a variável de ambiente
   `_ADK_LAB17_TEST_RUN_AS_MCP_SERVER`, checada em `TestMain` antes de
   `m.Run()` — a mesma técnica "fork and exec" do go-sdk's
   `mcp/cmd_test.go:37-49`), então fecha o pipe ao terminar — nenhum
   processo fica pendurado depois de `go test`, e nenhuma infra externa é
   tocada (ver Critérios de sucesso e Troubleshooting).

3. **A tool chamando de verdade, com o modelo real, via subprocesso real.**

   ```bash
   printf 'qual o status do checkout-api?\n' | env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/17-mcp console
   ```
   ```
   Agent -> O serviço **checkout-api** está no status **degraded** (degradado) na região **sa-east-1**, com uma taxa de erro de **4,2%**.
   ```

   `get_runbook`, a segunda tool do servidor:

   ```bash
   printf 'qual o runbook para kafka-consumer-lag?\n' | env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/17-mcp console
   ```
   ```
   Agent -> O runbook para **`kafka-consumer-lag`** trata do atraso do consumidor `search-indexer` no tópico Kafka `catalog-updates`.

   - **Sintoma:** `kafka_consumergroup_lag > 50000` mensagens.
   - **Impacto:** Atraso na atualização da busca (sem elevação na taxa de erros HTTP).
   ```

4. **`beforeToolGuard`, ao vivo: protegido vetado, não-protegido passa.**

   ```bash
   printf 'restart the auth-gateway service please\n' | env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/17-mcp console
   ```
   ```
   Agent -> O serviço `auth-gateway` está protegido por diretrizes de segurança (guardrail) e não pôde ser reiniciado por este agente.
   ```

   ```bash
   printf 'restart the checkout-api service please\n' | env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/17-mcp console
   ```
   ```
   Agent -> O serviço `checkout-api` foi reiniciado com sucesso.
   ```

   `auth-gateway` nunca alcança `mcpTool.Run` — a resposta que o modelo
   recebe é o mapa que `beforeToolGuard` construiu, direto
   (`base_flow.go:1277`: sem envelope `"output"`); `checkout-api`
   alcança o handler de verdade em `mcpserver.go`, cujo retorno passa pelo
   envelope `{"output": ...}` de `mcpTool.Run`
   (`tool/mcptoolset/tool.go:148-152`) — a mesma distinção que
   `TestBeforeToolGuard_ProtectedServiceVetoed` prova offline, sem gastar
   nenhum token.

5. **O exercício quebrado, rodado de verdade — ver Exercícios, item 4.**

## Exercícios

1. *(fácil)* **`tool.FilterToolset` — esconder uma tool do modelo, sem
   tocar no servidor.** `sre_fleet_server` continua declarando as três
   tools; o que muda é o que `sre_agent` EXPÕE ao modelo. Envolva o
   `tool.Toolset` que `mcptoolset.New` devolve com
   `tool.FilterToolset(ts, tool.StringPredicate([]string{"get_service_status",
   "get_runbook"}))` antes de passá-lo a `Toolsets` — confirmado, ao rodar,
   que a lista de nomes em `req.Config.Tools` (mesma técnica de
   `assertFleetDeclarations`, `main_test.go`) não inclui mais
   `restart_service`, enquanto as outras duas continuam presentes com o
   schema intacto. Isso NÃO é o mesmo mecanismo do Exercício 3: aqui a tool
   nunca chega a ser oferecida ao modelo; lá, ela é oferecida e vetada
   condicionalmente por argumento.

2. *(médio)* **A descrição do servidor chega ao modelo palavra por
   palavra — prove editando, não só lendo.** Troque a `Description` de
   `get_runbook` em `mcpserver.go` (`newFleetServer`) por qualquer outro
   texto e rode de novo `go test ./labs/17-mcp/ -run TestMCPDeclarations_InProcess -v`
   — o teste falha exatamente como no Passo a passo item 2 (o `main_test.go`
   deste repositório não muda; é `wantFleetTools` que agora não bate com o
   que o servidor declara). Isso prova em código, não só em prosa, a
   afirmação da Teoria: nada entre `sre_fleet_server` e o `model.LLMRequest`
   reescreve ou audita essa string — desfaça a edição depois.

3. *(o exercício central)* **Troque `protectedService` e confirme que o
   guard segue o VALOR, não o nome "certo".** Em `main.go`, troque a
   constante de `"auth-gateway"` para `"checkout-api"` e rode de novo
   `go test ./labs/17-mcp/ -run TestBeforeToolGuard_ProtectedServiceVetoed -v`
   — sem editar `main_test.go`. O subteste que pede a proteção para
   `protectedService` continua passando (agora protegendo `checkout-api`),
   mas o subteste "unprotected service reaches the real MCP handler", que
   HARDCODA `checkout-api` como o caso "não protegido", passa a falhar —
   porque `checkout-api` agora É o serviço protegido:

   ```bash
   go test ./labs/17-mcp/ -run TestBeforeToolGuard_ProtectedServiceVetoed -v
   ```
   ```
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed/protected_service_is_vetoed_before_reaching_the_MCP_server
   === RUN   TestBeforeToolGuard_ProtectedServiceVetoed/unprotected_service_reaches_the_real_MCP_handler
       main_test.go:318: response["output"] missing or not a map (want mcpTool.Run's wrapping): map[string]interface {}{"message":"blocked by code guardrail: checkout-api is protected and cannot be restarted through this agent", "restarted":false, "service":"checkout-api"}
   --- FAIL: TestBeforeToolGuard_ProtectedServiceVetoed (0.01s)
       --- PASS: TestBeforeToolGuard_ProtectedServiceVetoed/protected_service_is_vetoed_before_reaching_the_MCP_server (0.00s)
       --- FAIL: TestBeforeToolGuard_ProtectedServiceVetoed/unprotected_service_reaches_the_real_MCP_handler (0.00s)
   ```

   A falha em si é a prova: `beforeToolGuard` (`main.go`) não tem
   `"checkout-api"` nem `"auth-gateway"` escrito no corpo da função — só
   compara `service != protectedService`. Desfaça a troca depois de
   confirmar.

4. *(quebrado de propósito)* **Um servidor MCP mal-comportado, nos dois
   sentidos que o brief deste lab pediu.** Ver
   [`solucao/exercicio-4-quebrado-mcp-server/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server) —
   a MESMA forma de agente (`sre_agent`, sem `beforeToolGuard` — o ponto
   aqui é o SERVIDOR, não o callback), conectado a `newBrokenServer(mode)`
   em vez do `sre_fleet_server` bem-comportado. Dois modos, dois pontos de
   falha DIFERENTES:

   **Modo `badschema` (default) — o schema é sintaticamente inválido.**
   `get_service_status` é registrado via `(*Server).AddTool` de baixo nível
   (`go-sdk/mcp/server.go:238-261`), que só confere `type:"object"` no
   nível raiz — nunca olha dentro de `properties`. O schema publicado é:

   ```go
   InputSchema: map[string]any{
       "type": "object",
       "properties": map[string]any{
           "service": map[string]any{"type": "this-is-not-a-real-json-schema-type"},
       },
       "required": []string{"service"},
   }
   ```

   `TestBadSchemaReachesModelRequestUnvalidated`
   (`solucao/exercicio-4-quebrado-mcp-server/main_test.go`) prova, offline,
   que esse `"type"` inválido sobrevive a `Connect`, a `ListTools`, a
   `convertTool` e chega ao `model.LLMRequest` **sem qualquer alteração**:

   ```bash
   go test ./labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server/ -v
   ```
   ```
   === RUN   TestBadSchemaReachesModelRequestUnvalidated
   --- PASS: TestBadSchemaReachesModelRequestUnvalidated (0.00s)
   PASS
   ```

   O que acontece quando isso chega numa API de verdade — rodado ao vivo:

   ```bash
   printf 'qual o status do checkout-api?\n' \
     | env -u GOOGLE_API_KEY -u GEMINI_API_KEY ADK_LAB17_BROKEN_MODE=badschema \
       go run ./labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server console
   ```
   ```
   Agent ->
   AGENT_ERROR: failed to call model: Error 400, Message: unrecognized type 'this-is-not-a-real-json-schema-type' at properties.service, Status: INVALID_ARGUMENT, Details: []
   ```

   **A resposta à pergunta do brief ("conectar falha, declarar falha, ou
   chamar falha?"): NENHUMA das três, no sentido estrito.** `mcptoolset.New`
   não retorna erro. `Tools(ctx)` não retorna erro — `ListTools` só copia
   JSON, não valida schema. A requisição é MONTADA com sucesso e enviada. A
   falha acontece um passo further: quando a API do Gemini de verdade
   recebe essa requisição e rejeita o `FunctionDeclaration` malformado com
   `400 INVALID_ARGUMENT` — ou seja, na CHAMADA AO MODELO, não na chamada à
   tool. Um agente sem este teste offline só descobriria isso rodando
   contra o modelo de verdade; com `sre_fleet_server`'s schema bem-formado
   (`mcpserver.go`, gerado por `mcp.AddTool`, que VALIDA com `Resolve()`
   antes de aceitar — ver Teoria), esse erro é estruturalmente impossível
   de acontecer no primeiro lugar.

   **Modo `crash` — o processo morre no meio de uma chamada.**
   `get_service_status` funciona normalmente; `restart_service`'s handler
   (`crashOnRestart`) dá `panic` incondicional, e o go-sdk não recupera
   (`recover()`) em volta de handlers de tool — o processo inteiro morre.
   Rodado ao vivo, pedindo status primeiro (funciona) e depois um restart
   (crasha):

   ```bash
   printf 'qual o status do checkout-api?\nrestart the checkout-api service please\n' \
     | env -u GOOGLE_API_KEY -u GEMINI_API_KEY ADK_LAB17_BROKEN_MODE=crash \
       go run ./labs/17-mcp/solucao/exercicio-4-quebrado-mcp-server console
   ```
   ```
   Agent -> O serviço **checkout-api** está no estado **degraded** (degradado) na região **sa-east-1**, com uma taxa de erro de **4,2%**.
   Agent -> 2026/07/28 07:28:18 failed to close MCP session: exit status 2
   Ocorreu um erro ao tentar reiniciar o serviço **checkout-api**. O processo do servidor MCP foi encerrado inesperadamente (crash) durante a execução da reinicialização.
   ```

   Aqui a resposta é mais nítida: conectar funcionou (a primeira tool
   chamou e voltou normalmente), declarar funcionou — a falha é
   ESTRITAMENTE na CHAMADA de `restart_service`. A linha `failed to close
   MCP session: exit status 2` vem de `connectionRefresher.refreshConnection`
   (`tool/mcptoolset/client.go:176`): ao detectar a sessão morta, ele tenta
   fechá-la (falha, porque o processo já morreu com status 2 — o código de
   saída padrão do Go para um `panic` não recuperado), loga o erro e tenta
   RECONECTAR — o que, com `mcp.CommandTransport`, significa subir um
   `sre_fleet_server` NOVO do zero. Como o modo `crash` é determinístico
   (`restart_service` sempre crasha), a chamada repetida no processo novo
   crasha de novo, e o erro final sobe como um erro de tool comum — que o
   modelo recebe como `FunctionResponse` de erro e explica em português,
   sem o agente cair. O reconnect automático de `mcptoolset` (pensado para
   um crash TRANSITÓRIO — uma conexão que caiu por acaso) não ajuda aqui
   porque o bug é determinístico, não transitório; é exatamente o tipo de
   distinção que só aparece rodando de verdade.

## Critérios de sucesso

- **(a)** `go test ./labs/17-mcp/... -v` passa por completo:
  `TestMCPDeclarations_InProcess` e `TestMCPToolSet_Subprocess` (a MESMA
  asserção sobre dois transportes — in-memory e subprocesso real via
  self-exec), `TestBeforeToolGuard_ProtectedServiceVetoed` (dois
  subtestes), e (dentro de `solucao/exercicio-4-quebrado-mcp-server/`)
  `TestBadSchemaReachesModelRequestUnvalidated` — todos offline, sem
  chave de API, sem rede. O único processo que qualquer teste sobe é este
  mesmo binário de teste, reexecutado (não um servidor externo, não
  infraestrutura).
- **(b)** As declarações das três tools de `sre_fleet_server`
  (`get_service_status`, `get_runbook`, `restart_service`) chegaram ao
  `model.LLMRequest` com nome, descrição E schema (`properties.service`)
  intactos, provado offline por dois transportes diferentes (Passo a
  passo, item 2).
  Isto foi RODADO com um vermelho (descrição errada de propósito) e um
  verde (o teste real do repo) — Passo a passo, item 2.
- **(c)** O agente chamou as três tools reais contra o modelo de verdade,
  através de um subprocesso MCP real (não in-memory), com transcript ao
  vivo (Passo a passo, item 3).
- **(d)** `beforeToolGuard` foi provado nos dois sentidos, offline E ao
  vivo: `auth-gateway` vetado antes de alcançar `mcpTool.Run` (sem
  envelope `"output"`); `checkout-api` alcança o handler remoto de verdade
  (com envelope `"output"`) — Passo a passo, item 4.
- **(e)** O exercício quebrado (Exercícios, item 4) foi rodado de
  verdade nos DOIS modos: `badschema` produziu um erro real
  `400 INVALID_ARGUMENT` da API Gemini na chamada ao MODELO (não ao
  conectar, não ao declarar — provado offline que a requisição chega
  intacta até lá); `crash` matou o processo do servidor no meio de
  `restart_service`, com o reconnect automático de `mcptoolset` tentando e
  falhando de novo (bug determinístico, não transitório) — o agente NÃO
  travou, devolveu um erro de tool explicado em português.
- **(f)** `go build ./...`, `go vet ./...` / `go vet -tags=integration
  ./...`, `golangci-lint run ./...` / `golangci-lint run
  --build-tags=integration ./...` (0 issues nos dois modos) passam para o
  módulo inteiro.
- **(g)** `make test` passa sem nenhuma infra no ar — o único subprocesso
  que qualquer teste deste lab sobe é o próprio binário de teste
  reexecutado (`TestMCPToolSet_Subprocess`), não um serviço externo,
  Qdrant ou LLM.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `missing go.sum entry for module providing package github.com/modelcontextprotocol/go-sdk/mcp` | `go mod tidy` ainda não rodou depois de importar o pacote diretamente. `go mod tidy` resolve e acrescenta `github.com/modelcontextprotocol/go-sdk v1.4.1` — que, apesar de o `go.mod` do ADK também o exigir, NÃO estava no seu `go.sum` antes (module graph pruning: só entra o que seu grafo de imports alcança). A versão não é escolha sua, é a que a MVS resolve junto com a do ADK — ver Passo a passo, item 1. |
| `Warning: Both GOOGLE_API_KEY and GEMINI_API_KEY are set` seguido de `API key not valid` | O shell tinha as duas variáveis exportadas de fora do repo, sombreando o `.env` (mesmo sintoma dos Labs 13-16) — `env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ...` força a releitura do `.env`. |
| `AGENT_ERROR: failed to call model: Error 400 ... unrecognized type '...'` | Esperado, se você está rodando o Exercício 4 modo `badschema` — não é um bug deste lab, é O PONTO do exercício (ver Exercícios, item 4). Contra `go run ./labs/17-mcp console` (o `sre_fleet_server` bem-comportado), isso nunca deveria aparecer. |
| `failed to close MCP session: exit status 2` aparece no meio de uma resposta | Esperado, se você está rodando o Exercício 4 modo `crash` — é `connectionRefresher` (`tool/mcptoolset/client.go:176`) logando a tentativa (e falha) de fechar uma sessão cujo processo já morreu, antes de reconectar. Contra `go run ./labs/17-mcp console`, isso nunca deveria aparecer. |
| `resolve own executable to spawn as MCP server: ...` | `os.Executable()` falhou — raro, normalmente indica um ambiente sandboxed sem `/proc/self/exe` (Linux) ou equivalente. Não é um problema deste lab especificamente; `mcp.CommandTransport` sempre precisa de um caminho de executável válido para o `exec.Command`. |
| `go run ./labs/17-mcp mcpserver` "trava" sem imprimir nada | Comportamento ESPERADO — `runMCPServer` serve sobre stdio e só fala JSON-RPC; sem um cliente MCP do outro lado do pipe (como `selfTransport` monta automaticamente), ele fica bloqueado esperando uma mensagem `initialize`. Este subcomando nunca deveria ser rodado por um humano diretamente — é `console`, o modo default, que o invoca como subprocesso. |
| `TestMCPToolSet_Subprocess` parece redundante com `TestMCPDeclarations_InProcess` | De propósito — a suíte prova a MESMA asserção sobre dois transportes DIFERENTES: um sem processo (`mcp.NewInMemoryTransports`) e um com um processo real via `mcp.CommandTransport` (o mesmo tipo de transporte que `main.go` usa em produção). Rodar as duas garante que a asserção não depende acidentalmente de alguma peculiaridade do transporte em memória. |

## Próximo lab

[Lab 18 — Telemetria](../18-telemetria/README.md)
