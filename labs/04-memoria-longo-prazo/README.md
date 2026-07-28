# Lab 04 — Memória de longo prazo

## Objetivo

Separar sessão (Lab 03: memória curta, morre com a conversa) de memória
(memória longa, atravessa conversas e processos). Semear um histórico de
incidentes já resolvidos como memória via `AddSessionToMemory`, e contrastar
as duas tools que a leem: `loadmemorytool`, que o modelo decide chamar, contra
`preloadmemorytool`, que busca sempre, antes de o modelo ver o turno. O lab
termina provando, com uma query real, que essa busca é por palavra — não
semântica — e que isso tem uma consequência concreta: perguntas
parafraseadas não encontram um incidente que claramente deveriam encontrar.

## Conceitos

| Símbolo | Onde |
|---|---|
| `memory.Service` (interface) | [`memory/service.go:31`](https://github.com/google/adk-go/blob/v2.1.0/memory/service.go#L31) |
| `memory.InMemoryService` | [`memory/inmemory.go:30`](https://github.com/google/adk-go/blob/v2.1.0/memory/inmemory.go#L30) |
| `inMemoryService.AddSessionToMemory` | [`memory/inmemory.go:59`](https://github.com/google/adk-go/blob/v2.1.0/memory/inmemory.go#L59) |
| `inMemoryService.SearchMemory` | [`memory/inmemory.go:109`](https://github.com/google/adk-go/blob/v2.1.0/memory/inmemory.go#L109) |
| `checkMapsIntersect` | [`memory/inmemory.go:143`](https://github.com/google/adk-go/blob/v2.1.0/memory/inmemory.go#L143) |
| `extractWords` | [`memory/inmemory.go:162`](https://github.com/google/adk-go/blob/v2.1.0/memory/inmemory.go#L162) |
| `loadmemorytool.New` | [`tool/loadmemorytool/tool.go:42`](https://github.com/google/adk-go/blob/v2.1.0/tool/loadmemorytool/tool.go#L42) |
| `preloadmemorytool.New` | [`tool/preloadmemorytool/tool.go:50`](https://github.com/google/adk-go/blob/v2.1.0/tool/preloadmemorytool/tool.go#L50) |
| `launcher.Config.MemoryService` | [`cmd/launcher/launcher.go:61`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/launcher.go#L61) |
| `session.NewEvent` | [`session/session.go:226`](https://github.com/google/adk-go/blob/v2.1.0/session/session.go#L226) |
| console launcher fixa `appName`/`userID` | [`cmd/launcher/console/console.go:87`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/console/console.go#L87) |

`memory.Service` não compartilha tipos com `session.Service` (Lab 03): entra
uma `session.Session` inteira em `AddSessionToMemory`, sai um
`[]memory.Entry` de `SearchMemory(ctx, *SearchRequest)`. As duas interfaces
não têm relação de herança nem de composição — são dois armazenamentos
independentes que só concordam em uma coisa, o par `(AppName, UserID)`, que
escopa tanto sessões quanto memórias.

### As duas tools NÃO precisam de cast — e por quê isso não é óbvio

`loadmemorytool.New()` devolve `toolinternal.FunctionTool`
(`tool/loadmemorytool/tool.go:42`) — um tipo do pacote **interno**
`internal/toolinternal`, inacessível fora do módulo `adk-go`.
`preloadmemorytool.New()` devolve `*preloadMemoryTool`
(`tool/preloadmemorytool/tool.go:50`) — um tipo **não exportado**, nem
importável por nome de jeito nenhum. As duas coisas parecem, à primeira
vista, um bloqueio: como colocar um valor desses em `llmagent.Config.Tools
[]tool.Tool` sem um cast?

A resposta é que não precisa. Em Go, uma interface é satisfeita por
qualquer tipo com os métodos certos — o tipo concreto não precisa ser
nomeável fora do pacote que o define, só o **valor** precisa circular. Tanto
`toolinternal.FunctionTool` quanto `*preloadMemoryTool` implementam
`tool.Tool` (`Name() string`, `Description() string`, `IsLongRunning()
bool`), então `New()` devolve um valor que já satisfaz a interface pública
no ato — sem cast, sem type assertion, sem wrapper. O próprio exemplo
oficial confirma isso na prática:
[`examples/tools/loadmemory/main.go:59-62`](https://github.com/google/adk-go/blob/v2.1.0/examples/tools/loadmemory/main.go#L59-L62)
usa as duas direto dentro de `[]tool.Tool{...}`. Este lab faz o mesmo em
`main.go` e a solução do exercício 2 faz o mesmo com `preloadmemorytool`.

É um padrão deliberado de biblioteca Go: expor um construtor público sem
expor o tipo que ele constrói, para impedir que quem chama declare uma
variável do tipo concreto (`var t loadMemoryTool` não compila fora do
pacote) e force os dois lados a programar contra a interface.

## Teoria

### Sessão vs. memória

```mermaid
flowchart LR
    subgraph sess["Sessão — Lab 03"]
        S1["turno 1"] --> S2["turno 2"] --> S3["turno N"]
    end
    S3 -.->|"processo morre / sessão nova"| X["esquecido"]

    subgraph mem["Memória — este lab"]
        M1["sessão encerrada 1"] --> ADD["AddSessionToMemory"]
        M2["sessão encerrada 2"] --> ADD
        M3["sessão encerrada N"] --> ADD
        ADD --> STORE[("memory.Service<br/>indexado por palavra")]
    end
    STORE -->|"SearchMemory"| NEW["sessão nova, conversa nova"]
```

`session.State` (Lab 03) é a soma dos `StateDelta` dos eventos de UMA
sessão — não sobrevive a uma sessão nova. `memory.Service` ingere sessões
inteiras (`AddSessionToMemory`) e as torna buscáveis por texto
(`SearchMemory`) em QUALQUER sessão futura do mesmo `(AppName, UserID)` —
inclusive um processo novo, como o Lab 03 provou para `session/database`.
A diferença de fundo: sessão é sobre *durabilidade de uma conversa*;
memória é sobre *conhecimento reaproveitável entre conversas*.

### `loadmemorytool` vs. `preloadmemorytool`

| | `loadmemorytool` | `preloadmemorytool` |
|---|---|---|
| Quando busca | quando o modelo decide chamar | sempre, antes do turno |
| Custo | 1 turno extra quando usa | 1 busca por turno, sempre |
| Risco | o modelo não chama quando devia | contexto poluído com memória irrelevante |
| Bom para | memória grande e raramente relevante | memória pequena e quase sempre relevante |

```mermaid
sequenceDiagram
    participant U as Usuário
    participant M as Modelo
    participant T as load_memory (tool)
    participant Mem as memory.Service

    Note over U,Mem: loadmemorytool — decisão do modelo
    U->>M: pergunta
    M->>M: decide se vale chamar load_memory
    alt decide chamar
        M->>T: load_memory(query)
        T->>Mem: SearchMemory
        Mem-->>T: memórias
        T-->>M: memórias
        M-->>U: resposta usando memória
    else decide não chamar
        M-->>U: resposta sem memória (pode estar errada)
    end
```

```mermaid
sequenceDiagram
    participant U as Usuário
    participant P as preload_memory (ProcessRequest)
    participant Mem as memory.Service
    participant M as Modelo

    Note over U,M: preloadmemorytool — sempre, antes do turno
    U->>P: pergunta (vira a query)
    P->>Mem: SearchMemory(query = pergunta do usuário)
    Mem-->>P: memórias (mesmo que irrelevantes)
    P->>M: prompt + memórias injetadas nas instructions
    M-->>U: resposta (memória sempre no contexto, usada ou não)
```

A diferença mecânica está em onde cada tool entra no ciclo de vida do
request. `loadmemorytool.Run` (`tool/loadmemorytool/tool.go:83-108`) só
executa quando o modelo emite uma function call — é uma tool comum, o
modelo vê a `Declaration()` e decide. `preloadmemorytool.ProcessRequest`
(`tool/preloadmemorytool/tool.go:74-98`) roda para TODO request, antes do
modelo ver qualquer coisa: pega `ctx.UserContent()` como query, chama
`SearchMemory` e injeta o resultado direto nas instructions via
`utils.AppendInstructions`. O modelo nunca "decide" usar
`preloadmemorytool` — não há declaração de função para ele chamar, só texto
que já chegou pronto.

### A busca é por palavra, não semântica

`extractWords` (`memory/inmemory.go:162-173`) tokeniza um texto assim:

```go
func extractWords(text string) map[string]struct{} {
	res := make(map[string]struct{})
	for s := range strings.SplitSeq(text, " ") {
		if s == "" {
			continue
		}
		res[strings.ToLower(s)] = struct{}{}
	}
	return res
}
```

Isso é: `strings.Split(text, " ")` + `ToLower`. Sem stemming, sem remoção de
pontuação, sem sinônimos, sem embeddings. `"latência"` e `"latency"` são
palavras diferentes; `"p99"` e `"response times"` são conjuntos disjuntos.
`SearchMemory` (`memory/inmemory.go:109-141`) tokeniza a query do mesmo
jeito e chama `checkMapsIntersect` (`memory/inmemory.go:143-160`) contra as
palavras de cada evento indexado: basta UMA palavra em comum (qualquer uma —
inclusive o nome do serviço, um artigo, uma preposição) para o evento
inteiro voltar como resultado. Não há ranking por relevância: é
tudo-ou-nada por evento, e "tudo" é só "pelo menos uma palavra bateu".

Duas consequências, ambas no exercício 3:

1. **Falso negativo** — uma pergunta sobre o MESMO incidente, com outro
   vocabulário, não acha nada.
2. **Falso positivo silencioso** — uma palavra comum (o nome do serviço,
   por exemplo) traz de volta incidentes daquele serviço que não têm nada a
   ver com o sintoma perguntado; cabe ao modelo, lendo o texto, perceber a
   diferença — a busca em si não distingue.

## Passo a passo

1. **Semear a memória e perguntar sobre um incidente que ela cobre.**

   ```bash
   printf 'o checkout-api está com latência alta de novo. já vimos isso antes?\n' \
     | make run-04
   ```

   A resposta deve citar a correção concreta de um incidente do fixture —
   por exemplo, o tamanho do pool de conexões e o circuit breaker
   (`seed.go`, incidente `checkout-api`/`SEV2`). Esse texto só existe em
   `seed.go`: se aparecer, é prova de que `load_memory` foi chamado e
   encontrou o incidente — não de que o modelo "sabia" disso de outra
   forma.

2. **Perguntar sobre algo que a memória não cobre.**

   ```bash
   printf 'o pagamento via boleto está fora do ar, algo parecido já aconteceu?\n' \
     | make run-04
   ```

   Nenhum incidente do fixture é sobre boleto. A resposta deve admitir que
   não achou nada relevante — a `Instruction` pede isso explicitamente.

3. **Trocar para `preloadmemorytool` (exercício 2) e repetir o passo 1.**

   ```bash
   printf 'o checkout-api está com latência alta de novo. já vimos isso antes?\n' \
     | go run ./labs/04-memoria-longo-prazo/solucao/exercicio-2-preload console
   ```

   Mesma resposta em espírito, mecanismo diferente: não há tool call nos
   eventos — a memória já chegou embutida nas instructions antes do modelo
   gerar a primeira palavra.

4. **Reproduzir o buraco do exercício 3.**

   ```bash
   printf 'algum serviço já teve p99 alto?\n' | make run-04
   ```

   `checkout-api`/`SEV2` é exatamente esse incidente (tempo de resposta
   subindo por exaustão do pool de conexões) — mas nem `"p99"` nem
   `"alto"` aparecem em nenhum `Summary`/`Resolution` do fixture, então
   `SearchMemory` não acha nada e o modelo responde que não tem histórico.
   Ver a seção Exercícios (3) para a reprodução byte-a-byte contra
   `memory.Service` diretamente.

## Exercícios

1. *(fácil)* Rode o passo 1 (pergunta coberta) e o passo 2 (pergunta não
   coberta). Observe, olhando a saída ou instrumentando `main.go` com um log
   temporário em torno da criação do agente, quando o modelo decide chamar
   `load_memory` e quando não decide — a `Instruction` deste lab manda
   *sempre* chamar antes de opinar; tente relaxar essa instrução (por
   exemplo, removendo "ALWAYS") e veja se o modelo passa a pular a chamada
   em alguma das duas perguntas.

2. *(médio)* A solução já existe em
   [`solucao/exercicio-2-preload/main.go`](solucao/exercicio-2-preload/main.go).
   Rode-a com as mesmas duas perguntas do exercício 1 e compare com
   `loadmemorytool`: quantas buscas em `memory.Service` acontecem por turno
   em cada versão (pista: `preloadmemorytool.ProcessRequest` busca em TODO
   turno, `loadmemorytool.Run` só quando o modelo chama), e o que cada uma
   faz na pergunta do passo 2 (nenhum incidente relevante) — qual delas
   gasta uma busca "à toa" e qual arrisca o modelo simplesmente não chamar.

3. *(médio)* A busca in-memory é por palavra, não semântica — ver Teoria. A
   reprodução real deste lab (rodada durante a implementação, contra
   `memory.Service` diretamente, sem passar pelo modelo):

   | Query | Memórias encontradas |
   |---|---|
   | `"checkout-api connection pool"` | 3 (bate por `connection`/`pool`, literais na resolução) |
   | `"checkout-api"` | 2 (bate só pelo nome do serviço — os dois incidentes de `checkout-api`, SEV1 e SEV2, mesmo sem relação com o sintoma perguntado) |
   | `"algum serviço já teve p99 alto?"` | **0** — nenhuma palavra em comum com o fixture, embora `checkout-api`/`SEV2` seja exatamente esse caso |
   | `"nosso serviço está lento, já tivemos isso antes?"` | **0** — mesmo problema, outra frase |

   Repita a reprodução: adicione uma pergunta sua, em português, sobre um
   sintoma que corresponda a um incidente do fixture sem reusar nenhuma
   palavra do `Summary`/`Resolution` dele. Confirme que dá zero resultados
   — se não der, ajuste a pergunta até dar; é fácil acertar sem querer numa
   palavra em comum (até uma preposição basta). Depois rode a MESMA pergunta
   trocando uma palavra por um termo que aparece literalmente no fixture
   (por exemplo, o nome do serviço) e veja o resultado mudar de 0 para >0
   sem que o significado da pergunta tenha mudado. Este é exatamente o
   buraco que o Lab 05 (RAG — busca por similaridade de embeddings, não por
   palavra) preenche.

4. *(difícil)* Implemente seu próprio `memory.Service`
   (`memory/service.go:31` — só duas funções: `AddSessionToMemory`,
   `SearchMemory`) que busque por embeddings em vez de palavras, sem reusar
   nada do Lab 05 ainda. Não precisa ser sofisticado: gerar um embedding por
   evento ao ingerir, guardar em um slice, e em `SearchMemory` calcular
   similaridade de cosseno contra o embedding da query, devolvendo os top-K.
   O objetivo não é production-ready — é sentir, escrevendo a assinatura,
   onde a interface do ADK aperta (por exemplo: `SearchRequest` só tem
   `Query string` — não tem `TopK` nem `MinScore` — o que você faz sobre
   isso na sua implementação?).

## Critérios de sucesso

- (a) `go test ./labs/04-memoria-longo-prazo/` passa.
- (b) A resposta do passo 1 cita um texto que só existe em `seed.go` (a
  correção de um incidente do fixture) — não uma paráfrase genérica que
  poderia vir do treino do modelo.
- (c) Você reproduziu o falso-negativo do exercício 3 com uma pergunta sua
  e sabe explicar, a partir de `extractWords`/`checkMapsIntersect`
  (`memory/inmemory.go:143-173`), exatamente por que ela deu zero
  resultados apesar de o incidente existir no fixture.
- (d) Para um caso concreto seu (um agente que você mantém ou pretende
  construir), você sabe dizer qual das duas tools escolheria — `loadmemorytool`
  ou `preloadmemorytool` — e por quê, em termos do tamanho/frequência de
  relevância da memória (ver a tabela em Teoria).

## Troubleshooting

| Sintoma | Causa |
|---|---|
| `load_memory` sempre devolve vazio, mesmo para um incidente que está em `seed.go` | `MemoryService` não foi passado em `launcher.Config` (campo `nil`), ou o seed rodou sob um `(AppName, UserID)` diferente do que a sessão real usa — o console launcher fixa `"console_app"`/`"console_user"` internamente (`cmd/launcher/console/console.go:87`); não são configuráveis por flag. |
| Memória vazia mesmo com `MemoryService` setado e o par certo | O seed (`seedMemory` em `main.go`) rodou DEPOIS do primeiro turno, ou não rodou (erro silenciado). `AddSessionToMemory` só indexa o que já foi chamado — não há reindexação automática. |
| O modelo nunca chama `load_memory`, mesmo perguntado diretamente sobre um incidente coberto | `Instruction` fraca — sem uma instrução explícita mandando consultar a memória antes de opinar, o modelo pode preferir responder do próprio conhecimento (e errar com confiança, como o Lab 00 mostrou). |
| Uma pergunta claramente sobre um incidente do fixture não acha nada | Esperado — exercício 3. A busca é por palavra (`extractWords`); confirme comparando o vocabulário da pergunta com `Summary`/`Resolution` do incidente em `seed.go`. |
| `go build` falha com "cannot use loadmemorytool.New() ... as tool.Tool" | Não deveria acontecer com o ADK v2.1.0 pinado — se acontecer, o tipo interno parou de implementar `tool.Tool`; conferir `tool/loadmemorytool/tool.go` na referência antes de tentar um cast. |

## Próximo lab

[Lab 05 — RAG fundamentos](../05-rag-fundamentos/README.md)
