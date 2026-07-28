# Lab 08 — Routing

## Objetivo

Introduzir despacho condicional no grafo. O Lab 06 fechou mostrando que
`sequentialagent`/`parallelagent`/`loopagent` não conseguem expressar "se X,
rode Y; senão, rode Z" — as três formas sempre rodam **toda** a
`SubAgents` que você deu a elas. O Lab 07 resolveu a parte estrutural
(topologia explícita como `[]workflow.Edge`) mas ainda como uma corrente
linear: `Start → parse → enrich → render`, sem bifurcação. `workflow.Edge`
já tinha um campo `Route` desde o Lab 07
([`workflow.go:118`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L118)) —
só não era usado. Este lab finalmente pluga essa peça.

O padrão central é **LLM-as-router**: um nó classifica a entrada — com uma
função Go pura no modo determinístico, ou com um `llmagent` de
`OutputSchema` restrito no segundo modo — e escreve o resultado em
`Event.Routes`. O grafo em volta dele é quem decide, deterministicamente,
qual aresta seguir a partir desse valor: cada `workflow.StringRoute`
compara sua string contra `Event.Routes`, e só a aresta cujo `Route.Matches`
bate é seguida. Essa separação — "quem decide" (a classificação, cara e
potencialmente não determinística) nunca é a mesma peça que "quem despacha"
(o grafo, uma comparação de string barata e auditável) — é o que confina o
não-determinismo do LLM a exatamente uma decisão visível em
`Event.Routes`, em vez de deixá-lo se espalhar pelo resto da execução.

## Conceitos

| Símbolo | Onde |
|---|---|
| `Route` (interface) | [`workflow/workflow.go:62`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L62) |
| `Event.Routes []string` — o que os nós classificadores escrevem | [`session/session.go:126`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L126) |
| `StringRoute` | [`workflow/workflow.go:76`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L76) |
| `IntRoute` | [`workflow/workflow.go:83`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L83) |
| `BoolRoute` | [`workflow/workflow.go:90`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L90) |
| `MultiRoute[T comparable]` | [`workflow/workflow.go:97`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L97) |
| `Default` — a rota que casa quando nenhuma outra bate | [`workflow/workflow.go:109`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L109) |
| `(*EdgeBuilder).AddRoute(from, to, route)` | [`workflow/edgebuilder.go:36`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L36) |
| `(*EdgeBuilder).AddRoutes(from, map[string]Node)` | [`workflow/edgebuilder.go:58`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L58) |
| `EmittingFunctionFn[IN, OUT]` — assinatura com `emit` | [`workflow/function_node.go:41`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L41) |
| `NewEmittingFunctionNode[IN, OUT](name, fn, cfg)` | [`workflow/function_node.go:91`](https://github.com/google/adk-go/blob/v2.1.0/workflow/function_node.go#L91) |
| `NewAgentNode(a agent.Agent, cfg) (*AgentNode, error)` | [`workflow/agent_node.go:86`](https://github.com/google/adk-go/blob/v2.1.0/workflow/agent_node.go#L86) |
| `findSuccessors` — o que acontece sem rota casada e sem `Default` | [`workflow/scheduler.go:895-909`](https://github.com/google/adk-go/blob/v2.1.0/workflow/scheduler.go#L895-L909) |
| `llmagent.Config.OutputSchema *genai.Schema` | [`agent/llmagent/llmagent.go:311`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L311) |
| `classify` / `RoutePage`/`RouteTicket`/`RouteIgnore` (fixture **deste lab**) | [`triage.go:81`](triage.go#L81), [`triage.go:45-49`](triage.go#L45-L49) |

- `AddRoutes` é açúcar só para `StringRoute`: cada chave do
  `map[string]Node` vira `StringRoute(chave)` por baixo
  ([`edgebuilder.go:58-63`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L58-L63)).
  Para rotear por `IntRoute` ou `BoolRoute` não existe atalho equivalente —
  usa-se `AddRoute` diretamente, uma aresta de cada vez, como o Exercício 3
  deste lab faz.
- `Default` é uma `Route` especial
  (`var Default Route = &defaultRoute{}`, `workflow.go:109`) cujo
  `Matches` sempre devolve `false` — ela nunca "casa" no sentido comum; é o
  motor (`findSuccessors`) que trata `Default` como caso especial,
  disparando-a só quando nenhuma rota concreta da mesma origem bateu.
- O valor que uma `Route` compara vem de `Event.Routes`, uma lista de
  strings que **o nó de origem** escreve no evento que emite — este lab
  sempre escreve uma lista de um elemento só, mas o campo é uma lista
  porque um nó pode, em tese, satisfazer mais de uma rota ao mesmo tempo.

## Teoria

### Como uma `Route` decide

`StringRoute`, `IntRoute` e `BoolRoute` são só um `type` sobre um valor
primitivo (`string`, `int`, `bool`) com um método `Matches`; todos os três
delegam para o mesmo `matchRoute` interno
([`workflow.go:66-73`](https://github.com/google/adk-go/blob/v2.1.0/workflow/workflow.go#L66-L73)),
que percorre `event.Routes` procurando uma string igual a
`fmt.Sprint(valorDaRoute)`. Isso explica por que `IntRoute(3)` casa contra
`Event.Routes = []string{"3"}` — a comparação é sempre por string, mesmo
para rotas numéricas ou booleanas. `MultiRoute[T]` é a única variante que
não é um valor único: é um `[]T`, e `Matches` casa se **qualquer** elemento
da lista bater — é assim que o exemplo de referência
(`reference/adk-go/examples/workflow/routing/int/main.go:93-95`) agrupa
`{1,2,3}` → `handle_low` numa única aresta.

### O grafo deste lab

```mermaid
flowchart LR
    Start((Start)) -->|string| parse[parse]
    parse -->|Alert| classify{classify}
    classify -->|"page"| page[page]
    classify -->|"ticket"| ticket[ticket]
    classify -->|"ignore"| ignore[ignore]
    classify -.->|Default| review[review]
```

`classify` ([`triage.go:81-93`](triage.go#L81-L93)) é uma função Go pura,
total sobre exatamente três strings: `RoutePage`, `RouteTicket`,
`RouteIgnore`. O nó `classify` em `main.go` não decide nada sozinho —
`NewEmittingFunctionNode` (a assinatura que difere de `NewFunctionNode`
porque recebe um `emit func(*session.Event) error`) chama `classify(a)` e
escreve o resultado em `ev.Routes`; quem decide qual nó roda a seguir é o
grafo, comparando esse valor contra o `workflow.StringRoute` de cada aresta
de saída.

A aresta `Default → review` está no grafo (Step 5 do Lab pede
explicitamente essa rede de segurança), mas, **neste grafo específico, ela
nunca dispara**: como `classify` é total sobre as três strings que as três
`StringRoute` comparam, sempre existe uma rota concreta que bate primeiro
— `findSuccessors` só ativa `Default` quando **nenhuma** rota concreta
casou (`scheduler.go:895-909`). `Default` aqui é defensivo, não
funcional — o Exercício 2 mostra o que acontece removendo-o, e por que ele
importa de verdade mesmo assim.

### Onde `Default` realmente ganha o pão: o modo LLM

`ADK_LAB_ROUTER=llm` troca o nó `classify` por um `llmagent` com
`OutputSchema` restrito a `{"route": "page"|"ticket"|"ignore"}` (mesmo
padrão de Enum do Lab 02), envelopado por
`workflow.NewAgentNode`. O resto do grafo — as quatro arestas de saída, os
quatro nós terminais — não muda uma linha: o LLM só troca **quem** preenche
`Event.Routes`, não como o grafo usa esse valor. Um nó `route_llm`
(`NewEmittingFunctionNode`) fica entre o classificador e as arestas de
saída, normalizando a resposta do modelo — se ela desviar do schema (JSON
malformado, ou um valor fora das três strings, ainda que o `Enum` devesse
impedir isso), `parseClassifierOutput` (`main.go`) devolve deliberadamente
uma string que não bate em nenhuma `StringRoute`, e é **aí** que `Default`
dispara de verdade, levando o alerta para `review` em vez de travar o
grafo sem sucessor nenhum.

Um detalhe descoberto rodando isso de verdade, não previsto pela leitura
da API: com `OutputSchema` setado, o ADK já entrega a resposta do modelo
**decodificada** — `AgentNode`'s output chega como `map[string]any`, não
como a string JSON crua
(`llmagent.ProcessLLMAgentOutput`,
[`llm_agent_wrapper.go:174-226`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llm_agent_wrapper.go#L174-L226),
grava `ev.Output = parsed` antes do `AgentNode` sequer rodar). A primeira
versão de `parseClassifierOutput` assumia uma string e sempre caía no
fallback `Default`; um `fmt.Fprintln(os.Stderr, ...)` temporário dentro do
nó — depois removido — mostrou `in= map[route:page]` em vez do texto JSON
esperado. `parseClassifierOutput` (`main.go`) trata os dois formatos: o
`map[string]any` é o caminho real com `OutputSchema`; o `string` é um
fallback defensivo.

### `AddRoutes` só para `StringRoute`

`(*EdgeBuilder).AddRoutes(from, map[string]Node)`
([`edgebuilder.go:58-63`](https://github.com/google/adk-go/blob/v2.1.0/workflow/edgebuilder.go#L58-L63))
existe só para o caso comum — várias `StringRoute` saindo do mesmo nó — e
internamente é só um loop chamando `AddRoute(from, to, StringRoute(chave))`
para cada entrada do mapa. Não existe `AddRoutes` equivalente para
`IntRoute`/`BoolRoute`/`MultiRoute`: para essas, é `AddRoute` (ou o literal
`workflow.Edge{From, To, Route: ...}`, como este lab usa) uma aresta de
cada vez — ver o Exercício 3.

## Passo a passo

1. **Testes primeiro.**

   ```bash
   go test ./labs/08-routing/ -v
   ```

   `TestClassify` cobre os três destinos, as bordas exatas dos dois
   limiares (`1.0` e `20.0`) e o fallback de serviço desconhecido.
   `TestGraph_Dispatch` é o teste que importa de verdade: ele monta o
   mesmo grafo determinístico de `main.go` e confirma que cada alerta
   chega no **nó** certo — cada nó terminal produz um prefixo
   distinguível (`PAGE:`/`TICKET:`/`IGNORED:`), então a asserção não tem
   ambiguidade sobre qual nó rodou. Essa é uma propriedade diferente de
   "`classify` devolve a string certa": `classify` pode estar perfeita e
   uma aresta pode estar ligada ao nó errado — só o teste no nível do
   grafo pega isso. Prova real, feita ao construir este lab: trocando
   `{From: classifyNode, To: pageNode, Route: StringRoute(RoutePage)}` e
   `{..., To: ticketNode, Route: StringRoute(RouteTicket)}` de lugar
   (mesmas rotas, nós invertidos), `go test` passa a falhar assim:

   ```
   --- FAIL: TestGraph_Dispatch/page_chega_no_nó_page (0.00s)
       triage_test.go:226: graph output = "TICKET: auth-gateway queued for human triage (71.5% error rate)", want prefix "PAGE:" (wrong node reached — mis-wired edge?)
   ```

   Revertendo a troca, os 4 subtestes voltam a passar. Todos os testes
   rodam offline, sem `.env` e sem rede — `TestGraph_Dispatch` só exercita
   o modo determinístico (`ADK_LAB_ROUTER=llm` não é testável sem chave de
   API, por isso `make test` nunca precisa dele).

2. **Modo determinístico, os três destinos.**

   ```bash
   echo "auth-gateway outage 71.5" | make run-08
   ```
   ```
   Agent -> PAGE: auth-gateway escalated to on-call (71.5% error rate)
   ```

   ```bash
   echo "checkout-api latency 4.2" | make run-08
   ```
   ```
   Agent -> TICKET: checkout-api queued for human triage (4.2% error rate)
   ```

   ```bash
   echo "search-indexer noise 0.3" | make run-08
   ```
   ```
   Agent -> IGNORED: search-indexer treated as noise (0.3% error rate)
   ```

   Os três valores de `ErrorRatePct` são consistentes com
   `serviceFleet` do Lab 01 (`labs/01-tools/sre.go:76`): `auth-gateway`
   está em `outage` (71.5%, aqui vira `page`), `checkout-api` está
   `degraded` (4.2%, vira `ticket`), `search-indexer` está `healthy`
   (0.3%, vira `ignore`).

3. **Modo LLM-as-router.**

   ```bash
   ADK_LAB_ROUTER=llm make run-08
   ```
   ```
   auth-gateway outage 71.5
   Agent -> {"route":"page"}
   ```

   O texto que aparece — `{"route":"page"}` — **não** é o output do nó
   `page`; é o texto bruto que o classificador (um `llmagent` de verdade)
   respondeu. O grafo, por trás disso, dispatchou corretamente para o nó
   `page`: instrumentando `pageNode`/`ticketNode`/`ignoreNode` com um
   print temporário (removido antes de commitar) confirma, para os três
   alertas do passo 2, que exatamente um nó terminal roda e com o `Alert`
   certo — `DEBUG page node ran with {auth-gateway outage 71.5}` para o
   primeiro, e o equivalente para os outros dois. O motivo do console
   mostrar só o JSON cru está documentado no Troubleshooting; o mesmo
   comportamento acontece rodando o exemplo oficial equivalente
   (`reference/adk-go/examples/workflow/routing/llm`) — não é um bug
   deste lab.

## Exercícios

1. *(fácil)* Acrescente uma quarta classe — por exemplo `RouteEscalate`,
   para um alerta de serviço conhecido com `ErrorRatePct >= 90` (uma
   faixa acima de `page`, para incidentes que precisam de um segundo
   on-call). Adicione o `case` em `classify` (`triage.go`), um novo nó
   terminal em `main.go`, e a aresta
   `{From: classifyNode, To: escalateNode, Route: workflow.StringRoute(RouteEscalate)}`.
   Rode os testes de novo — `TestGraph_Dispatch` não vai cobrir a classe
   nova sozinho; adicione um caso de teste para ela também, confirmando
   que a propriedade "cada classe chega no nó certo" continua valendo.
   Agora esqueça de propósito de adicionar a aresta nova (só o `case` em
   `classify`) e rode `go test` — o que acontece é exatamente o
   Exercício 2, só que descoberto pelo teste em vez de por você: sem uma
   aresta para `RouteEscalate` e com `Default` presente, o alerta cai em
   `review`, silenciosamente, e um teste que espera o prefixo `ESCALATE:`
   falha limpo. É o cenário exato que `Default` foi desenhado para
   amortecer.

2. *(quebrado de propósito)* Ver
   [`solucao/exercicio-2-sem-default/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/08-routing/solucao/exercicio-2-sem-default).
   Remova a aresta `workflow.Default` do grafo determinístico e mande uma
   entrada que não casa nenhuma rota concreta — antes de olhar a solução,
   responda: você espera que a execução erre, trave, ou termine em
   silêncio? A resposta real, confirmada rodando com prints de depuração
   dentro de cada nó: **nem erra, nem trava** — o processo termina
   normalmente, sem `AGENT_ERROR`, e o nó `classify` roda sem problema
   nenhum; só que nenhum nó sucessor é agendado depois dele. O texto que
   sobra no console não é silêncio total — é o `Alert` cru que `classify`
   já tinha gravado no seu próprio `Event.Output` antes de emitir a rota,
   sem o prefixo `PAGE:`/`TICKET:`/`IGNORED:` que um nó terminal real
   produziria. `workflow/scheduler.go:906-909` documenta isso
   explicitamente: "the workflow silently dead-ends at this node... not
   an error." Ver `solucao/README.md` para a transcrição completa.

3. *(fácil)* Troque `StringRoute` por `IntRoute` sobre um score numérico.
   Em vez de `classify` devolver `"page"`/`"ticket"`/`"ignore"`, escreva
   uma função `severityScore(a Alert) int` que devolva `0` (ignore),
   `1` (ticket) ou `2` (page) — os mesmos limiares, só que como inteiro —
   e troque as três arestas de `main.go` para
   `{From: classifyNode, To: pageNode, Route: workflow.IntRoute(2)}`
   (e equivalente para as outras duas). Como não existe `AddRoutes` para
   `IntRoute`, cada aresta precisa ser escrita à mão com `AddRoute` ou o
   literal `workflow.Edge{...}` — não tem atalho de mapa. Confirme que
   `ev.Routes = []string{fmt.Sprint(score)}` (a mesma técnica do exemplo
   de referência `routing/int/main.go:52`) ainda casa corretamente contra
   `IntRoute`, porque a comparação, por baixo, é sempre por string.

4. *(o exercício central)* Ver
   [`solucao/exercicio-4-llm-router/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/08-routing/solucao/exercicio-4-llm-router).
   Rode o LLM-as-router sobre 10 alertas fixos e meça: em quantas o
   classificador concorda com `classify()`? Resultado real, obtido
   rodando duas vezes: **10/10** nas duas — mas isso reflete que a
   `Instruction` do classificador recebeu os mesmos limiares numéricos
   que `classify()` usa, não uma capacidade geral do modelo de "sentir"
   severidade. Tente reescrever a instrução removendo os números exatos
   (deixando só descrições qualitativas) e rodar de novo — a taxa de
   concordância deixa de ser 10/10; ver `solucao/README.md` para a
   transcrição completa e a discussão.

## Critérios de sucesso

- **(a)** `go test ./labs/08-routing/ -v` passa, sem rede e sem infra —
  incluindo `TestGraph_Dispatch`, que roda o grafo determinístico inteiro
  via `runner.NewInMemory` e confirma, para cada classe, que o **nó**
  certo rodou (prefixo `PAGE:`/`TICKET:`/`IGNORED:` distinguível) — não
  só que `classify()` devolve a string certa.
- **(b)** Você provou isso na prática, não só leu a afirmação: mis-wire
  duas arestas do grafo em `triage_test.go`, rode `go test`, confirme que
  ele falha apontando o nó errado, e reverta. (Feito ao construir este
  lab — ver Passo a passo 1 para a transcrição real da falha.)
- **(c)** `make run-08` produz a saída determinística mostrada no Passo a
  passo para os três destinos (`page`/`ticket`/`ignore`), sem variação
  entre execuções.
- **(d)** `ADK_LAB_ROUTER=llm make run-08` roda de ponta a ponta sem
  erro. O critério aqui **não** é "o LLM classificou certo" — é "o grafo
  despachou para o nó que a rota emitida indicava", uma propriedade
  determinística sobre o mecanismo de despacho, independente de o modelo
  ter acertado a classificação. Você sabe demonstrar isso (instrumentando
  os nós terminais, como este README fez) mesmo quando o console só
  mostra o JSON cru do classificador.
- **(e)** Você rodou o Exercício 2 de verdade e sabe descrever, sem
  ambiguidade, o que acontece com uma entrada sem rota casada e sem
  `Default`: nem erro, nem travamento — o grafo termina normalmente,
  silenciosamente, sem agendar nenhum nó sucessor.

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `ADK_LAB_ROUTER=llm make run-08` mostra `Agent -> {"route":"page"}` em vez do texto do nó `page` | Não é um bug deste lab — é como `cmd/launcher/console/console.go:204-268` renderiza a saída: ele imprime o texto de **qualquer** evento com `Content` não-nulo (incluindo o texto bruto do classificador LLM) e marca `printedContent = true`; a partir daí, o fallback que imprimiria `finalOutput` (`console.go:267-268`) nunca dispara, mesmo que o grafo tenha dispatchado corretamente para um nó terminal depois. O exemplo oficial equivalente (`reference/adk-go/examples/workflow/routing/llm`) tem exatamente o mesmo comportamento — confirmado rodando os dois lado a lado. Para ver o dispatch real acontecendo, instrumente os nós terminais com um print temporário (feito para escrever este README) ou escreva um teste com `runner.NewInMemory` inspecionando todos os eventos, não só o texto do console. |
| `API_KEY_INVALID` rodando `ADK_LAB_ROUTER=llm go run ./labs/08-routing console` direto (sem `make`) | Uma chave antiga no seu shell (`GOOGLE_API_KEY`/`GEMINI_API_KEY` exportadas globalmente) está sombreando o valor do `.env` — `internal/labkit.LoadEnv` não sobrescreve variáveis já presentes no ambiente. Use `env -u GOOGLE_API_KEY -u GEMINI_API_KEY ADK_LAB_ROUTER=llm go run ./labs/08-routing console`, ou prefira `make run-08` (que roda `. ./.env` antes, sobrescrevendo a variável no subshell do Make). |
| `Warning: Both GOOGLE_API_KEY and GEMINI_API_KEY are set. Using GOOGLE_API_KEY.` | Aviso inofensivo do SDK genai — as duas variáveis apontam para o mesmo backend (Gemini API); `GOOGLE_API_KEY` vence. Não afeta o resultado dos labs. |
| `AGENT_ERROR: expected format "service message errorRatePct" ...` | Mesma validação de `parseAlert` do Lab 07 — o input precisa ser exatamente três campos separados por espaço. |
| Um alerta de serviço desconhecido não cai em `review` | Comportamento esperado, não um bug: `classify` (`triage.go:81-93`) trata serviço desconhecido como fallback para `RouteTicket`, não como uma quarta rota sem aresta — só o Exercício 2 (com uma classe genuinamente sem aresta) alcança `review`/o dead-end silencioso. |
| `go run ./labs/08-routing console` (sem `ADK_LAB_ROUTER=llm`) não pede `.env`/API key | Esperado — o modo determinístico não instancia nenhum modelo; `internal/labkit.MustModel` só é chamado dentro do `if os.Getenv("ADK_LAB_ROUTER") == "llm"` em `main.go`. |

## Próximo lab

[Lab 09 — Fan-out/fan-in](../09-fanout-fanin/README.md)
