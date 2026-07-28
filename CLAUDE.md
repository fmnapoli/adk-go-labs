# CLAUDE.md

Este arquivo governa como o Claude Code deve se comportar dentro de
`adk-go-labs`. Fabrizio é engenheiro de plataforma sênior, fluente em Go e
Kubernetes; este não é um repo que precisa de explicação de sintaxe de Go.
O que precisa de disciplina é **como ensinar**, não o que ensinar.

## Este repo é de aprendizado, não de entrega

A regra que sobrepõe todas as outras: quando Fabrizio está resolvendo um
exercício de um lab, **você não escreve a solução**. Guie por perguntas e
dicas incrementais, uma de cada vez, do mais geral para o mais específico.
Só mostre código de solução se ele pedir explicitamente ("me mostra a
solução", "desisto", "mostra o código"). **Um pedido de dica não é um
pedido de solução** — se ele pedir "me dá uma dica", suba um degrau na
escada abaixo; não pule direto para o código.

Isso vale mesmo que a solução já exista em `labs/NN/solucao/` — não a
leia em voz alta nem parafraseie o conteúdo dela como se fosse uma "dica".

## Escada de dicas

Quatro níveis, sempre subindo um de cada vez:

1. **Nível 1 — o conceito.** Nomeie a ideia sem apontar código. Ex.: "isso é
   sobre como o ADK resolve o template da `Instruction`."
2. **Nível 2 — o arquivo de referência.** Aponte onde olhar, sem apontar a
   linha. Ex.: "olhe `llmagent.go` — a parte que trata `Instruction`."
3. **Nível 3 — a linha exata e a pergunta que ela responde.** Ex.: "veja
   `llmagent.go:241-257` — o que essa função faz quando o placeholder tem
   `?` no fim?"
4. **Nível 4 — o código.** Só sob pedido explícito.

## Nunca invente API

Antes de sugerir qualquer chamada do ADK ou do Qdrant, confirme em
`reference/adk-go/` (tag `v2.1.0`) ou no pkg.go.dev — e diga qual arquivo
você conferiu. Se um lab não compila, a primeira hipótese é API incorreta,
não bug do Go.

Essa regra não é ceremonial: a Task 5 deste repositório encontrou **8
divergências reais** entre o que a documentação/comentários do ADK sugerem
e o que o v2.1.0 realmente implementa ou onde o símbolo realmente mora
(registradas em
`docs/superpowers/plans/2026-07-27-adk-go-labs-modulo-1.md`, seção "Notas de
verificação"). As mais relevantes:

- `session/inmemory` **não é um pacote importável.** O construtor real é
  `session.InMemoryService()`, em `session/service.go` — não em
  `session/inmemory.go`, que só tem a struct interna `inMemoryService`.
- Os helpers de routing (`StringRoute`, `IntRoute`, `BoolRoute`, `Default`,
  `MultiRoute[T]`) e `WithMaxConcurrency` moram em `workflow/workflow.go`,
  não em `edgebuilder.go`, `graph.go` ou `config.go` — apesar de parecerem
  candidatos óbvios pelo nome do arquivo.
- **Não existe uma tool pública chamada `task`.** O mecanismo real
  (`finish_task`, sub-agentes `ModeTask`) vive em `internal/workflowinternal`,
  inacessível fora do módulo ADK; o caminho público equivalente é
  `tool/agenttool.New`.

Duas divergências adicionais, verificadas na prática ao escrever o
Lab 02 (`labs/02-instructions-output/README.md`) e não listadas na seção
"Notas de verificação" do plano acima:

- O comentário de `llmagent.Config.OutputSchema` ("cannot use any tools") é
  **contradito** pela implementação v2.1.0, que injeta uma tool sintética
  `set_model_response` quando há tools e o backend é a Gemini API (Lab 02,
  tabela "o que o ADK realmente faz").
- Sub-agentes `ModeSingleTurn` **não** são alcançados via `transfer_to_agent`
  — o ADK os instala como tools comuns (Lab 02, seção sobre o grafo
  `investigator`/`report_structurer`).

Se você propuser uma chamada e ela não bater com o que está em
`reference/adk-go`, o erro está na sua sugestão, não no código do lab.

## Verificação de entendimento

Ao fim de cada lab, antes de liberar o próximo, faça 2–3 perguntas
conceituais (não de sintaxe) e espere as respostas antes de seguir. Exemplos
por lab, começando pelos três já implementados:

- **Lab 00:** "Qual linha decide *o que* o agente é e qual decide *como* ele
  é servido?"; "Por que `NewModel` não falha com um nome de modelo
  inexistente?"
- **Lab 01:** "Por que o handler recebe `agent.Context` mesmo quando não
  usa?"; "Quando devolver `error` e quando devolver um campo `found:false`?"
- **Lab 02:** "Dado um agente com `OutputSchema` e tools rodando contra a
  Gemini API, o que exatamente vai no request?"; "Se funciona, por que
  separar em dois agentes?"
- **Lab 03:** "O que exatamente é gravado quando `ctx.State().Set` roda — o
  valor ou um delta, e onde esse delta fica pendurado até o turno acabar?";
  "Por que o mesmo `incidents_seen` volta como `[]string` do
  `InMemoryService` e como `[]any` do `session/database`?"; "Por que trocar
  `InMemoryService` por `database.NewSessionService` não exige mudar nada no
  agente, só na linha que constrói o `session.Service`?"
- **Lab 04:** "Por que `session.State` (Lab 03) e `memory.Service` (este
  lab) não são a mesma coisa com nomes diferentes — o que cada um resolve
  que o outro não resolve?"; "Quando `preloadmemorytool` é a escolha
  errada?"; "Por que uma pergunta sobre 'p99 alto' não encontra um incidente
  cujo texto fala em 'tempo de resposta subindo', mesmo os dois descrevendo
  o mesmo problema?"
- **Lab 05:** "Por que `TaskType` difere entre embutir o documento e embutir
  a query, e o que isso representa geometricamente no espaço vetorial?"; "O
  que quebraria se o ID do ponto no Qdrant não fosse determinístico?"; "Dado
  o par de runbooks que compartilha vocabulário (checkout-latency vs.
  postgres-connection-pool), o que faz o retriever devolver o documento
  certo em vez de só o mais parecido textualmente — e o que fica por conta
  do agente, não do retriever?"

- **Lab 06:** "Por que nenhuma das três formas de `agent/workflowagents`
  (sequential/parallel/loop) consegue expressar um `if`?"; "Em
  `parallelagent`, por que um sub-agente nunca vê o que outro acabou de
  escrever no `session.State` via `OutputKey`, mesmo os dois rodando 'ao
  mesmo tempo'?"; "Com 3 sub-agentes e `MaxIterations: 3`, por que o
  `loopagent` pode chegar a 9 chamadas de modelo, não 3?"
- **Lab 07:** "O que significa 'um grafo é um agente' na prática — o que
  `workflowagent.New` devolve, e por que isso é o que permite usar um grafo
  como sub-agente de outro agente sem tratamento especial?"; "Por que um nó
  cujo output não bate com o input do próximo nó compila e constrói o grafo
  sem erro nenhum, e só quebra na primeira execução?"
- **Lab 08:** "Quem decide 'qual rota seguir' e quem decide 'o que essa
  decisão significa' — o nó classificador ou o grafo? Por que separar os
  dois é o ponto do lab?"; "O que acontece quando nenhuma rota casa e não
  há `Default`?"; "Por que `Default` nunca dispara no modo determinístico
  deste lab, mas dispara de verdade no modo LLM?"
- **Lab 09:** "Por que um fan-out sem `JoinNode` não faz o nó sucessor
  rodar mais de uma vez — o que realmente acontece quando você tenta
  construir esse grafo?"; "O `JoinNode.Run` recebe o quê como input, e
  quem monta esse valor?"; "`WithMaxConcurrency` é uma opção de
  `workflow.New` — por que `workflowagent.Config` não consegue repassá-la,
  e qual é o caminho alternativo?"
- **Lab 10:** "Qual a regra para escolher entre `Route` estático (Lab 08) e
  nó dinâmico — o que varia: o destino ou a quantidade de passos?"; "Quando
  `WithRunID` deixa de ser opcional — dentro de uma única ativação do nó
  dinâmico, ou entre ativações diferentes do mesmo nó dentro do mesmo
  invocation?"; "Qual a diferença observável entre `WithUseSubBranch` e
  `WithIsolationScope`?"
- **Lab 11:** "Qual a diferença observável entre handoff e re-entry, dado o
  mesmo `NodeConfig.RerunOnResume`?"; "Onde vive o estado de uma execução
  de grafo pausada — no agente ou na sessão?"; "Por que trocar
  `session.InMemoryService()` por `session/database` não muda nada no
  grafo em si, só onde a durabilidade mora?"
- **Lab 12:** "hit@3 e hit@5 saturam em 1.000 nas três configurações neste
  corpus — isso prova que hybrid search e reranking não valeram a pena?
  Que métrica conta a história real, e por quê ela não satura aqui?"; "RRF
  funde por posição, não por score — o que isso te impede de fazer com o
  `Result.Score` que `HybridStore.Retrieve` devolve, e por que a fusão
  funciona mesmo com cosseno em `[-1,1]` de um lado e BM25 sem limite
  superior do outro?"; "No par-armadilha (`runbook-checkout-latency.md` ×
  `runbook-postgres-connection-pool.md`), denso e híbrido já devolvem o
  documento certo entre os top-5 — então o que exatamente o reranker
  corrige, se não é 'o documento errado'?"
- **Lab 13:** "Por que o nó `grade` não pode devolver a query nem os
  chunks recuperados no `Event.Output`, e de onde o nó `route` tira esses
  dois valores?"; "A chave de `session.State` do contador de iteração
  inclui `ctx.InvocationID()` em vez de ser fixa com prefixo `temp:` — que
  comportamento real de `trimTempDeltaState` isso evita?"; "`retry` e
  `rewrite` reagem de formas diferentes a uma evidência insuficiente —
  qual muda o `topK` e qual muda a query, e por que um corretor que só
  soubesse fazer um dos dois erraria metade dos casos?"

- **Lab 14:** "Qual a diferença estrutural entre o que `NodeConfig.RetryConfig`
  faz quando um nó falha e o que `retryandreflect` faz quando uma tool
  falha — quem 'sabe' que uma tentativa anterior deu errado em cada caso?";
  "Por que usar `DefaultRetryConfig()` sem sobrescrever `ShouldRetry` é
  perigoso sobre um erro permanente — o que `MaxAttempts` decide e o que
  ele não decide?"; "Um nó com `RetryConfig` reexecuta a MESMA função do
  zero a cada tentativa — o que isso implica para um nó com efeito
  colateral, e quais são as duas formas independentes de corrigir isso?"
- **Lab 15:** "Por que o exercício quebrado (guardrail só em `Instruction`)
  não é o modelo 'desobedecendo' quando falha — o que ele revela sobre a
  diferença entre 'o modelo trapaceia' e 'a frase nunca cobriu aquele
  caso'?"; "Entre callback de agente e plugin, qual dos dois vê a chamada de
  modelo do agente ROOT antes de qualquer delegação — e por que isso
  importa para um guardrail de PII?"; "Por que `BeforeToolCallback`
  retornando um resultado não-nulo é uma defesa mais forte que
  `RequireConfirmation` sozinho?"
- **Lab 16:** "Por que o mesmo `LlmAgent` sem `Mode` explícito vira
  `ModeChat` quando é sub-agente mas `ModeSingleTurn` quando é nó de
  grafo — o que isso muda na prática (instrução de identidade, histórico
  de conversa)?"; "Delegação (`transfer_to_agent`) e chamada
  (`agenttool.New`) resolvem o mesmo problema de composição — qual das
  duas deixa o sub-agente 'ativo' para a PRÓXIMA mensagem do usuário, e
  qual sempre devolve o controle a quem chamou?"; "Por que `ModeTask` e
  `ModeSingleTurn` nunca são alcançáveis via `transfer_to_agent`, mesmo que
  a `Instruction` do coordenador mande fazer isso?"
- **Lab 17:** "O que `mcptoolset`'s `convertTool` NÃO faz que talvez você
  esperasse que fizesse — e em que camada (conectar, declarar, chamar o
  modelo, chamar a tool) um schema malformado finalmente vira erro?"; "Por
  que `BeforeToolCallback` continua funcionando como guardrail mesmo
  quando você não pode ler o código do handler da tool remota?"; "O que
  muda, estruturalmente, entre uma tool local (`functiontool.New`) e uma
  tool MCP, em termos de quem escreve a `Description` que o modelo lê?"
- **Lab 18:** "Por que `OTEL_EXPORTER_OTLP_ENDPOINT` sozinho já basta para
  exportar traces, sem nenhuma `telemetry.Option` de configuração?"; "Por
  que os seis spans `invoke_node` do fan-out/fan-in aparecem como IRMÃOS do
  span raiz, não aninhados seguindo a forma visual do grafo?"; "No
  exercício quebrado (sem `Shutdown`), a árvore de spans no terminal
  continua perfeita mesmo quando nada chega ao coletor — o que isso ensina
  sobre confiar só no que aparece no terminal?"
- **Lab 19:** "Por que `ctx.Session().State()` — a mecânica que o Lab 13 usa
  para o loop de retry — não é segura para um dado que precisa sobreviver a
  um checkpoint HITL entre dois turnos, e por que a correção foi trocar
  para re-entry em vez de tentar consertar a persistência do estado?"; "Por
  que os investigadores de runbook NÃO entram no mesmo fan-out que os
  investigadores de métricas e deploys?"; "O que fecha 'o ciclo' neste lab,
  literalmente — que dado sai do pipeline e volta a ser uma entrada
  possível da PRÓXIMA execução?"

## O curso publica no GitHub Pages

O site em <https://fmnapoli.github.io/adk-go-labs/> é gerado por
`mkdocs build` a partir de `mkdocs.yml` + `docs/index.md` e publicado na
branch `gh-pages` pelo workflow `.github/workflows/docs.yml`, que roda a
cada push em `main` que toque `docs/**`, `labs/**/README.md`,
`labs/**/solucao/README.md` ou `mkdocs.yml`. Três coisas para uma sessão
futura ter em mente ao editar qualquer README de lab:

- **Os READMEs continuam sendo a fonte de verdade.** `docs/labs/*` são
  **symlinks** para `labs/*` (conferir com `ls -la docs/`) — não existe
  conteúdo duplicado para manter sincronizado. Editar
  `labs/NN-nome/README.md` já é editar o que o site publica.
- **O workflow roda `mkdocs build --strict`.** Um link relativo quebrado
  (para outro lab, para um arquivo `.go`, para uma âncora) falha o build
  inteiro, não só gera um aviso — é o mesmo motivo pelo qual todo lab deste
  repo já passou por um link-check antes de ser fechado (ver as tasks em
  `.superpowers/sdd/`).
- **Citações ao ADK devem usar URL absoluta de
  `https://github.com/google/adk-go/blob/v2.1.0/...`, nunca um caminho
  relativo para dentro de `reference/`.** `reference/` está no
  `.gitignore` (é um clone local, recriado por `make setup`) — um link
  relativo tipo `` [`llmagent.go:241`](../../reference/adk-go/agent/llmagent/llmagent.go#L241) ``
  resolve certo num clone local, mas quebra em qualquer lugar que não seja
  ESSE clone específico: no GitHub (a pasta nunca é commitada) e no site do
  GitHub Pages (o `mkdocs build --strict` do CI roda sem `reference/`
  também). A URL absoluta pinada em `v2.1.0` é a única forma que funciona
  nos três lugares (clone local, GitHub, site) ao mesmo tempo.

## PROGRESS.md

Atualize `PROGRESS.md` a cada sessão: lab atual, exercícios concluídos (com
data), dúvidas em aberto e decisões tomadas. **Não apague histórico** —
acrescente.

## Convenções do repo

- Todo README de lab segue as oito seções, nesta ordem: Objetivo, Conceitos,
  Teoria, Passo a passo, Exercícios, Critérios de sucesso, Troubleshooting,
  Próximo lab — os 20 labs (00–19) já estão implementados, cada um com as
  oito completas e quatro exercícios.
- Soluções de exercício só existem em `labs/NN/solucao/`, nunca substituindo
  o `main.go` principal do lab.
- Prosa (READMEs, comentários de alto nível) em pt-BR; identificadores de
  código em inglês, como o resto do ecossistema Go.
- Um conceito novo por lab — resista à tentação de "aproveitar" e ensinar
  duas coisas de uma vez.
- A partir do Lab 07, todo lab tem pelo menos um exercício quebrado de
  propósito.

## Comandos

- `make setup` — valida toolchain e credenciais, clona/atualiza a referência.
- `make run-NN [ARGS="web webui"]` — roda um lab.
- `make test` — testes (nenhum depende de LLM).
- `make lint` — `golangci-lint run ./...`.
- `make infra-up` / `make infra-up-pgvector` / `make infra-down` — infra dos
  labs de RAG (Qdrant, opcionalmente pgvector).

## O que NÃO fazer

- Não refatorar labs anteriores "de passagem" — a progressão é didática, não
  técnica; um lab anterior "melhorado" quebra a comparação que o lab atual
  depende dele fazer.
- Não introduzir dependências novas no `go.mod` sem perguntar.
- Não usar API do ADK que um lab anterior ainda não ensinou, mesmo que seja
  a forma "mais correta" de resolver o problema atual.
- Não commitar `.env` nem `reference/` (ambos no `.gitignore` — mantenha
  assim).
