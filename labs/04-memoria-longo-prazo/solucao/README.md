# Soluções — Lab 04

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — quando `load_memory` é chamado | Diagnóstico, ver abaixo (sem diretório próprio) |
| 2 — trocar por `preloadmemorytool` | [`exercicio-2-preload/main.go`](exercicio-2-preload/main.go) — `go run ./labs/04-memoria-longo-prazo/solucao/exercicio-2-preload console` |
| 3 — falso-negativo por vocabulário | Diagnóstico, ver abaixo (sem diretório próprio) |
| 4 — `memory.Service` por embeddings | Diagnóstico, ver abaixo (sem diretório próprio) |

Os exercícios 1, 3 e 4 são de diagnóstico — não há um "programa certo" para
escrever, só uma pergunta para responder rodando o lab e observando o
comportamento real.

## Exercício 1 — diagnóstico

Rodando o passo 1 (pergunta coberta pelo fixture) e o passo 2 (pergunta não
coberta) com a `Instruction` real do lab (que manda "ALWAYS call
load_memory"), o modelo chama a tool nos dois casos — esperado, é
literalmente o que a instrução pede.

O experimento interessante é enfraquecer a instrução. Trocando a
`Instruction` por algo neutro:

```go
Instruction: "You are an SRE assistant. You have access to a load_memory " +
    "tool that can search past incidents if you think it would help. " +
    "Answer in Brazilian Portuguese, briefly.",
```

e rodando de verdade (gemini-flash-latest, três perguntas diferentes: a do
passo 1, a do passo 2, e uma terceira que nem menciona "já vimos isso
antes" — só "o checkout-api está lento de novo, o que eu faço?") — nos três
casos o modelo **continuou chamando `load_memory`** e citando a correção
real do fixture (o pool de conexões, 50→200). A instrução fraca não foi
suficiente para fazer o modelo parar de chamar.

A razão não está na nossa `Instruction` — está em
`loadmemorytool.ProcessRequest`
(`reference/adk-go/tool/loadmemorytool/tool.go:112-118`):

```go
func (t *loadMemoryTool) ProcessRequest(ctx agent.Context, req *model.LLMRequest) error {
	if err := toolutils.PackTool(req, t); err != nil {
		return err
	}
	utils.AppendInstructions(req, memoryInstructions)
	return nil
}
```

`memoryInstructions` (`tool.go:33-34`) — *"You have memory. You can use it
to answer questions. If any questions need you to look up the memory, you
should call load_memory function with a query."* — é injetada em TODO
request, incondicionalmente, por baixo da nossa própria `Instruction`. Ou
seja: a tool já vem com seu próprio "ALWAYS" embutido, que só desaparece se
a tool for removida de `Tools` — não enfraquecendo o texto que o lab
escreve. Isso reduz bastante o risco "modelo não chama quando devia" citado
na tabela de Teoria, mas não o zera: para uma pergunta genérica o
suficiente (ex.: `"oi, tudo bem?"`), o modelo ainda decide, com razão, que
não vale a pena chamar — é decisão do modelo, não uma garantia do ADK.

## Exercício 2 — `preloadmemorytool`

Ver [`exercicio-2-preload/main.go`](exercicio-2-preload/main.go).

Rodando a mesma pergunta do passo 1 contra as duas versões:

- **`loadmemorytool`** (`../main.go`): a resposta cita a correção do
  fixture (pool de conexões, circuit breaker); os eventos da sessão real
  mostram uma function call explícita para `load_memory` antes da resposta
  final.
- **`preloadmemorytool`** (esta solução): a resposta cita a mesma correção
  em espírito ("ajuste e aumento do tamanho do pool de conexões"), mas não
  aparece nenhuma function call nos eventos — a busca já rodou dentro de
  `ProcessRequest`, com a pergunta do usuário como query, e o resultado
  chegou embutido nas instructions do request antes do modelo gerar
  qualquer token.

Consequência prática de custo: com `loadmemorytool`, uma pergunta que não
precisa de memória (ex.: "quanto é 2+2?") não gasta nenhuma busca em
`memory.Service` — o modelo simplesmente não chama a tool. Com
`preloadmemorytool`, TODO turno paga uma `SearchMemory`, relevante ou não —
`ProcessRequest` roda incondicionalmente, sem o modelo ter voto. Para uma
memória pequena (como o fixture de 7 incidentes deste lab), esse custo é
irrelevante; para uma memória com milhares de entradas por usuário, é uma
busca cara em todo turno, mesmo em turnos de small talk.

## Exercício 3 — diagnóstico (falso-negativo por vocabulário)

Reprodução real, rodada diretamente contra `memory.InMemoryService`
(sem passar pelo modelo, para isolar a mecânica de busca de qualquer
comportamento do LLM):

```go
sessionSvc := session.InMemoryService()
memSvc := memory.InMemoryService()
for _, inc := range pastIncidents {
    s, _ := incidentToSession(ctx, sessionSvc, appName, userID, inc)
    memSvc.AddSessionToMemory(ctx, s)
}
```

| Query | Memórias encontradas |
|---|---|
| `"checkout-api connection pool"` | 3 |
| `"checkout-api"` | 2 (SEV1 e SEV2, sem distinguir qual tem a ver com o sintoma) |
| `"o checkout-api está com p99 alto, já vimos isso antes?"` | 2 (bate só pelo nome do serviço, não por "p99"/"alto") |
| `"checkout-api p99 subiu"` | 2 (idem — bate só por "checkout-api") |
| `"algum serviço já teve p99 alto?"` | **0** |
| `"nosso serviço está lento, já tivemos isso antes?"` | **0** |

As duas últimas são o falso-negativo pedido pelo exercício: `checkout-api`/
`SEV2` é exatamente "tempo de resposta subiu por exaustão do pool de
conexões" — semanticamente idêntico a "p99 alto" ou "serviço lento" — mas
nenhuma das duas queries compartilha uma palavra sequer (`extractWords`,
`memory/inmemory.go:162-173`, é `strings.Split(text, " ")` +
`strings.ToLower`, sem stemming) com `Summary`/`Resolution` do incidente
(que usam "response times climbed" e "connection pool was exhausted", nunca
"p99" nem "lento"/"slow"). `checkMapsIntersect`
(`memory/inmemory.go:143-160`) exige interseção não-vazia entre os dois
conjuntos de palavras; com zero palavras em comum, o evento nunca é
considerado, não importa quão relevante ele seja de fato.

Rodado de ponta a ponta pelo agente real (`go run ./labs/04-memoria-longo-prazo
console` com a pergunta `"algum serviço já teve p99 alto?"`), a resposta
observada foi: *"Não encontrei nenhum histórico de incidente registrado
relacionado a p99 alto nos registros de memória."* — o modelo chamou
`load_memory`, recebeu zero resultados (correto, dado o mecanismo), e
reportou honestamente que não achou nada. O problema não é o modelo
mentindo ou inventando — é a busca por palavra não tendo como encontrar um
match que, para um humano, é óbvio.

## Exercício 4 — diagnóstico (`memory.Service` por embeddings)

`memory.Service` (`reference/adk-go/memory/service.go:31-39`) é só duas
funções:

```go
type Service interface {
	AddSessionToMemory(ctx context.Context, s session.Session) error
	SearchMemory(ctx context.Context, req *SearchRequest) (*SearchResponse, error)
}
```

Um esqueleto de implementação por embeddings troca `map[string]struct{}`
(palavras) por `[]float32` (vetor) em cada entrada indexada:

```go
type embeddingEntry struct {
	entry     memory.Entry
	embedding []float32
}

type embeddingMemoryService struct {
	mu      sync.RWMutex
	entries map[key][]embeddingEntry // key = (AppName, UserID), como no InMemoryService
	embed   func(ctx context.Context, text string) ([]float32, error)
}

func (s *embeddingMemoryService) AddSessionToMemory(ctx context.Context, sess session.Session) error {
	for ev := range sess.Events().All() {
		text := extractText(ev) // mesma extração de texto do inmemory.go, sem a tokenização por palavra
		if text == "" {
			continue
		}
		vec, err := s.embed(ctx, text)
		if err != nil {
			return err
		}
		// grava embeddingEntry{entry, vec} sob key{sess.AppName(), sess.UserID()}
	}
	return nil
}

func (s *embeddingMemoryService) SearchMemory(ctx context.Context, req *memory.SearchRequest) (*memory.SearchResponse, error) {
	qvec, err := s.embed(ctx, req.Query)
	if err != nil {
		return nil, err
	}
	// calcula similaridade de cosseno de qvec contra cada embeddingEntry sob
	// key{req.AppName, req.UserID}, ordena por score decrescente, corta em
	// algum threshold ou top-K, devolve como []memory.Entry
	return &memory.SearchResponse{Memories: topK}, nil
}
```

Onde a interface aperta, sentido escrevendo isso:

- **`SearchRequest` não tem `TopK` nem `MinScore`.** Busca por palavra é
  naturalmente tudo-ou-nada (bateu ou não bateu uma palavra), então a
  interface nunca precisou de um jeito de limitar quantos resultados voltam.
  Busca por embeddings SEMPRE devolve um score contínuo — até o pior match
  tem alguma similaridade de cosseno — então "quantos voltar" e "que score
  mínimo aceitar" são decisões que a implementação é forçada a hardcodar (ou
  inventar um mecanismo fora da interface, tipo um campo extra no
  `SearchRequest.Query` codificado como string, o que é feio) porque não há
  onde o chamador expressar essas preferências.
- **`Entry` não carrega um score.** `memory.Entry` (`memory/service.go:53-66`)
  tem `ID`, `Content`, `Author`, `Timestamp`, `CustomMetadata` — nada que
  diga "quão relevante" cada entrada foi considerada. Um consumidor de
  `SearchMemory` (como `loadmemorytool.Run`) não tem como, por exemplo,
  logar ou exibir a confiança do match; ele só vê a lista final.
- **Nada na interface é assíncrono/incremental.** Gerar um embedding é uma
  chamada de rede (ou pelo menos uma chamada de modelo local). Batching
  N eventos de `AddSessionToMemory` numa call de embedding só (em vez de N
  calls) exigiria uma API de embedding que aceite lotes — a interface do ADK
  não dá nem tira essa opção, é decisão 100% da implementação.

Nada disso invalida a interface — ela é propositalmente mínima. Mas é
exatamente por ser mínima que a implementação por palavra (in-memory) e uma
implementação por embeddings de verdade (Lab 05) só compartilham a forma;
compartilham nada da lógica.
