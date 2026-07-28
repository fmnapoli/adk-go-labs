// Lab 13 — RAG agêntico como grafo (Módulo 5, fecha o módulo).
//
// Este lab funde as duas metades do curso: as primitivas de grafo do
// Módulo 4 (nós, rotas, loop com limite — Labs 07/08/11) sobre a pilha de
// retrieval dos Labs 05/12 (rag.Retriever). O resultado é corrective RAG:
// em vez de "busca uma vez, responde o que vier", um grader julga se a
// evidência recuperada é boa o bastante e o GRAFO decide o que fazer a
// seguir — responder, buscar de novo, reformular a pergunta, ou desistir.
//
//	Start → rewrite → retrieve → grade ─┬─(sufficient)→ answer
//	             ↑                      ├─(retry)──────→ retrieve   (com limite)
//	             └──────────────────────┴─(rewrite)────→ rewrite    (com limite)
//	                                    └─(Default)────→ answer_degraded
//
// "grade" é um llmagent com OutputSchema restrito a {verdict, reasoning} —
// o mesmo padrão do modo LLM do Lab 08 (labs/08-routing/main.go). Como
// AgentNode entrega a saída de um agente com OutputSchema como
// map[string]any (workflow/agent_node.go), não como string, e essa saída
// NÃO carrega adiante o que foi input do grader (a query, os chunks), quem
// faz a ponte é o nó "route" (NewEmittingFunctionNode) logo depois — ele lê
// o veredito, decide a rota via decideRoute (grade.go, pura, exaustivamente
// testada) e recupera o que falta de session.State, onde "retrieve" e
// "rewrite" o deixaram. Ver o comentário de loopStateKey para o porquê
// dessa escolha, verificada contra reference/adk-go/session/inmemory.go.
//
// Dois subcomandos, mesmo padrão dos Labs 05/12:
//
//	go run ./labs/13-rag-agentico-grafo ingest
//	  Carrega o corpus dos Labs 05/12, aplica rag.NewSectionChunker (mesmo
//	  chunker, mesmo maxRunes) e faz upsert numa collection Qdrant própria
//	  deste lab.
//
//	go run ./labs/13-rag-agentico-grafo console
//	  Sobe o grafo como agente via workflowagent — cada pergunta do usuário
//	  entra por Start e percorre o loop corrective-RAG até "answer" ou
//	  "answer_degraded".
//
// Se o Qdrant não responder, o processo falha alto e cedo — mesma decisão
// dos Labs 05/12, pelo mesmo motivo (ver o main.go de qualquer um dos dois).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
	"github.com/fmnapoli/adk-go-labs/labs/05-rag-fundamentos/rag"
)

const (
	// corpusDir reaproveita o corpus do Lab 05 — este lab não tem corpus
	// próprio, só um jeito diferente (agêntico, em grafo) de buscar sobre
	// o mesmo.
	corpusDir = "labs/05-rag-fundamentos/corpus"

	// collectionName escopa este lab dentro do Qdrant compartilhado com os
	// Labs 05/12/19 (mesmo container, docker-compose.yml).
	collectionName = "adk_labs_13_graph"

	// embeddingDims/sectionChunkerMaxRunes casam com os Labs 05/12 — mesmo
	// modelo de embedding, mesmo chunker, mesmo maxRunes. Não há flag
	// ADK_LAB_CHUNKER aqui (ao contrário do Lab 05): este lab não é sobre
	// comparar chunkers.
	embeddingDims          = 768
	sectionChunkerMaxRunes = 1500

	// defaultTopK é o tamanho do pedido de retrieval na PRIMEIRA tentativa
	// (iteração 0). retryTopKStep é quanto ele CRESCE a cada rota "retry"
	// — cada tentativa extra pede mais candidatos da MESMA query, na
	// aposta de que o chunk certo está no corpus mas não entrou no topK
	// anterior. maxTopK é o teto de sanidade. Ver retrieveChunks.
	defaultTopK   = 5
	retryTopKStep = 4
	maxTopK       = 20

	// maxIterations é o orçamento do loop corrective-RAG inteiro — ver o
	// comentário de decideRoute (grade.go) para a semântica exata do corte,
	// e o README (Exercícios, o quebrado de propósito) para o que acontece
	// SEM este número. 2 é deliberadamente pequeno: cada unidade de
	// orçamento aqui é uma chamada de grade a mais (e, numa rota
	// "rewrite", uma chamada de rewrite a mais também) — este número é um
	// multiplicador direto de custo por pergunta, não um valor "generoso"
	// para dar mais chances ao grader.
	maxIterations = 2

	nodeNameRewrite        = "rewrite"
	nodeNameRetrieve       = "retrieve"
	nodeNameRoute          = "route"
	nodeNameAnswerDegraded = "answer_degraded"
	graderAgentName        = "grade"
	answerAgentName        = "answer"
)

func main() {
	ctx := context.Background()
	if err := labkit.LoadEnv(); err != nil {
		log.Fatalf("failed to load .env: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "ingest" {
		if err := runIngest(ctx); err != nil {
			log.Fatalf("ingest failed: %v", err)
		}
		return
	}

	m := labkit.MustModel(ctx)

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		log.Fatalf("failed to build embedder: %v", err)
	}
	store, err := rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
	if err != nil {
		log.Fatalf("failed to build Qdrant store: %v", err)
	}
	if err := store.EnsureCollection(ctx); err != nil {
		log.Fatalf("Qdrant não respondeu em %q (%v). Rode `make infra-up` e `go run ./labs/13-rag-agentico-grafo ingest`.",
			qdrantConfig().Addr, err)
	}

	edges, subAgents, err := buildGraph(m, store)
	if err != nil {
		log.Fatalf("failed to build graph: %v", err)
	}

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "corrective_rag",
		Description: "Corrective-RAG pipeline: rewrite, retrieve, grade, and route to answer/retry/rewrite/degrade.",
		Edges:       edges,
		SubAgents:   subAgents,
	})
	if err != nil {
		log.Fatalf("failed to create workflow agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// buildGraph wires the full corrective-RAG graph: Start → rewrite →
// retrieve → grade → route ─{answer, retry→retrieve, rewrite→rewrite,
// Default→answer_degraded}. Split out of main so main_test.go's
// TestGraph_RoutesEachGradeCorrectly can build the SAME edge shape with a
// fake grade node standing in for the LLM (see that test's comment) without
// duplicating the wiring by hand — only the grade/answer node construction
// differs between the real graph and the test's.
func buildGraph(m model.LLM, retriever rag.Retriever) ([]workflow.Edge, []agent.Agent, error) {
	rewriteNode := workflow.NewFunctionNode(nodeNameRewrite, rewriteQuery(m), workflow.NodeConfig{})
	retrieveNode := workflow.NewFunctionNode(nodeNameRetrieve, retrieveChunks(retriever), workflow.NodeConfig{})

	graderAgent, err := llmagent.New(llmagent.Config{
		Name:         graderAgentName,
		Model:        m,
		Description:  "Judges whether retrieved SRE runbook chunks are sufficient evidence to answer a query.",
		Instruction:  graderInstruction,
		OutputSchema: graderSchema(),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create grader agent: %w", err)
	}
	gradeNode, err := workflow.NewAgentNode(graderAgent, workflow.NodeConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("create grade node: %w", err)
	}

	routeNode := workflow.NewEmittingFunctionNode(nodeNameRoute, routeGrade, workflow.NodeConfig{})

	answerAgent, err := llmagent.New(llmagent.Config{
		Name:        answerAgentName,
		Model:       m,
		Description: "Synthesizes the final answer from the query and the chunks the loop retrieved.",
		Instruction: answerInstruction,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("create answer agent: %w", err)
	}
	answerNode, err := workflow.NewAgentNode(answerAgent, workflow.NodeConfig{})
	if err != nil {
		return nil, nil, fmt.Errorf("create answer node: %w", err)
	}

	// NewEmittingFunctionNode, not the plain variant, even though this body
	// never calls emit itself: workflow/function_node.go's runEmitting (the
	// EMITTING path only) auto-wraps a returned string as event.Content,
	// which the console launcher renders as normal streamed text
	// (cmd/launcher/console/console.go's event loop keys off
	// event.LLMResponse.Content, not event.Output). A plain NewFunctionNode
	// leaves a string return in event.Output only — invisible in the
	// console the moment ANY earlier event in the same turn already
	// streamed text (console.go's printedContent latches true after the
	// first one and never falls back to Output again). Since grade's own
	// JSON reply always streams as text before this node can ever run, a
	// plain FunctionNode here would make the degraded answer silently
	// disappear from the console — caught by actually running this end to
	// end (see the m5-task-3 report) — not by any test in this package.
	degradedNode := workflow.NewEmittingFunctionNode(nodeNameAnswerDegraded,
		func(_ agent.Context, ls loopState, _ func(*session.Event) error) (string, error) {
			return renderDegraded(ls), nil
		}, workflow.NodeConfig{})

	edges := workflow.Concat(
		workflow.Chain(workflow.Start, rewriteNode, retrieveNode, gradeNode, routeNode),
		[]workflow.Edge{
			{From: routeNode, To: answerNode, Route: workflow.StringRoute(RouteAnswer)},
			{From: routeNode, To: retrieveNode, Route: workflow.StringRoute(RouteRetry)},
			{From: routeNode, To: rewriteNode, Route: workflow.StringRoute(RouteRewrite)},
			// Default é a segunda linha de defesa, não a primeira: decideRoute
			// já devolve RouteAnswerDegraded explicitamente tanto para
			// orçamento esgotado quanto para grade malformado (grade.go). Um
			// StringRoute("answer_degraded") explícito cobre o caminho normal;
			// Default cobre o caso em que routeGrade emitisse uma rota que não
			// bate com NENHUM StringRoute acima — sem esta aresta, esse cenário
			// travaria o grafo em silêncio (Lab 08 provou isso).
			{From: routeNode, To: degradedNode, Route: workflow.Default},
		},
	)

	return edges, []agent.Agent{graderAgent, answerAgent}, nil
}

// runIngest loads the shared corpus, chunks it exactly like Labs 05/12, and
// upserts into this lab's own Qdrant collection.
func runIngest(ctx context.Context) error {
	docs, err := rag.LoadCorpus(corpusDir)
	if err != nil {
		return fmt.Errorf("load corpus: %w", err)
	}
	chunker := rag.NewSectionChunker(sectionChunkerMaxRunes)
	var chunks []rag.Chunk
	for _, doc := range docs {
		chunks = append(chunks, chunker.Chunk(doc)...)
	}

	embedder, err := rag.NewGeminiEmbedder(ctx, embedModel(), embeddingDims)
	if err != nil {
		return fmt.Errorf("build embedder: %w", err)
	}
	store, err := rag.NewQdrantStore(ctx, qdrantConfig(), embedder)
	if err != nil {
		return fmt.Errorf("build qdrant store: %w", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close qdrant client: %v", err)
		}
	}()
	if err := store.EnsureCollection(ctx); err != nil {
		return fmt.Errorf("qdrant não respondeu (rode `make infra-up`): %w", err)
	}
	if err := store.Ingest(ctx, chunks); err != nil {
		return fmt.Errorf("ingest: %w", err)
	}

	fmt.Printf("ingest ok: %d documentos, %d chunks (chunker=section, maxRunes=%d), collection %q\n",
		len(docs), len(chunks), sectionChunkerMaxRunes, collectionName)
	return nil
}

// embedModel returns ADK_LAB_EMBED_MODEL if set, else rag.DefaultEmbeddingModel.
func embedModel() string {
	if v := os.Getenv("ADK_LAB_EMBED_MODEL"); v != "" {
		return v
	}
	return rag.DefaultEmbeddingModel
}

// qdrantConfig reads QDRANT_URL/QDRANT_API_KEY, defaulting Addr to Qdrant's
// docker-compose gRPC port — same variables .env.example declares.
func qdrantConfig() rag.QdrantConfig {
	addr := os.Getenv("QDRANT_URL")
	if addr == "" {
		addr = "localhost:6334"
	}
	return rag.QdrantConfig{
		Addr:       addr,
		APIKey:     os.Getenv("QDRANT_API_KEY"),
		Collection: collectionName,
	}
}

// --- session-state loop bookkeeping -----------------------------------

// loopStateKey is where the loop's scratch state — the original question,
// the query actually used for the last retrieval, the chunks that
// retrieval returned, the iteration counter, and the grader's last
// reasoning — is stashed in session state across node boundaries.
//
// WHY session state at all, and not the nodes' own input/output types: the
// "grade" node is an AgentNode wrapping an llmagent with OutputSchema, and
// AgentNode delivers that agent's reply as ev.Output — the grader's own
// {verdict, reasoning} JSON, and NOTHING else (workflow/agent_node.go's
// AgentNode.Run never merges a node's input into its output). Everything
// the grader's OWN input carried — the query, the retrieved chunks — is
// gone by the time "route" (the node that actually needs it, to hand the
// right payload to whichever node comes next) sees the event. Lab 08 hit
// the identical problem in its LLM-router mode (labs/08-routing/main.go's
// alertStateKey) and solved it the same way: stash the payload in session
// state before the LLM-wrapped node runs, read it back after.
//
// WHY keyed by ctx.InvocationID(), not a fixed key: verified against
// reference/adk-go/session/inmemory.go before relying on it, per the
// brief's instruction not to trust the simplified picture. Lab 03's README
// describes ctx.State().Set as writing "into the session's live map,
// visible to a same-turn read-back" — true, and confirmed for the
// lower-level ctx.Session().State() used here too ((*state).Set in
// session/inmemory.go writes session.state[key] directly; (*session).State
// returns that SAME map to every node in the run). What Lab 03's table
// elides is what happens ACROSS turns: (*session).appendEvent calls
// updateSessionState with the event's FULL, untrimmed StateDelta —
// trimTempDeltaState only filters what gets written into the PERSISTED
// event record, not what lands in the live map — so a plain key (even a
// "temp:"-prefixed one) is NOT cleared when a new invocation starts on the
// same session. A fixed key would let a SECOND question typed into the
// same `console` conversation start with an already-exhausted iteration
// budget left over from the first. Scoping the key by InvocationID — a
// fresh, unique value every turn — sidesteps that without needing to
// explicitly clear anything: a new invocation simply never sees a prior
// invocation's key. The cost is that stale per-invocation entries are
// never removed — harmless for a lab-sized session, and not the kind of
// state this lab persists across a process restart anyway (no
// ADK_LAB_SESSION=sqlite mode here, unlike Lab 03).
func loopStateKey(ctx agent.Context) string {
	return "lab13_loop:" + ctx.InvocationID()
}

// loopState is the scratch payload threaded through session state across
// one invocation's rewrite → retrieve → grade → route loop. It is also
// reused, unchanged, as the input type of both terminal nodes (answer,
// answer_degraded) — see routeGrade.
type loopState struct {
	OriginalQuery string
	CurrentQuery  string
	Results       []rag.Result
	Iteration     int
	LastReasoning string
}

// getLoopState/setLoopState centralize the session-state access pattern.
// They use ctx.Session().State() directly — NOT ctx.State() (the
// callbackContextState wrapper Labs 03/08 use for durable, user-visible
// state) — because that wrapper ALSO records the value on the current
// event's Actions.StateDelta, which is what gets replayed into persisted
// session history. loopState is pure loop bookkeeping, never meant to
// surface in the conversation's persisted transcript; ctx.Session().State()
// updates the exact same live map (agent/common_context.go's
// callbackContextState.Set calls this same method internally) without that
// side effect.
//
// The type assertion below (v.(loopState)) assumes an in-memory session
// backend, which is what this lab's console mode uses. It would NOT
// round-trip through session/database (Lab 03 showed a []string coming
// back as []any after a JSON round-trip); this lab does not offer a
// database-backed mode, so that mismatch never arises here.
func getLoopState(ctx agent.Context) (loopState, bool) {
	v, err := ctx.Session().State().Get(loopStateKey(ctx))
	if err != nil {
		return loopState{}, false
	}
	ls, ok := v.(loopState)
	return ls, ok
}

func setLoopState(ctx agent.Context, ls loopState) error {
	return ctx.Session().State().Set(loopStateKey(ctx), ls)
}

// --- rewrite -------------------------------------------------------------

// rewriteQuery builds the "rewrite" node's body.
//
// On the graph's FIRST activation (Start → rewrite: no loopState exists
// yet for this invocation, see getLoopState) it seeds loopState from the
// raw input — the user's question, handed to it directly by the Start
// edge — and passes it through UNCHANGED: there is no grader feedback yet
// to react to, so calling the model here would almost certainly just echo
// the same text back, at the cost of a real API call for nothing.
//
// On a LOOP-BACK activation (routed here by "route" on Grade.Verdict ==
// VerdictRewrite), loopState already exists — its OriginalQuery and
// LastReasoning drive an actual rewrite call, asking for a differently
// worded query that addresses what the grader said was missing. The
// literal `input` argument is ignored on that path: routeGrade re-sends
// OriginalQuery there purely so the node's declared input type (string) is
// satisfied on both incoming edges (Start→rewrite and route→rewrite); this
// function's own logic never depends on that argument's content once
// loopState exists.
func rewriteQuery(m model.LLM) func(agent.Context, string) (string, error) {
	return func(ctx agent.Context, input string) (string, error) {
		ls, ok := getLoopState(ctx)
		if !ok {
			ls = loopState{OriginalQuery: input, CurrentQuery: input}
			if err := setLoopState(ctx, ls); err != nil {
				return "", fmt.Errorf("rewrite: seed loop state: %w", err)
			}
			return input, nil
		}

		rewritten, err := callRewriteModel(ctx, m, ls.OriginalQuery, ls.LastReasoning)
		if err != nil {
			return "", fmt.Errorf("rewrite: %w", err)
		}
		ls.CurrentQuery = rewritten
		if err := setLoopState(ctx, ls); err != nil {
			return "", fmt.Errorf("rewrite: save rewritten query: %w", err)
		}
		return rewritten, nil
	}
}

// callRewriteModel calls m directly (no llmagent, no AgentNode) — the same
// "own the whole call, keep it a plain FunctionNode" pattern
// rag.NewLLMReranker (Lab 12, labs/05-rag-fundamentos/rag/rerank.go's
// permute) already uses for a model call that isn't a conversational turn.
// Free text in, free text out: no OutputSchema needed for a single rewritten
// query string.
func callRewriteModel(ctx context.Context, m model.LLM, originalQuery, reasoning string) (string, error) {
	req := &model.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText(rewritePrompt(originalQuery, reasoning), genai.RoleUser)},
	}

	var resp *model.LLMResponse
	for out, err := range m.GenerateContent(ctx, req, false) {
		if err != nil {
			return "", fmt.Errorf("generate content: %w", err)
		}
		resp = out
		break
	}
	if resp == nil || resp.Content == nil {
		return "", fmt.Errorf("model returned no content")
	}

	var text string
	for _, p := range resp.Content.Parts {
		if p.Text != "" {
			text = p.Text
			break
		}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("model returned no text content")
	}
	return text, nil
}

func rewritePrompt(originalQuery, reasoning string) string {
	var b strings.Builder
	b.WriteString("You rewrite a search query that failed to retrieve sufficient evidence from an SRE " +
		"runbook corpus. You are given the ORIGINAL question and the grader's REASONING for why the last " +
		"attempt fell short. Produce exactly ONE improved search query in English that keeps the original " +
		"intent but addresses the stated gap — different vocabulary, a more specific term, a reframed " +
		"angle. Respond with ONLY the rewritten query text: no quotes, no explanation, no markdown.\n\n")
	fmt.Fprintf(&b, "Original question: %s\n", originalQuery)
	fmt.Fprintf(&b, "Grader reasoning: %s\n", reasoning)
	return b.String()
}

// --- retrieve --------------------------------------------------------------

// gradeInput is what the "retrieve" node hands to the grader agent — the
// grade AgentNode's input, JSON-marshaled automatically by
// workflow/agent_node.go's nodeInputToContent (gradeInput is a plain
// struct, so its default branch: json.Marshal(v)).
type gradeInput struct {
	Query   string       `json:"query"`
	Results []rag.Result `json:"results"`
}

// retrieveChunks builds the "retrieve" node's body. topK grows with the
// iteration count: attempt 0 asks for defaultTopK candidates, each "retry"
// activation (same query, one more iteration already recorded by
// routeGrade before looping back here) asks for retryTopKStep more,
// capped at maxTopK — the bet that a "retry" verdict means the right chunk
// exists in the corpus but didn't make the previous, smaller topK cut.
func retrieveChunks(retriever rag.Retriever) func(agent.Context, string) (gradeInput, error) {
	return func(ctx agent.Context, query string) (gradeInput, error) {
		ls, ok := getLoopState(ctx)
		if !ok {
			// Defensive: retrieve is only ever reached after rewrite has
			// already seeded loopState (Start→rewrite→retrieve, or
			// route→retrieve on a "retry" loop-back). A missing loopState
			// here means session state was lost or a node was wired wrong —
			// fail loudly instead of silently starting a fresh,
			// zero-iteration state that would grant the loop a budget it
			// was never meant to have.
			return gradeInput{}, fmt.Errorf("retrieve: no loop state for invocation %s (rewrite must run first)", ctx.InvocationID())
		}

		topK := defaultTopK + ls.Iteration*retryTopKStep
		if topK > maxTopK {
			topK = maxTopK
		}

		results, err := retriever.Retrieve(ctx, query, topK)
		if err != nil {
			return gradeInput{}, fmt.Errorf("retrieve: %w", err)
		}

		ls.CurrentQuery = query
		ls.Results = results
		if err := setLoopState(ctx, ls); err != nil {
			return gradeInput{}, fmt.Errorf("retrieve: save results: %w", err)
		}

		return gradeInput{Query: query, Results: results}, nil
	}
}

// --- grade (grader agent's OutputSchema/Instruction) ------------------------

// graderInstruction is the only prompt the grader agent sees. It leans
// hard on the corpus's deliberate trap pair
// (runbook-checkout-latency.md × runbook-postgres-connection-pool.md,
// shared vocabulary, opposite mitigations — see labs/05-rag-fundamentos)
// because that pair is exactly the case a lenient grader (or a naive
// retriever with no grader at all) fails on: it "found something about
// connection pools" without checking whether it is the RIGHT connection
// pool advice for the symptom actually described.
const graderInstruction = `You are a strict evidence grader for a retrieval-augmented SRE assistant.

You receive a JSON object with a "query" (the question being answered) and
"results" (the chunks retrieved for it, each with a Chunk — Title, Section,
Source, Text — and a Score). Decide exactly one verdict:

- "sufficient": the retrieved chunks, taken together, contain enough
  information to answer the query correctly and specifically, with a
  citable source. The advice in the chunks must actually match what the
  query describes — not just share vocabulary with it.
- "retry": some chunks look topically relevant, but the fully correct
  answer may be in additional evidence not yet retrieved (e.g. the right
  document exists but the key section is not among the results). Asking
  for MORE results at the SAME query could help.
- "rewrite": the retrieved chunks are off-target for what is being asked
  (wrong document, wrong topic, or the query's wording does not match how
  the corpus discusses this). A DIFFERENTLY WORDED query is more likely to
  help than simply fetching more results at the same wording.

Be strict. Prefer "retry" or "rewrite" over "sufficient" whenever the
evidence does not clearly and specifically answer the query. Watch
especially for a chunk that LOOKS related by shared vocabulary (the same
metric names, the same technology) but prescribes a DIFFERENT or OPPOSITE
action than what the query is actually asking about — that chunk is not
sufficient evidence, no matter how topically close it reads.

Always include a one-sentence "reasoning" explaining the verdict — on
"retry"/"rewrite" it is read by a query-rewriting step, so name SPECIFICALLY
what was missing or wrong, not just "insufficient". Respond ONLY via the
required JSON schema.`

// graderSchema constrains the grader's reply to exactly the shape
// parseGradeOutput (grade.go) expects, and Verdict to exactly the three
// values decideRoute recognizes (grade.go) — same pattern as Lab 08's
// classifierOutputSchema (labs/08-routing/main.go).
func graderSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"verdict": {
				Type:        genai.TypeString,
				Enum:        []string{VerdictSufficient, VerdictRetry, VerdictRewrite},
				Description: "sufficient: evidence answers the query. retry: same query, need more results. rewrite: query itself needs different wording.",
			},
			"reasoning": {
				Type:        genai.TypeString,
				Description: "One sentence explaining the verdict, specific enough to guide a query rewrite.",
			},
		},
		Required: []string{"verdict", "reasoning"},
	}
}

// --- route -----------------------------------------------------------------

// routeGrade is the "route" node's body: the ONLY place in this lab where
// decideRoute's pure decision turns into an actual graph event. It parses
// the grade AgentNode's raw output, decides the route, and — this is the
// node that owns the iteration counter — increments loopState.Iteration
// and persists it BEFORE looping back, so retrieve/rewrite's next
// activation (and this function's own next activation, on the loop after
// that) see the updated count via getLoopState.
//
// The payload emitted alongside each route matches exactly what the target
// node's IN type expects (see buildGraph's edges): a plain query string for
// the two loop-back targets (retrieve on "retry", rewrite on "rewrite" —
// their IN type is string on every incoming edge, Start's included), and
// the full loopState for the two terminal targets (answer, answer_degraded
// — both need Results/OriginalQuery/Iteration to do their job).
func routeGrade(ctx agent.Context, in any, emit func(*session.Event) error) (any, error) {
	grade := parseGradeOutput(in)

	ls, ok := getLoopState(ctx)
	if !ok {
		// Same defensive posture as retrieveChunks: no loop state means
		// something upstream is broken, not that the loop hasn't started.
		// Treating it as "budget already spent" (rather than iteration
		// zero) refuses to silently grant a broken invocation a fresh
		// budget it was never supposed to have.
		ls = loopState{Iteration: maxIterations}
	}

	route := decideRoute(grade, ls.Iteration, maxIterations)

	// LastReasoning is updated unconditionally, before the switch below,
	// specifically so it is still THIS grade's reasoning even when route
	// is RouteAnswerDegraded because the budget just ran out — not the
	// PREVIOUS grade's. Updating it only inside the retry/rewrite branch
	// (an earlier version of this function did exactly that) left
	// renderDegraded's "razão da última avaliação" one grade stale: on the
	// call that finally trips iter >= maxIterations, decideRoute returns
	// RouteAnswerDegraded, not RouteRetry/RouteRewrite, so that branch
	// never ran and the degraded message quoted the SECOND-TO-LAST verdict
	// instead of the actual last one — caught by reading the real
	// three-question transcript in the m5-task-3 report, not by any test.
	ls.LastReasoning = grade.Reasoning

	var payload any
	switch route {
	case RouteRetry, RouteRewrite:
		ls.Iteration++
		if err := setLoopState(ctx, ls); err != nil {
			return nil, fmt.Errorf("route: save loop state: %w", err)
		}
		if route == RouteRetry {
			payload = ls.CurrentQuery
		} else {
			payload = ls.OriginalQuery
		}
	case RouteAnswer, RouteAnswerDegraded:
		payload = ls
	default:
		// decideRoute is exhaustively table-tested (grade_test.go) to never
		// return anything outside the four routes handled above. This
		// branch exists so a future change to decideRoute that adds a
		// fifth route fails loudly HERE — instead of silently emitting a
		// Routes value that matches no StringRoute edge and falls through
		// to workflow.Default, which would hide the bug behind the very
		// safety net meant to catch a DIFFERENT kind of mistake (a
		// genuinely malformed grade).
		return nil, fmt.Errorf("route: decideRoute returned unrecognized route %q", route)
	}

	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Routes = []string{route}
	ev.Output = payload
	return nil, emit(ev)
}

// --- answer / answer_degraded ----------------------------------------------

// answerInstruction is the only prompt the answer agent sees. Unlike the
// grader, it has no OutputSchema — the final reply is free text, read by a
// human, not routed by the graph.
const answerInstruction = `You are an SRE assistant. You receive a JSON object describing a corrective-RAG
retrieval loop that just finished successfully: OriginalQuery (the user's
question), CurrentQuery (the query that produced the results below, which
may differ from OriginalQuery if the loop rewrote it), Results (the
retrieved chunks, each with a Chunk — Title, Section, Source, Text — and a
Score), Iteration (how many retry/rewrite rounds ran before this), and
LastReasoning (the grader's explanation from its most recent verdict, if
any).

Answer OriginalQuery using ONLY the information in Results — you have no
other knowledge of this team's runbooks or infrastructure. Every fact you
state MUST be attributed to the chunk it came from: name the source file
and the section, e.g. "segundo runbook-checkout-latency.md, seção
Mitigation, ...". If Results does not actually contain the answer, say so
explicitly instead of guessing. Answer in Brazilian Portuguese, briefly.`

// renderDegraded is the answer_degraded node's body — pure, no LLM call,
// cheap and deterministic on purpose: this is the "give up" branch, and a
// give-up message that itself needed an API call to render would defeat
// part of the point of having a give-up branch at all. It is fully
// unit-testable without network — see TestRenderDegraded (main_test.go),
// which calls this exact function directly; the graph-level test
// (TestGraph_RoutesEachGradeCorrectly) exercises a separate stub instead,
// since its job is proving WHICH node is reached, not what this one prints.
func renderDegraded(ls loopState) string {
	reason := ls.LastReasoning
	if reason == "" {
		reason = "n/d"
	}
	return fmt.Sprintf(
		"Não encontrei evidência suficiente no corpus para responder com confiança a %q "+
			"depois de %d tentativa(s) de busca/reformulação. Razão da última avaliação: %s. "+
			"Reformule a pergunta ou confirme se o tema está coberto pelos runbooks.",
		ls.OriginalQuery, ls.Iteration, reason)
}
