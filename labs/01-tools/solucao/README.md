# Soluções — Lab 01

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — tool `list_services` sem argumentos | Código abaixo (sem diretório próprio — cabe aqui) |
| 2 — piorar `Description` e `jsonschema` | Diagnóstico, ver abaixo (sem diretório próprio) |
| 3 — `GoogleSearch` + function tools via `agenttool` | [`exercicio-3-search-agenttool/main.go`](exercicio-3-search-agenttool/main.go) — `go run ./labs/01-tools/solucao/exercicio-3-search-agenttool console` |
| 4 — `error` vs. campo `Error string` | Diagnóstico, ver abaixo (sem diretório próprio) |

Os exercícios 2 e 4 são de diagnóstico, não de código — não há um "programa
certo" para escrever, só uma pergunta para responder rodando o lab e
observando o comportamento do modelo.

## Exercício 1 — `list_services`

`TArgs` precisa ser struct ou map (`function.go:83-89`); `struct{}{}` como
**literal anônimo** não serve de tipo genérico (não dá pra escrever
`functiontool.New[struct{}{}, ...]` — não é um tipo, é um valor). O que
funciona é um tipo nomeado vazio:

```go
// ListServicesArgs não tem campos: a tool não recebe parâmetros.
type ListServicesArgs struct{}

type ListServicesResult struct {
	Services []string `json:"services"`
}

func listServices(ListServicesArgs) ListServicesResult {
	names := make([]string, 0, len(serviceFleet))
	for name := range serviceFleet {
		names = append(names, name)
	}
	sort.Strings(names) // ordem estável: mapas em Go iteram em ordem aleatória
	return ListServicesResult{Services: names}
}
```

E o registro em `main.go`, ao lado das outras duas:

```go
listTool, err := functiontool.New(functiontool.Config{
	Name:        "list_services",
	Description: "Lists the names of every service known in the fleet.",
}, func(_ agent.Context, args ListServicesArgs) (ListServicesResult, error) {
	return listServices(args), nil
})
```

O teste da função pura, escrito antes da tool (mesmo espírito de
`sre_test.go`):

```go
func TestListServices(t *testing.T) {
	got := listServices(ListServicesArgs{})
	if len(got.Services) != len(serviceFleet) {
		t.Fatalf("len(Services) = %d, want %d", len(got.Services), len(serviceFleet))
	}
}
```

## Exercício 2 — diagnóstico

Com `Description: "does math"` e as tags `jsonschema` de `ErrorBudgetArgs`
trocadas por strings vazias, o schema que o Gemini recebe ainda tem os
**nomes** corretos dos campos (`sloTarget`, `totalRequests`,
`failedRequests` — esses vêm da tag `json`, que não foi tocada), mas perde
toda a explicação de o que cada um significa e em que unidade/faixa.

O ponto em que o modelo passa a errar não é "não chama a tool" — o nome
`compute_error_budget` e a pergunta do usuário ainda dão contexto o
suficiente pra ele tentar. O erro aparece no **preenchimento dos
argumentos**: sem a descrição dizendo que `sloTarget` é um **percentual**
em `(0,100)`, o modelo eventualmente manda `sloTarget: 0.999` (lendo "99.9%"
como fração, não como percentual) — o que estoura a validação
`sloTarget <= 0 || sloTarget >= 100` de `computeErrorBudget` e vira um turno
de erro. Com a descrição original (`"Availability SLO target in percent...
Example: 99.9"`), esse erro de unidade não acontece.

Conclusão para o `PROGRESS.md`: **a descrição da tool é prompt, não
comentário** — é a única superfície de documentação que o modelo enxerga
sobre o contrato da função, e ela precisa carregar unidade, faixa e exemplo,
não só "o que a função faz" em prosa vaga.

## Exercício 3 — `GoogleSearch` + function tools

Ver [`exercicio-3-search-agenttool/main.go`](exercicio-3-search-agenttool/main.go).

Rodar `compute_error_budget`/`get_service_status` e `GoogleSearch{}` no
mesmo `Tools` de um único agente produz, na API atual do Gemini (verificado
rodando de verdade neste lab):

```
Error 400, Message: Please enable tool_config.include_server_side_tool_invocations
to use Built-in tools with Function calling., Status: INVALID_ARGUMENT
```

(Esse é o texto real observado; versões mais antigas da API relatavam algo
como `Tool use with function calling is unsupported` para o mesmo conflito —
a mensagem evoluiu, a restrição não.) A API do Gemini não aceita, num mesmo
request, misturar um "built-in tool" como `GoogleSearch` (que vira
`genai.Tool{GoogleSearch: ...}`) com `FunctionDeclarations` das tools
tipadas.

O contorno, copiado de
[`examples/tools/multipletools/main.go`](https://github.com/google/adk-go/blob/v2.1.0/examples/tools/multipletools/main.go):
cada tipo de tool que não convive com o outro vira um sub-agente só dele, e
o sub-agente é exposto ao root como `tool.Tool` via `agenttool.New(agent,
nil)`. Cada sub-agente faz sua própria chamada ao Gemini com um único
tipo de tool — a composição acontece no grafo de agentes, não dentro de um
request.

Verificado rodando os dois caminhos no mesmo binário: "o auth-gateway está
de pé?" roteia para `sre_agent` (chama `get_service_status`, responde com
`outage`/`sa-east-1`/71,5%); "qual foi a última versão estável do Go
lançada?" roteia para `search_agent` (usa `GoogleSearch`, responde com a
versão corrente do Go) — sem o erro 400, porque cada sub-agente nunca vê os
dois tipos de tool juntos.

## Exercício 4 — diagnóstico

`computeErrorBudget` já devolve `error` para `totalRequests == 0`
(`"totalRequests must be > 0, got 0"`). Esse `error` sobe até o handler do
`functiontool`, que o converte numa `FunctionResponse` de erro — o modelo vê
algo equivalente a uma exceção e, na prática, tende a **pedir os números de
novo ao usuário** ou tentar um valor plausível diferente por conta própria,
às vezes sem deixar claro que a tentativa anterior falhou.

Trocando por um `ErrorBudgetResult{Error: "totalRequests must be > 0"}` (um
resultado *bem-sucedido* do ponto de vista do protocolo, só que com um campo
`Error` preenchido), o modelo recebe uma `FunctionResponse` normal e tende a
se recuperar melhor: ele lê o campo `Error` como um dado do domínio — igual
a `Found: false` no exercício de `lookupServiceStatus` — e comunica isso ao
usuário em prosa ("não consigo calcular o orçamento porque você mandou 0
requisições total"), sem o padrão de retry às cegas que um turno de erro de
protocolo tende a disparar.

A lição é a mesma do trade-off `error` vs. `found` explicado no README: erro
de **protocolo** (o `error` do Go) é para falhas que a tool não devia ter
recebido em primeiro lugar (bug de integração, timeout, tipo errado); fato de
**domínio** que o usuário pode ter causado com uma entrada ruim comunica
melhor como campo no resultado — o modelo tem mais contexto pra reagir bem a
um dado do que a uma exceção.
