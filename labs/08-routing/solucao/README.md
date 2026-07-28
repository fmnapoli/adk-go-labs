# Soluções — Lab 08

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — quarta classe | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — sem `Default`, entrada que não casa rota nenhuma | [`exercicio-2-sem-default/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/08-routing/solucao/exercicio-2-sem-default) |
| 3 — `StringRoute` → `IntRoute` sobre um score numérico | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 4 — LLM-as-router vs. `classify()`, 10 entradas | [`exercicio-4-llm-router/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/08-routing/solucao/exercicio-4-llm-router) |

Os exercícios 1 e 3 são de diagnóstico — mudança pequena, sem um "programa
certo" à parte; a seção Exercícios do README do lab já traz o raciocínio.

## Exercício 2 — sem `Default`, entrada que não casa rota nenhuma

### O que existe

[`exercicio-2-sem-default/main.go`](exercicio-2-sem-default/main.go) é uma
cópia standalone do grafo determinístico do lab, com duas arestas a menos
de propósito: não há `StringRoute(RouteIgnore) → ignoreNode`, e não há
`workflow.Default`. Um alerta que `classify` mandaria para `"ignore"` (baixa
taxa de erro) não casa **nenhuma** aresta de saída do nó `classify`.

No `main.go` do lab, removido `workflow.Default` sozinho não mudaria nada
observável: `classify` é total sobre exatamente três strings, e as três
estão ligadas a um nó — `Default` nunca dispara ali. Para reproduzir "uma
entrada que não casa nenhuma rota" de verdade, é preciso também tirar uma
das três arestas concretas, não só o `Default`.

### Pergunta do exercício

Remova a aresta `Default` e mande uma entrada que não casa nenhuma rota
concreta. O que acontece com a execução? Ela erra, trava, ou termina em
silêncio?

### Resposta, confirmada rodando de verdade

Nem erra, nem trava. Rodando com um alerta que `classify` classificaria
como `"ignore"`:

```bash
echo "search-indexer noise 0.3" | go run ./labs/08-routing/solucao/exercicio-2-sem-default console
```

```
2026/07/28 workflowagent.New (construção) NÃO falhou — grafo "alert_triage_no_default" construído normalmente apesar de "classify" não ter aresta nenhuma para RouteIgnore nem um Default.


User -> 
Agent -> {"Service":"search-indexer","Message":"noise","ErrorRatePct":0.3}
User -> 
EOF detected, exiting...
```

O processo termina no tempo normal (comparado a um `timeout 15` explícito
usado para confirmar isso — não há travamento), sem `AGENT_ERROR`.
Instrumentando cada nó com um print temporário (removido da versão final —
ver o comentário de topo de `exercicio-2-sem-default/main.go` para a
transcrição completa) confirma exatamente o que aconteceu: `classify` roda
e calcula `route = "ignore"` normalmente, mas nem `"page"` nem `"ticket"`
rodam depois dele — nenhum nó sucessor é agendado.

O texto que o console mostra — `{"Service":"search-indexer",...}` — não é
o output de um nó terminal (não tem o prefixo `PAGE:`/`TICKET:`/`IGNORED:`
que os nós reais produzem): é o `Alert` cru que o próprio nó `classify`
gravou em `Event.Output` antes de emitir sua rota
(`ev.Output = a` em `exercicio-2-sem-default/main.go`). Como nenhum evento
depois dele carrega um `Output` mais novo, é esse valor que sobra quando o
console (`cmd/launcher/console/console.go:264-268`) formata o
`finalOutput` do turno. Se `classify` não gravasse nada em `Event.Output`,
a tela ficaria mesmo em branco depois de `Agent -> `.

### Onde isso está documentado no motor

`workflow/scheduler.go:906-909` (comentário de `findSuccessors`) descreve
exatamente esse comportamento, palavra por palavra:

> If every outgoing edge has a concrete Route and none matched, and no
> Default is present, the workflow silently dead-ends at this node. The
> absence of a matching route is treated as a deliberate decision not to
> continue, not an error.

Ou seja: a ausência de rota casada, sem `Default`, é tratada como uma
decisão deliberada de não continuar — não como um bug do motor nem uma
condição de erro. É por isso que `Default` é chamado de "rede de
segurança" no README do lab: sem ele, um `classify` que algum dia devolver
uma quarta string (Exercício 1 do lab, se a aresta correspondente for
esquecida) não quebra o grafo com um erro ruidoso — ele só... para, e sem
um teste como `TestGraph_Dispatch` (`../../triage_test.go`) cobrindo
justamente essa classe, ninguém percebe.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/08-routing/... && go test ./labs/08-routing/
```
```
ok  	github.com/fmnapoli/adk-go-labs/labs/08-routing	0.007s
```

## Exercício 4 — LLM-as-router vs. `classify()`, 10 entradas

### O que existe

[`exercicio-4-llm-router/main.go`](exercicio-4-llm-router/main.go) roda os
mesmos 10 alertas fixos por dois caminhos: `classify()` (função pura,
restaurada aqui) e um grafo idêntico ao modo `ADK_LAB_ROUTER=llm` de
`../../main.go` — mesma `Instruction`, mesmo `OutputSchema`. Para cada
alerta, ele compara a rota que `classify()` devolveu com a rota que o
grafo LLM realmente despachou (não o texto cru do modelo — a rota que
`Event.Routes` carregou e que efetivamente ativou um nó terminal), e
conta quantas das 10 batem.

### Resultado real (duas execuções, mesmo resultado nas duas)

```bash
go run ./labs/08-routing/solucao/exercicio-4-llm-router
```

```
 1. auth-gateway    rate= 71.50%  classify=page    llm=page          match
 2. auth-gateway    rate= 20.00%  classify=page    llm=page          match
 3. checkout-api    rate=  4.20%  classify=ticket  llm=ticket        match
 4. checkout-api    rate= 19.99%  classify=ticket  llm=ticket        match
 5. checkout-api    rate=  1.00%  classify=ticket  llm=ticket        match
 6. search-indexer  rate=  0.30%  classify=ignore  llm=ignore        match
 7. payments-worker rate=  0.01%  classify=ignore  llm=ignore        match
 8. search-indexer  rate=  0.99%  classify=ignore  llm=ignore        match
 9. unknown-svc     rate= 71.50%  classify=ticket  llm=ticket        match
10. shadow-billing  rate=  0.50%  classify=ticket  llm=ticket        match

10/10 entradas: LLM concordou com classify()
```

10/10 nas duas execuções — mas isso não é uma propriedade mágica do
modelo, é uma consequência direta de como `classifierInstruction`
(`exercicio-4-llm-router/main.go`) foi escrita: ela entrega ao modelo os
**mesmos dois limiares numéricos** (`>= 20` → page, `>= 1` → ticket) que
`classify()` usa, mais a mesma lista de `knownServices`. Ou seja, o
experimento como está mede se o modelo consegue *seguir uma regra
determinística explícita* — o que ele faz bem — não se ele consegue
*replicar o julgamento* de `classify()` a partir de uma descrição vaga
("classifique a urgência deste alerta"). Uma variação interessante para
tentar por conta própria: reescrever `classifierInstruction` removendo os
números exatos (deixando só "urgente"/"moderado"/"cosmético", por
exemplo) e rodar de novo — é aí que a taxa de concordância deixa de ser
10/10.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/08-routing/...
```
```
(sem output — build limpo)
```
