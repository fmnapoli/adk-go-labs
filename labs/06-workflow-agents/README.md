# Lab 06 — Workflow agents clássicos

## Objetivo

Conhecer `agent/workflowagents` — `sequentialagent`, `parallelagent` e
`loopagent` — como a orquestração pré-2.0 do ADK: composição fixa de
sub-agentes, decidida em código, sem grafo. É deliberadamente mais simples
(e mais limitada) do que o que vem no Módulo 4: não há routing condicional,
não há fan-out dinâmico, não há dynamic nodes. `loopagent` só sai do loop
quando um sub-agente chama `exitlooptool`, o que já antecipa o vocabulário
de controle de fluxo (rotas, condições de parada) que os grafos do Módulo 4
generalizam. Este lab é a ponte conceitual: dá para fazer bastante coisa
sem grafo, mas dá para ver exatamente onde essa abordagem começa a doer —
e o exercício final (4) pede para você tentar expressar um `if` com essas
três formas e escrever, com suas próprias palavras, por que não dá.

## Conceitos

| Símbolo | Onde |
|---|---|
| `sequentialagent.New(cfg Config)` | [`agent/workflowagents/sequentialagent/agent.go:46`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/sequentialagent/agent.go#L46) |
| `sequentialagent.Config` | [`agent/workflowagents/sequentialagent/agent.go:71`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/sequentialagent/agent.go#L71) |
| `parallelagent.New(cfg Config)` | [`agent/workflowagents/parallelagent/agent.go:45`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/parallelagent/agent.go#L45) |
| sub-agente do parallel roda em goroutine própria, branch própria | [`agent/workflowagents/parallelagent/agent.go:82-88`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/parallelagent/agent.go#L82-L88) |
| `loopagent.New(cfg Config)` | [`agent/workflowagents/loopagent/agent.go:45`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/loopagent/agent.go#L45) |
| `loopagent.Config.MaxIterations` (0 = sem teto) | [`agent/workflowagents/loopagent/agent.go:29-34`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/loopagent/agent.go#L29-L34) |
| `loopAgent.Run` — o `for {}` que decide quando parar | [`agent/workflowagents/loopagent/agent.go:75-105`](https://github.com/google/adk-go/blob/v2.1.0/agent/workflowagents/loopagent/agent.go#L75-L105) |
| `agent.Config` (embutido em todo `workflowagents.Config.AgentConfig`) | [`agent/agent.go:77`](https://github.com/google/adk-go/blob/v2.1.0/agent/agent.go#L77) |
| `exitlooptool.New()` | [`tool/exitlooptool/tool.go:33`](https://github.com/google/adk-go/blob/v2.1.0/tool/exitlooptool/tool.go#L33) |
| `exitLoop` — o que a tool faz de verdade (`Actions().Escalate = true`) | [`tool/exitlooptool/tool.go:26-28`](https://github.com/google/adk-go/blob/v2.1.0/tool/exitlooptool/tool.go#L26-L28) |
| `llmagent.Config.OutputKey` | [`agent/llmagent/llmagent.go:334`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L334) |
| onde `OutputKey` grava no `session.State` | [`agent/llmagent/llmagent.go:541`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L541) |
| `{chave?}` ausente na Instruction resolve para `""`, não erro | [`internal/llminternal/instruction_processor.go:150-155`](https://github.com/google/adk-go/blob/v2.1.0/internal/llminternal/instruction_processor.go#L150-L155) |
| `CheckResult` / `runPreflightChecks` / `summarize` (fixture **deste lab**, não do ADK) | [`checks.go:11`](checks.go#L11), [`checks.go:68`](checks.go#L68), [`checks.go:128`](checks.go#L128) |
| `check_deploy_readiness` (tool que expõe o fixture a `risk_assessor`) | [`main.go:92`](main.go#L92) |

- As três variantes têm a mesma forma de construtor — `New(cfg Config)
  (agent.Agent, error)` — e cada uma devolve um `agent.Agent` comum, plugável
  como sub-agente de qualquer outro agente. Só `agent.Config.Name` é
  obrigatório (não-vazio, único na árvore); tudo o mais em `agent.Config`
  (`Description`, `SubAgents`, callbacks) é opcional.
- `loopagent` não tem uma condição de parada declarativa: o loop roda até um
  sub-agente chamar a tool de `exitlooptool.New()`, que sinaliza o fim via
  `ctx.Actions().Escalate = true` (mesmo mecanismo interno usado por
  `transfer_to_agent`), **ou** até `MaxIterations` passagens completas pela
  lista de sub-agentes, o que vier primeiro.
- Note o nome do pacote: `agent/workflowagents` (plural) aqui é distinto de
  `agent/workflowagent` (singular), que aparece no Módulo 4 para envelopar um
  grafo como agente — pacotes com propósitos diferentes apesar do nome
  parecido.

## Teoria

### A topologia é implícita, não declarada

Nos Labs 07+ (Módulo 4), um grafo declara nós e arestas — inclusive arestas
condicionais. Aqui, a "topologia" é só qual construtor você escolheu:

```mermaid
flowchart TD
    subgraph seq["sequentialagent — cada um vê o anterior"]
        direction LR
        S1["risk_assessor<br/>OutputKey: risk_assessment"] --> S2["rollout_planner<br/>lê {risk_assessment?}<br/>OutputKey: rollout_plan"] --> S3["comms_drafter<br/>lê {risk_assessment?} {rollout_plan?}"]
    end

    subgraph par["parallelagent — nenhum vê o outro"]
        direction TB
        P0["mesma entrada do usuário"] --> P1["risk_assessor"]
        P0 --> P2["rollout_planner<br/>lê {risk_assessment?} = vazio"]
        P0 --> P3["comms_drafter<br/>lê {risk_assessment?} {rollout_plan?} = vazios"]
    end

    subgraph loop["loopagent — repete a lista inteira"]
        direction LR
        L1["risk_assessor"] --> L2["rollout_planner"] --> L3["comms_drafter<br/>+ exit_loop tool"]
        L3 -- "não aprovou<br/>(sem Escalate)" --> L1
        L3 -- "aprovou (Escalate=true)<br/>OU passagem nº MaxIterations" --> LEND(["fim"])
    end
```

Repare no que **não** existe em nenhuma das três caixas acima: uma aresta
rotulada "se o deploy estiver bloqueado, vá para X; senão, vá para Y".
`sequentialagent` sempre roda os três, na mesma ordem, sempre. `parallelagent`
sempre roda os três, ao mesmo tempo, sempre. `loopagent` sempre roda a lista
inteira, do início, a cada passagem — não existe "pule o risk_assessor na
segunda vez porque já sei o risco". A única forma de aproximar um `if` com
estas três primitivas é aninhar um `llmagent` "roteador" que decide, por
prosa e `transfer_to_agent`, qual sub-árvore chamar — o que o Lab 02 já
mostra sendo frágil (depende do modelo interpretar a instrução certo) e que
os grafos do Lab 07+ substituem por uma aresta condicional **de verdade**,
avaliada em código Go, não em linguagem natural. Ver Exercício 4.

### `OutputKey` é a única forma de um agente "ver" o anterior

`OutputKey` (`llmagent.go:334`) grava o texto final de um turno em
`session.State[chave]` (`llmagent.go:541`) como um `StateDelta` no evento —
a mesma mecânica de state do Lab 03: não é uma variável mutável, é a soma
dos deltas dos eventos já acontecidos, na ordem em que aconteceram. A
Instruction do próximo agente lê essa chave por template: `{risk_assessment?}`.
O `?` é obrigatório aqui pelo mesmo motivo do Lab 02/03 — sem ele, o agente
falha com `state key does not exist` se a chave ainda não existe; com ele,
uma chave ausente resolve para `""` silenciosamente
(`instruction_processor.go:150-155`).

No `sequentialagent`, isso funciona porque a ordem é **garantida**:
`risk_assessor` termina, grava `risk_assessment`, *depois*
`rollout_planner` começa e lê essa chave já preenchida.

### Por que o `parallelagent` não vê nada

`parallelagent.run` (`agent.go:82-88`) lança uma goroutine por sub-agente,
**todas antes de qualquer uma delas terminar** — cada goroutine monta seu
próprio `InvocationContext` (com uma branch de sessão própria) e chama
`subAgent.Run(subCtx)` imediatamente. Não existe uma barreira esperando
`risk_assessor` terminar antes de `rollout_planner` montar sua Instruction:
os três leem o `session.State` (para resolver `{risk_assessment?}` etc.) no
mesmo instante em que começam, e nesse instante nenhum dos três ainda
escreveu nada. `rollout_planner` e `comms_drafter`, no modo `parallel` deste
lab, sempre veem `{risk_assessment?}` (e `{rollout_plan?}`) como string
vazia — não por azar de escalonamento, mas porque a arquitetura do
`parallelagent` não dá NENHUMA garantia de ordem entre sub-agentes que rodam
concorrentemente sobre a mesma sessão. É o motivo de a tool
`check_deploy_readiness` estar **só** no `risk_assessor`, e não nos três:
dar a mesma tool a todos disfarçaria essa limitação — cada um investigaria
por conta própria e o resultado pareceria coordenado, quando na verdade
seria trabalho redundante. Com a tool num só, a incapacidade de os outros
dois enxergarem o resultado dele fica visível. Ver Exercício 2 para
reproduzir isso e confirmar contra a saída real.

### `loopagent`: duas saídas independentes, e o que acontece quando nenhuma dispara

`loopAgent.Run` (`agent.go:75-105`) é dois mecanismos empilhados, não um:

1. **`Actions.Escalate`** — checado logo depois de **cada evento** de
   **cada** sub-agente (`agent.go:88`), não só no fim de uma passagem. A
   única forma de um evento carregar `Escalate=true` é uma tool chamar
   `ctx.Actions().Escalate = true` — é literalmente tudo que
   `exitlooptool.exitLoop` faz (`tool.go:26-28`), junto com
   `SkipSummarization = true` (que evita um turno extra de "resumo" depois
   da chamada da tool — na prática, quando o modelo chama `exit_loop`
   diretamente, sem texto antes, você não vê nenhum texto novo impresso
   naquela passagem; ver Passo a passo).
2. **`MaxIterations`** — conta **passagens completas pela lista inteira de
   sub-agentes** (`agent.go:97-100`), não chamadas de LLM individuais. Com 3
   sub-agentes e `MaxIterations: 3` (o valor deste lab), o corpo do loop
   pode chamar o modelo até 9 vezes antes de parar por teto.

Por que este lab põe **os três** agentes no corpo do loop, e não só um
crítico? Porque é o arranjo que torna o item 2 visível. Com um agente só, os
dois mecanismos ficam indistinguíveis — "3 iterações" e "3 chamadas de
modelo" viram a mesma coisa, e você não descobre que `MaxIterations` conta
passagens. Com três, o teto de 3 vira até 9 chamadas, e a diferença aparece
sozinha na saída. O custo é que o loop refaz trabalho que já estava pronto;
o Exercício 3 explora justamente isso.

Se nenhuma tool com `Escalate=true` existir em nenhum sub-agente **e**
`MaxIterations == 0` (o zero value — "se não seta, roda pra sempre" é
literal, não default-safe), o `for {}` de `agent.go:79` não tem nenhuma
condição de parada alcançável: cada passagem individual termina normalmente
(o sub-agente responde), mas o loop em volta dela nunca decide parar. Isso
não é um bug — é a consequência direta e documentada
(`loopagent/agent.go:29-34`) de omitir as duas saídas ao mesmo tempo. O
Exercício 3, com solução em
[`solucao/exercicio-3-loop/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/06-workflow-agents/solucao/exercicio-3-loop), reproduz
exatamente isso e mostra a saída real: 17 respostas do modelo em 25s, sem
nenhuma delas parar o processo sozinha.

### O limite que o Lab 07 resolve

As três formas aqui são *fixas em tempo de construção*: você escolhe
`sequentialagent`, `parallelagent` ou `loopagent` ao escrever `main.go`, e
essa escolha não muda com o conteúdo da conversa. Não existe "rode
`rollout_planner` só se `risk_assessor` disse CLEARED, senão pare aqui e
avise" — a mais perto que se chega é `rollout_planner` receber um
`risk_assessment` que diz BLOCKED e reagir em **prosa**, o que só funciona
porque a `Instruction` deste lab pede explicitamente esse comportamento
(veja o `"DO NOT DEPLOY YET"` na Instruction de `rollout_planner`,
`main.go:131`) — é o modelo decidindo obedecer, não o framework decidindo
não chamar o agente. O Lab 07 introduz um grafo de verdade: nós e arestas
declarados em código Go, com arestas condicionais avaliadas por uma função
sua (não pelo LLM), que é exatamente o `if` que este lab prova, no
Exercício 4, não existir aqui.

## Passo a passo

Este lab não tem "ingest" nem infraestrutura — é só `go run` com um
`ADK_LAB_WORKFLOW` diferente.

1. **Rodar os testes puros (sem LLM).**

   ```bash
   go test ./labs/06-workflow-agents/ -v
   ```

   `runPreflightChecks`/`summarize` são funções puras sobre o fixture
   `deployFleet` (`checks.go`) — mesmos 4 serviços do `serviceFleet` do Lab
   01 (`checkout-api`, `payments-worker`, `search-indexer`, `auth-gateway`),
   com os mesmos valores de `Status`/`Region`/`ErrorRatePct`, e consistente
   com o corpus do Lab 05: `checkout-api` falha `recent_deploy_incident`
   porque `postmortem-2026-05-checkout-deploy.md` documenta um SEV1 causado
   por deploy; `auth-gateway` está em `outage` mas seu postmortem
   (`postmortem-2026-03-auth-outage.md`, cache de JWKS) não foi causado por
   deploy, então passa nesse check específico.

2. **Modo `sequential` (default) — o caminho feliz do encadeamento.**

   ```bash
   echo "vamos fazer deploy do checkout-api" | make run-06
   ```

   Rodado de verdade: `risk_assessor` chamou `check_deploy_readiness`,
   reportou 1 aprovado / 2 falhos / **BLOQUEADO**; `rollout_planner`, lendo
   `{risk_assessment?}` já preenchido, abriu a resposta com **"DO NOT DEPLOY
   YET"** e nomeou os dois checks bloqueantes, em vez de um plano de rollout
   normal; `comms_drafter`, lendo os dois anteriores, escreveu um comunicado
   também dizendo BLOQUEADO e "não há um plano de rollback ativo... porque
   o deploy está bloqueado". As três respostas concordam porque cada uma
   literalmente leu a anterior.

3. **Modo `parallel` — a mesma pergunta, isolada três vezes.**

   ```bash
   ADK_LAB_WORKFLOW=parallel sh -c 'echo "vamos fazer deploy do checkout-api" | make run-06'
   ```

   Rodado de verdade (ordem de chegada real, não determinística):
   `rollout_planner` respondeu primeiro — **"Não tenho uma avaliação de
   risco... não posso planejar o rollout de forma responsável sem esses
   dados"**; `comms_drafter` em seguida — **"Não foi possível gerar a
   mensagem... estão faltando o Risk Assessment e o Rollout Plan"**; só
   então `risk_assessor` terminou de investigar e reportou BLOQUEADO — tarde
   demais para os outros dois, que já haviam respondido. Ver Exercício 2.

4. **Modo `loop` — dois cenários reais, dois desfechos diferentes.**

   Com um serviço bloqueado (`checkout-api`):

   ```bash
   ADK_LAB_WORKFLOW=loop sh -c 'echo "vamos fazer deploy do checkout-api" | make run-06'
   ```

   Rodado de verdade: **3 passagens completas** (o teto de `MaxIterations`
   deste lab). Em nenhuma das três `comms_drafter` chamou `exit_loop` — o
   texto da 3ª passagem diz explicitamente *"não chamarei a função
   exit_loop"*, porque `rollout_planner`, vendo um risco BLOQUEADO, nunca
   produziu um plano com estágio de canary + comando de rollback (só o
   "DO NOT DEPLOY YET"), e a condição de aprovação exige os dois. **Saiu
   por `MaxIterations`, não por `exitlooptool`.**

   Com um serviço saudável (`search-indexer`):

   ```bash
   ADK_LAB_WORKFLOW=loop sh -c 'echo "vamos fazer deploy do search-indexer" | make run-06'
   ```

   Rodado de verdade: `risk_assessor` reportou CLEARED, `rollout_planner`
   escreveu um plano completo (canary 5%/30min → 25%/50% → 100%, com
   `kubectl rollout undo` e `helm rollback` como comandos de rollback), e
   depois disso **nenhum texto novo apareceu no console** — `comms_drafter`
   aprovou na 1ª passagem chamando `exit_loop` diretamente (sem prosa antes),
   e `SkipSummarization=true` (ver Teoria) suprimiu qualquer turno de texto
   subsequente. **Saiu por `exitlooptool`, na 1ª passagem** — o processo
   voltou ao prompt sem um "aprovado!" visível, o que é surpreendente na
   primeira vez que você vê, e é exatamente o comportamento documentado da
   tool, não um bug deste lab.

## Exercícios

1. *(fácil)* Em `main.go`, dentro do `case "", "sequential":`, troque a
   ordem de `SubAgents` no `sequentialagent.Config` para
   `[]agent.Agent{rolloutPlanner, riskAssessor, commsDrafter}` e rode de
   novo com `checkout-api`. `rollout_planner` agora roda **primeiro**, antes
   de `risk_assessment` existir — sua Instruction lê `{risk_assessment?}`
   vazio. Observe a resposta real: ela deveria dizer explicitamente que não
   tem avaliação de risco para trabalhar (a Instruction pede isso), em vez
   de inventar uma. Esse é o efeito de `OutputKey` na prática: a ordem da
   lista **é** a topologia, não uma sugestão. Reverta a ordem depois.

2. *(fácil)* Rode o modo `parallel` (Passo a passo, item 3) e leia as três
   respostas. Confirme, na resposta de `rollout_planner` e de
   `comms_drafter`, que elas dizem — em texto, não por inferência sua — que
   não têm a informação do agente anterior. Depois some `Description` de
   cada um dos três com `grep -n "Description:" main.go`: seria razoável um
   humano lendo só essas descrições esperar que os três "conversassem"
   entre si no modo `parallel`? Escreva, em uma frase, por que a resposta é
   não — a isolação está na composição (`parallelagent`), não em nada que
   as Instructions ou Descriptions dos agentes dizem.

3. *(quebrado de propósito, antecipado)* Um `loopagent` **sem**
   `MaxIterations` e **sem** `exitlooptool` em nenhum sub-agente. O que
   acontece, e por quê? Não adivinhe — rode a solução, que já embrulha isso
   num timeout de demonstração para não gastar cota de API para sempre:

   ```bash
   go run ./labs/06-workflow-agents/solucao/exercicio-3-loop
   ```

   Antes de rodar, leia o comentário de topo de
   [`solucao/exercicio-3-loop/main.go`](solucao/exercicio-3-loop/main.go) —
   ele explica exatamente qual linha de `loopagent.Run` nunca é alcançada
   neste caso, e por quê o timeout ali NÃO é parte da lição, só uma
   necessidade prática de rodar a demo. Solução comentada:
   [`solucao/README.md`](solucao/README.md).

4. *(o exercício central)* Tente expressar, só com `sequentialagent`,
   `parallelagent` e `loopagent` (sem escrever um `llmagent` roteador que
   decide por prosa), a seguinte regra: "se `risk_assessor` disser BLOCKED,
   rode só `comms_drafter` avisando do bloqueio; se disser CLEARED, rode
   `rollout_planner` e depois `comms_drafter`". Você vai esbarrar em: (a)
   `sequentialagent`/`parallelagent`/`loopagent` sempre rodam **toda** a
   `SubAgents` que você deu a eles — não existe um campo tipo `SkipIf` em
   `agent.Config` (`agent.go:77-107`, releia a lista de campos: não tem); e
   (b) `loopagent` decide "continuar ou não" só pelo binário
   `Escalate`/não-`Escalate` de uma tool, não por qual branch tomar em
   seguida — não dá para usar o mesmo mecanismo para escolher **entre**
   `rollout_planner` e "pular direto pro aviso". Escreva, com suas próprias
   palavras (2-3 frases), por que essas três primitivas não têm uma aresta
   condicional embutida — e o que teria que existir no framework para ter
   uma (dica: é exatamente o que o Lab 07 chama de nó condicional).

## Critérios de sucesso

- **(a)** `go test ./labs/06-workflow-agents/ -v` passa, sem rede e sem
  infra — `runPreflightChecks`/`summarize` são funções puras. Verificado:
  `TestRunPreflightChecks_KnownService`, `TestRunPreflightChecks_UnknownService`,
  `TestSummarize` e `TestSummarize_MatchesRunPreflightChecks` — 4 tipos de
  teste, incluindo o caso de slice vazio (`summarize(nil)` = `(0, 0,
  false)`, sem pânico).
- **(b)** Os três modos rodam de ponta a ponta contra a API real —
  `sequential` (default), `ADK_LAB_WORKFLOW=parallel` e
  `ADK_LAB_WORKFLOW=loop` — sem erro de execução. Saída real de cada um no
  Passo a passo, itens 2-4.
- **(c)** Você consegue apontar, sem ambiguidade, qual das três formas
  **não** consegue expressar um `if` — a resposta é "nenhuma das três",
  não "a `loopagent`, porque tem uma tool de saída" (a tool de saída decide
  só *quando parar*, nunca *qual caminho seguir*). Se você concluiu isso
  sem olhar a Teoria, o Exercício 4 vai confirmar formalmente.
- **(d)** No modo `loop`, você sabe dizer, para uma pergunta sobre
  `checkout-api` (bloqueado) e uma sobre `search-indexer` (saudável), qual
  dos dois mecanismos de saída disparou em cada caso — `MaxIterations` no
  primeiro, `exitlooptool` no segundo. Ambos observados de verdade neste
  README (Passo a passo, item 4).

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `unknown ADK_LAB_WORKFLOW "..."` e o processo sai com status 1 | Só `""`, `"sequential"`, `"parallel"` e `"loop"` são aceitos (`main.go`, `switch mode`) — checar erro de digitação na env var. |
| No modo `loop`, o processo volta ao prompt sem nenhum texto novo de `comms_drafter` | Comportamento esperado quando o modelo aprova chamando `exit_loop` diretamente, sem prosa antes: `SkipSummarization=true` (`exitlooptool/tool.go:28`) suprime o turno de resumo que viria depois da tool call. Não é um bug — é o mesmo caso do Passo a passo, item 4, com `search-indexer`. |
| No modo `loop`, 3 passagens completas e nunca sai por `exit_loop` | Esperado quando `risk_assessor` reporta BLOCKED: `rollout_planner`, seguindo sua própria Instruction, nunca escreve um plano com canary+rollback quando o risco está bloqueado (escreve "DO NOT DEPLOY YET" em vez disso) — e a condição de aprovação de `comms_drafter` exige exatamente canary+rollback. Sai por `MaxIterations`. Ver Passo a passo, item 4. |
| No modo `parallel`, `rollout_planner`/`comms_drafter` dizem explicitamente que não têm a informação de que precisam | Não é um erro — é o ponto do Exercício 2. Isolação entre sub-agentes concorrentes é uma propriedade do `parallelagent` (goroutines lançadas antes de qualquer uma terminar), não algo que este lab tenta esconder. |
| `go run ./labs/06-workflow-agents/solucao/exercicio-3-loop` "trava" | Não trava — está rodando de verdade um `loopagent` sem teto, chamando o modelo repetidamente. Ele mesmo se encerra em ~25s (o `demoTimeout` da demo, não do ADK). Ctrl+C encerra antes, se preferir. |
| `API_KEY_INVALID` mesmo com `.env` correto | O ambiente do shell sombreia o `.env` — `labkit.LoadEnv` só define uma variável que ainda não existe no processo. `make run-06` não sofre disso (`set -a && . ./.env`); um `go run` direto sim. Use `env -u GOOGLE_API_KEY -u GEMINI_API_KEY go run ./labs/06-workflow-agents`. Mesmo aviso do Lab 05. |

## Próximo lab

[Lab 07 — Graph workflow básico](../07-graph-basico/README.md)
