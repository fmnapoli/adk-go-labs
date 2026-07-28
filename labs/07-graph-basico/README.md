# Lab 07 — Graph workflow básico

## Objetivo

Construir o primeiro grafo do Módulo 4: três `workflow.NewFunctionNode`
encadeados com `workflow.Chain`, virando uma lista de `workflow.Edge` que
`workflowagent.New` envelopa como um `agent.Agent` normal. O ponto central é
o princípio "um grafo é um agente" — `workflowagent.New` devolve exatamente
a mesma interface que `llmagent.New` ou `sequentialagent.New` (Lab 06)
devolvem — e por que isso importa na prática: um grafo pode ser sub-agente
de outro agente, ou de outro grafo, sem nenhum tratamento especial. É a
propriedade que torna os Labs 08–13 componíveis em vez de um monólito de
`if`s. Este lab não usa LLM nenhum: os três nós são funções Go puras, o que
torna o grafo inteiro testável sem rede, sem custo e sem não-determinismo —
ver `nodes_test.go`.

## Conceitos

| Símbolo | Onde |
|---|---|
| `NewFunctionNode[IN, OUT any](name, fn, cfg)` | [`workflow/function_node.go:61`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L61) |
| `Chain(nodes ...Node) []Edge` | [`workflow/edgebuilder.go:71`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L71) |
| `(*EdgeBuilder).Add(from, to Node) *EdgeBuilder` | [`workflow/edgebuilder.go:28`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L28) |
| `Node` (a interface que todo nó — inclusive `Start` — implementa) | [`workflow/workflow.go:33`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L33) |
| `Edge{From, To, Route}` | [`workflow/workflow.go:118`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L118) |
| `var Start Node` — sentinela de entrada | [`workflow/workflow.go:125`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L125) |
| `workflowagent.Config` | [`agent/workflowagent/workflow.go:32`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L32) |
| `workflowagent.New(cfg Config) (agent.Agent, error)` | [`agent/workflowagent/workflow.go:47`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagent/workflow.go#L47) |
| `workflow.NodeConfig` | [`workflow/config.go:55`](https://github.com/google/adk-go/blob/v2.1.0/workflow/config.go#L55) |
| `userInput` — como o texto do usuário vira o input de `Start` | [`workflow/workflow.go:327-339`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L327-L339) |
| `runner.NewInMemory(appName, agent.Agent) (*Runner, error)` | [`runner/runner.go:129`](https://github.com/google/adk-go/blob/v2.1.0/runner/runner.go#L129) |
| `(*Runner).Run(ctx, userID, sessionID, msg, cfg) iter.Seq2[*session.Event, error]` | [`runner/runner.go:181`](https://github.com/google/adk-go/blob/v2.1.0/runner/runner.go#L181) |
| type-assertion + fallback JSON na entrada de um `FunctionNode` (onde o Exercício 3 realmente estoura) | [`workflow/function_node.go:251-260`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L251-L260) |
| `validateStaticSchemas` — só compara schemas quando os dois lados de uma edge declaram um | [`workflow/validation.go:487-503`](https://github.com/google/adk-go/blob/v2.1.0/workflow/validation.go#L487-L503) |
| `Alert` / `Enriched` / `parseAlert` / `enrich` / `render` (fixture **deste lab**, não do ADK) | [`nodes.go:13`](nodes.go#L13), [`nodes.go:21`](nodes.go#L21), [`nodes.go:51`](nodes.go#L51), [`nodes.go:88`](nodes.go#L88), [`nodes.go:95`](nodes.go#L95) |

- `workflowagent.Config.Edges` é literalmente um `[]workflow.Edge` — não
  existe um tipo exportado `Graph`; o grafo é só a lista de edges que `New`
  passa para `workflow.New` internamente.
- `Chain(a, b, c)` é açúcar para as edges `a→b, b→c` — equivalente a montar
  cada `workflow.Edge` manualmente com `EdgeBuilder.Add`, mas sem repetir os
  nós nas duas pontas. Exercício 2 prova a equivalência.
- `workflowagent.New` devolve um `agent.Agent`: o mesmo tipo que qualquer
  outro construtor de agente do SDK devolve. É esse contrato compartilhado
  que permite grafo dentro de grafo e grafo como sub-agente de um
  `llmagent`. Exercício 4.

## Teoria

### Nó, aresta, `Start`

Um `workflow.Node` é qualquer coisa que sabe rodar sobre um input e devolver
um output — `FunctionNode` (este lab) é a implementação mais simples,
envelopando uma função Go pura, mas o mesmo tipo `Node` também cobre nós que
chamam um `llmagent`, nós que rodam ferramentas, e nós dinâmicos (Lab 10).
Uma `workflow.Edge{From, To, Route}` liga dois nós; sem `Route`, é uma
aresta incondicional — sempre que `From` termina, `To` roda em seguida.
`workflow.Start` é um nó sentinela sem lógica própria: ele só marca por onde
o grafo começa e repassa, sem tocar, o input inicial da invocação para o
primeiro nó real.

Esse input inicial vem do texto do usuário: `userInput`
(`workflow.go:327-339`) concatena as partes de texto do `UserContent` da
invocação numa única `string`, e é essa `string` que `Start` propaga. É por
isso que o primeiro nó real deste grafo — `parse` — está tipado para
receber `string`: não é uma escolha arbitrária, é o único tipo que `Start`
pode entregar.

### A tipagem entre nós

`NewFunctionNode[IN, OUT any](name, fn, cfg)` infere `IN` e `OUT` da
assinatura da função Go que você passa. O retorno de um nó vira, literalmente,
o argumento de entrada do próximo:

```
Start → parse(string) → Alert → enrich(Alert) → Enriched → render(Enriched) → string
```

`parse` devolve `Alert`; `enrich` está declarado para receber exatamente
`Alert`. `enrich` devolve `Enriched`; `render` está declarado para receber
exatamente `Enriched`. Não existe um "barramento" genérico por trás do
grafo carregando `any` de nó em nó sem checagem nenhuma — cada
`FunctionNode` sabe seu próprio `IN`/`OUT` concreto, e é essa informação que
o Exercício 3 explora: o encadeamento *parece* garantido pelo compilador
porque cada `NewFunctionNode` isolado é type-safe, mas a ligação *entre*
dois nós — o `Edge` que diz "a saída de `enrich` alimenta `render`" — não
carrega tipo nenhum no nível do `[]Edge`. Ver Exercício 3 para onde isso
realmente é checado.

```mermaid
flowchart LR
    Start((Start)) -->|string| parse[parse]
    parse -->|Alert| enrich[enrich]
    enrich -->|Enriched| render[render]
    render -->|string| End(["saída final"])
```

### Por que topologia explícita bate a implícita do Lab 06

O Lab 06 fechou mostrando que `sequentialagent`/`parallelagent`/`loopagent`
não conseguem expressar "se X, rode Y; senão, rode Z" — as três formas
sempre rodam **toda** a `SubAgents` que você deu a elas, na mesma
composição fixa decidida em `main.go`. Este lab não introduz uma aresta
condicional ainda (isso é o Lab 08 — Routing), mas já resolve a limitação
mais estrutural: aqui a topologia é um valor Go de primeira classe —
`[]workflow.Edge` — que você pode inspecionar, montar programaticamente
(Exercício 2), ou gerar dinamicamente (Lab 10), em vez de estar amarrada à
escolha entre três construtores fixos. `workflow.Edge{From, To, Route}`
(`workflow.go:118`) já tem um campo `Route` — não usado neste lab, mas é
literalmente o encaixe onde o Lab 08 pluga a aresta condicional que o Lab
06 provou que faltava.

### Como rodar um `agent.Agent` programaticamente, sem o launcher

`workflowagent.New` devolve um `agent.Agent` — uma interface com um único
método relevante para rodar, `Run(InvocationContext) iter.Seq2[*session.Event,
error]`. O launcher (`cmd/launcher/full`) é uma forma de dirigir isso; a
outra, usada em `nodes_test.go` e reaproveitada a partir daqui em todo o
Módulo 4, é `runner.NewInMemory` + `(*Runner).Run`:

```go
r, err := runner.NewInMemory("app-name", root) // root: agent.Agent
// ...
msg := &genai.Content{Parts: []*genai.Part{{Text: "checkout-api latency 4.2"}}}
for event, err := range r.Run(ctx, "user-id", "session-id", msg, agent.RunConfig{}) {
    // event.Output != nil em cada nó que produziu saída; o último visto
    // antes do loop terminar é a saída final do grafo.
}
```

`runner.NewInMemory` (`runner.go:129`) monta `Runner` com sessão, artifact
e memory service todos em memória, e `AutoCreateSession=true` — não precisa
criar sessão à mão antes de rodar. `(*Runner).Run` (`runner.go:181`) monta o
`agent.InvocationContext` de verdade (o mesmo caminho que o launcher usa em
produção) e devolve o mesmo `iter.Seq2[*session.Event, error]` que
`agent.Agent.Run` devolve — só que aqui você itera sobre ele diretamente no
teste, em vez de o console imprimir cada evento. Essa é a diferença
importante frente a montar um `agent.InvocationContext` (ou
`agent.Context`) manualmente por mock: `runner.NewInMemory` é a forma
pública e documentada de rodar um `agent.Agent` fora do launcher — não uma
struct de teste interna do próprio pacote `workflow`/`workflowagent`
(que existe, mas satisfaz uma interface com mais de dez métodos só para
rodar um `Run`). Ver `TestGraph_EndToEnd` em `nodes_test.go` para o teste
completo.

## Passo a passo

1. **Testes primeiro.**

   ```bash
   go test ./labs/07-graph-basico/ -v
   ```

   `TestParseAlert`, `TestEnrich` e `TestRender` são tabelas sobre as três
   funções puras — sem grafo, sem `agent.Context`. `TestGraph_EndToEnd`
   monta o mesmo grafo de `main.go` (`Start → parse → enrich → render`) e
   roda com `runner.NewInMemory`, sem LLM. Todos os 4 testes passam, e não
   pedem rede nem `.env`.

2. **Rodar o grafo de verdade.**

   ```bash
   echo "checkout-api latency 4.2" | make run-07
   ```

   Saída real (o console não ecoa o texto digitado quando o stdin vem de um
   pipe — só o prompt `User -> ` aparece vazio; a resposta do grafo é a
   linha `Agent ->`):

   ```
   User -> 
   Agent -> [checkout-api] latency (4.2% error rate) severity=warning runbook=runbooks/investigate.md
   ```

   `4.2` cai no mesmo valor de `ErrorRatePct` que `serviceFleet["checkout-api"]`
   usa no Lab 01 (`labs/01-tools/sre.go:76`, status `"degraded"`) — a
   severidade `warning` que este grafo calcula é consistente com esse
   fixture, não um número arbitrário.

   Um alerta mais grave, mesma faixa que `auth-gateway` no Lab 01
   (`ErrorRatePct: 71.5`, status `"outage"`):

   ```bash
   echo "auth-gateway outage 71.5" | make run-07
   ```

   Saída real:

   ```
   Agent -> [auth-gateway] outage (71.5% error rate) severity=page runbook=runbooks/page-oncall.md
   ```

   (a severidade `page` bate com o status `"outage"` do fixture — a maior
   das quatro faixas deste lab).

3. **Um input malformado, para ver o erro de `parseAlert` de ponta a ponta.**

   ```bash
   echo "checkout-api latency muito-alta" | make run-07
   ```

   Saída real (o processo não crasha; o erro vira `AGENT_ERROR` no console):

   ```
   AGENT_ERROR: errorRatePct "muito-alta" is not numeric: strconv.ParseFloat: parsing "muito-alta": invalid syntax
   ```

## Exercícios

1. *(fácil)* Insira um quarto nó entre `enrich` e `render` — por exemplo
   `annotate`, que recebe `Enriched` e devolve `Enriched` com um campo a
   mais preenchido (ou simplesmente loga e repassa sem mudar nada). Troque
   só a linha do `workflow.Chain(...)` em `main.go` para incluir o novo nó
   no meio; `parse`, `enrich` e `render` não precisam mudar nenhuma linha.
   Rode de novo com `checkout-api latency 4.2` e confirme que o resultado
   final continua correto. Isso é o ponto de topologia explícita: adicionar
   um nó é uma mudança na lista de edges, não uma mudança na assinatura dos
   nós vizinhos.

2. *(fácil)* Troque `workflow.Chain(workflow.Start, parseNode, enrichNode,
   renderNode)` por `workflow.NewEdgeBuilder().Add(workflow.Start,
   parseNode).Add(parseNode, enrichNode).Add(enrichNode,
   renderNode).Build()`. Rode os testes e o `make run-07` de novo — a saída
   deve ser bit-a-bit idêntica, porque `Chain` (`edgebuilder.go:71-79`) só
   gera essa mesma sequência de `Edge{From, To}` como açúcar sintático.

3. *(quebrado de propósito)* Um nó cujo tipo de **saída** não bate com o
   tipo de **entrada** do seguinte. Rode a solução, que já reproduz o bug
   isolado (`enrich` "refatorado" para devolver só a severidade, `string`,
   enquanto `render` continua esperando `Enriched` inteiro):

   ```bash
   go run ./labs/07-graph-basico/solucao/exercicio-3-quebrado console
   ```

   com qualquer alerta válido, ex. `checkout-api latency 4.2`. Antes de
   olhar a saída, responda: você espera que `workflowagent.New` recuse esse
   grafo na construção, ou que ele aceite e o erro só apareça quando você
   roda uma mensagem?

   A resposta real, observada rodando este exercício: **`workflowagent.New`
   aceita o grafo sem erro nenhum.** O log da construção imprime
   explicitamente que não houve falha. O erro só aparece na **execução**,
   dentro do primeiro evento do nó `render`:

   ```
   AGENT_ERROR: new function node: invalid input type, expected *main.Enriched: json: cannot unmarshal string into Go value of type main.Enriched
   ```

   Por quê: `NewFunctionNode` (a função que este lab usa) nunca declara um
   `InputSchema`/`OutputSchema` explícito — passa `nil, nil` para o
   construtor interno. `validateStaticSchemas`
   (`validation.go:487-503`) só compara os dois lados de uma edge quando
   **ambos** declaram um schema; com os dois `nil`, ela pula a
   comparação silenciosamente. A checagem que existe de fato mora dentro do
   wrapper que cada `FunctionNode` gera em torno da sua função
   (`function_node.go:251-260`): ele tenta `input.(IN)` e, se a asserção de
   tipo falhar, tenta convertê-lo via JSON antes de desistir — é aí,
   avaliado a cada ativação do nó, não uma vez na construção do grafo, que
   o mismatch deste exercício estoura. Leia o comentário de topo de
   [`solucao/exercicio-3-quebrado/main.go`](solucao/exercicio-3-quebrado/main.go)
   para os detalhes linha a linha.

   **E como fazer o grafo recusar isso na construção?** Trocando o
   construtor. [`NewFunctionNodeWithSchema`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L66)
   recebe `inputSchema, outputSchema *jsonschema.Schema` explícitos; com os
   dois lados de uma edge declarando schema, `validateStaticSchemas` deixa
   de pular a comparação e o mismatch vira erro de `workflowagent.New`, não
   de execução. O trade-off é o de sempre: você paga em verbosidade — dois
   schemas escritos à mão por nó — para mover a falha da execução para a
   construção. Num grafo de três nós puros como este, não compensa; num
   grafo grande, com nós que só rodam num ramo raro, compensa muito, porque
   sem isso o mismatch só aparece no dia em que aquele ramo executa. Vale
   como quinto exercício opcional: converter só a edge `enrich → render`
   para schemas explícitos e confirmar que o erro muda de lugar.

4. *(o exercício central)* Embrulhe o grafo inteiro deste lab como
   sub-agente de um `llmagent`, provando "um grafo é um agente" na prática:

   ```go
   graphAgent, _ := workflowagent.New(workflowagent.Config{
       Name:  "alert_pipeline",
       Edges: edges, // as mesmas edges de main.go
   })
   coordinator, _ := llmagent.New(llmagent.Config{
       Name:      "sre_coordinator",
       Model:     labkit.MustModel(ctx),
       Instruction: "Quando o usuário reportar um alerta, delegue para alert_pipeline.",
       SubAgents: []agent.Agent{graphAgent},
   })
   ```

   Repare que `graphAgent` entra em `SubAgents` — o mesmo campo de
   `agent.Config` que o Lab 06 usou para compor `llmagent`s entre si — sem
   nenhum tipo especial de "sub-agente-grafo". Rode com um `llmagent` raiz
   de verdade (isso, sim, precisa de `labkit.MustModel` e de uma API key) e
   confirme que o modelo consegue transferir a conversa para
   `alert_pipeline` como transferiria para qualquer outro `llmagent`. Não é
   necessário deixar essa versão commitada — é um experimento para rodar e
   descartar.

## Critérios de sucesso

- **(a)** `go test ./labs/07-graph-basico/ -v` passa, sem rede e sem infra
  — incluindo `TestGraph_EndToEnd`, que roda o grafo inteiro (`Start →
  parse → enrich → render`) via `runner.NewInMemory`, **sem LLM**, e
  compara a saída final byte a byte com `render(enrich(parseAlert(...)))`
  chamado diretamente.
- **(b)** `make run-07` produz a saída determinística mostrada no Passo a
  passo para `checkout-api latency 4.2` (severidade `warning`) e para
  `auth-gateway outage 71.5` (severidade `page`) — sem variação entre
  execuções, porque não há modelo nenhum decidindo nada.
- **(c)** Você rodou o Exercício 3 de verdade e consegue dizer, sem
  ambiguidade, **onde** o erro de tipo aparece — não na construção do
  grafo (`workflowagent.New` não falha), mas na execução, dentro do nó que
  recebeu o tipo errado — e **por quê** (`NewFunctionNode` sem schema
  explícito não tem checagem estática entre nós; a checagem real é a
  asserção de tipo + fallback JSON dentro do wrapper de cada nó).
- **(d)** Você sabe apontar, no código deste lab, a linha exata onde a
  saída de um nó vira a entrada do próximo (a assinatura de cada
  `func(ctx agent.Context, input X) (Y, error)` passada a `NewFunctionNode`
  em `main.go`) — sem precisar abrir o `workflow.Chain` para entender o
  encadeamento.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `AGENT_ERROR: expected format "service message errorRatePct" (3 fields), got N field(s)` | `parseAlert` só aceita exatamente 3 campos separados por espaço — `service message errorRatePct`. Mensagem com espaços extras, faltando a taxa, ou com um campo a mais cai aqui. |
| `AGENT_ERROR: errorRatePct "..." is not numeric` | O terceiro campo não parseia como `float64` — checar se não é texto (`"muito-alta"`) no lugar do número. |
| `AGENT_ERROR: errorRatePct must be in [0,100], got ...` | Taxa fora do intervalo fechado `[0,100]` — negativa ou acima de 100. |
| `AGENT_ERROR: new function node: invalid input type, expected *main.Enriched: json: cannot unmarshal ...` | Comportamento esperado do Exercício 3 — mismatch de tipo entre `enrich` e `render`, detectado na execução, não na construção. Ver Exercício 3. |
| `go run ./labs/07-graph-basico console` não pede `GOOGLE_API_KEY`/`.env` | Esperado — este lab não instancia nenhum modelo; `internal/labkit.MustModel` nunca é chamado. Diferente de todo lab anterior. |
| `make run-07` reclama de "esqueleto (sem main.go)" | Só acontece se `labs/07-graph-basico/main.go` não existir — confirme que você está na raiz do repo e que o arquivo foi criado. |

## Próximo lab

[Lab 08 — Routing](../08-routing/README.md)
