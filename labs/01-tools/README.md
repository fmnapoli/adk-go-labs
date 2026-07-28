# Lab 01 — Tools

## Objetivo

Transformar funções Go tipadas em capacidades que o modelo pode escolher
chamar, usando `functiontool.New`; entender que o JSON Schema dos parâmetros
e do resultado vem de reflection sobre `TArgs`/`TResults` — não de algo que
você escreve à mão; observar o modelo decidindo sozinho *se* chama uma tool,
*qual* das duas chamar, e em que ordem; e descobrir por que
`geminitool.GoogleSearch` não convive com function tools no mesmo agente, o
que empurra para o padrão de sub-agente + `agenttool.New` que o exercício 3
resolve.

## Conceitos

| Símbolo | Onde |
|---|---|
| `functiontool.Config` | [`tool/functiontool/function.go:37`](https://github.com/google/adk-go/blob/v2.1.0/tool/functiontool/function.go#L37) |
| `functiontool.Func` | [`tool/functiontool/function.go:72`](https://github.com/google/adk-go/blob/v2.1.0/tool/functiontool/function.go#L72) |
| `functiontool.New` | [`tool/functiontool/function.go:79`](https://github.com/google/adk-go/blob/v2.1.0/tool/functiontool/function.go#L79) |
| `tool.Tool` (interface) | [`tool/tool.go:38`](https://github.com/google/adk-go/blob/v2.1.0/tool/tool.go#L38) |
| `geminitool.GoogleSearch` | [`tool/geminitool/google_search.go:28`](https://github.com/google/adk-go/blob/v2.1.0/tool/geminitool/google_search.go#L28) |
| `agenttool.New` | [`tool/agenttool/agent_tool.go:55`](https://github.com/google/adk-go/blob/v2.1.0/tool/agenttool/agent_tool.go#L55) |

Exemplo oficial que resolve o mesmo problema do exercício 3:
[`examples/tools/multipletools/main.go`](https://github.com/google/adk-go/blob/v2.1.0/examples/tools/multipletools/main.go).

## Teoria

### Como o schema é inferido

`functiontool.New[TArgs, TResults]` (`function.go:79`) chama
`resolvedSchema[T]` (`function.go:267`) uma vez para `TArgs` e uma vez para
`TResults`. Por baixo, `resolvedSchema` usa `jsonschema.For[T]` — reflection
pura sobre a struct, sem você escrever schema nenhum:

- a tag `json:"nome"` vira o nome do campo no schema, e é esse nome (não o
  nome do campo Go) que o modelo usa para preencher os argumentos;
- a tag `jsonschema:"..."` vira a `description` daquele campo no schema. Essa
  descrição é a única documentação que o modelo enxerga sobre o parâmetro —
  é prompt, não comentário de código. O exercício 2 mostra o que acontece
  quando ela é ruim.

### Por que `TArgs` precisa ser struct ou map

Antes de sequer tentar inferir o schema, `New` valida o tipo de `TArgs`
(`function.go:83-89`): segue ponteiros com `reflect.TypeOf` e rejeita
qualquer coisa que não seja `struct` ou `map` com
`ErrInvalidArgument` — a mensagem exata é
`"input must be a struct or a map or a pointer to those types"`. Um `TArgs`
primitivo (`string`, `int`, `struct{}{}` literal sem nome — ver exercício 1)
nunca chega a gerar schema; falha ali, na construção da tool, não em
runtime durante uma conversa.

### O loop de tool calling

```mermaid
sequenceDiagram
    participant U as Usuário
    participant A as llmagent (sre_assistant)
    participant M as Gemini
    participant T as functiontool

    U->>A: "o auth-gateway está de pé?"
    A->>M: request + declarations das 2 tools
    M-->>A: FunctionCall get_service_status{service:"auth-gateway"}
    A->>T: Run(ctx, args) → lookupServiceStatus
    T-->>A: {status:"outage", errorRatePct:71.5, found:true}
    A->>M: request + FunctionResponse
    M-->>A: texto final
    A-->>U: "auth-gateway está em outage (71.5% de erro)"
```

Cada `functiontool` participa desse loop de duas formas distintas, e vale
separar: ele **anuncia** a si mesmo ao Gemini via `ProcessRequest` — que
adiciona sua `genai.FunctionDeclaration` ao `LLMRequest`, antes de qualquer
chamada — e ele **executa** via `Run`, quando o modelo devolve um
`FunctionCall` com esse nome. `ProcessRequest` não faz parte da interface
pública `tool.Tool` (`tool.go:38-46`, que só tem `Name`, `Description` e
`IsLongRunning`); é um método de uma interface interna,
`toolinternal.RequestProcessor`
(`reference/adk-go/internal/toolinternal/tool.go:40`), que `functionTool` e
`GoogleSearch` implementam à parte — o runtime faz um type assertion para
descobrir quem participa da fase de "anunciar". É essa mesma fase que gera o
conflito do exercício 3: o `ProcessRequest` de `GoogleSearch` escreve um
`genai.Tool{GoogleSearch: ...}` no request (`google_search.go:41-45`), e a
API do Gemini rejeita um request que misture esse tipo de tool com
`FunctionDeclarations` no mesmo turno — daí o erro 400.

### `error` vs. campo `found`

`computeErrorBudget` devolve `error` para entrada inválida
(`totalRequests <= 0`, `sloTarget` fora de `(0,100)`, etc.) — são casos que
não fazem sentido matemático, e o ADK converte esse `error` num turno de
erro que o modelo vê e geralmente tenta corrigir ajustando os argumentos.
`lookupServiceStatus`, ao contrário, **nunca** devolve `error` para serviço
desconhecido: devolve `ServiceStatusResult{Found: false}`. A diferença é
proposital — "esse serviço não existe" não é uma falha da tool, é um fato do
domínio, e o modelo sabe comunicar um fato ("não conheço esse serviço; os
que eu conheço são: ...") muito melhor do que reagir a um erro. O exercício
4 pede pra você observar essa diferença de comportamento também no lado do
`compute_error_budget`.

## Passo a passo

1. Leia `sre.go` e note que nenhuma linha ali importa nada do ADK — é Go
   puro, dois structs de args, dois structs de resultado e duas funções.
2. `go test ./labs/01-tools/` — a lógica das tools é testável sem subir um
   agente nem gastar uma chamada de LLM.
3. Leia `main.go` e mapeie cada `functiontool.New` para a função pura que ele
   adapta (`errorBudgetTool` → `computeErrorBudget`, `statusTool` →
   `lookupServiceStatus`).
4. `make run-01` e rode as três perguntas do comentário de topo do
   `main.go`.
5. Observe no output do console qual tool foi chamada em cada pergunta —
   uma tool para as duas primeiras, duas tools em sequência para a terceira.

## Exercícios

1. *(fácil)* Adicionar uma terceira tool `list_services` (sem argumentos além
   de um struct vazio) que devolve os nomes do `serviceFleet`. Dica:
   `TArgs` **precisa** ser struct ou map — descubra em `function.go:83-89`
   o que acontece se você tentar `struct{}{}` vs. um tipo nomeado vazio.
   Escreva o teste da função pura antes.
2. *(médio)* Piorar de propósito o `Description` de `compute_error_budget`
   para `"does math"` e as tags `jsonschema` para strings vazias. Rode as
   mesmas três perguntas. Documente em que ponto o modelo passa a errar os
   argumentos. Conclusão a escrever no `PROGRESS.md`: a descrição da tool é
   prompt, não comentário.
3. *(médio)* Adicionar `geminitool.GoogleSearch{}` ao slice `Tools` junto das
   duas function tools e rodar. Você vai receber um erro da API.
   Diagnostique e contorne usando o padrão de
   `examples/tools/multipletools/main.go`: um sub-agente só de busca
   exposto ao root via `agenttool.New`.
4. *(difícil)* Fazer `computeErrorBudget` devolver erro para
   `totalRequests == 0` (já devolve) e observar como esse erro chega ao
   modelo. Depois trocar por um `ErrorBudgetResult` com um campo
   `Error string` preenchido. Compare os dois comportamentos na conversa:
   em qual deles o modelo se recupera melhor? Por quê?

## Critérios de sucesso

- (a) `go test ./labs/01-tools/` passa.
- (b) Perguntar sobre `auth-gateway` produz números do `serviceFleet`, não
  inventados.
- (c) A pergunta encadeada dispara duas tools na ordem certa.
- (d) Você consegue explicar por que o handler recebe `agent.Context` mesmo
  sem usá-lo.
- (e) O exercício 3 roda com search + function tools convivendo via
  `agenttool`.

## Troubleshooting

| Erro | Causa |
|---|---|
| `input must be a struct or a map ... invalid argument` | `TArgs` é primitivo; ver `function.go:83-89`. |
| `Error 400 ... Please enable tool_config.include_server_side_tool_invocations to use Built-in tools with Function calling` | `GoogleSearch` no mesmo agente que function tools; exercício 3. |
| O modelo responde sem chamar a tool | `Description` fraca ou `Instruction` não obriga; exercício 2 é justamente isso. |
| O modelo chama a tool com o argumento na caixa errada | por isso `lookupServiceStatus` normaliza com `strings.ToLower`. |
| `failed to infer input schema` | tipo não serializável em `TArgs` (canal, func, `any`). |

## Próximo lab

[Lab 02 — Instructions e structured output](../02-instructions-output/README.md)
