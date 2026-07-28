// Solução do exercício 2 do Lab 02 — Instructions e structured output.
//
// Rode antes de ler o resto do arquivo (a explicação vem depois de main).
//
//	go run ./labs/02-instructions-output/solucao/exercicio-2-quebrado console
//	# depois, para ver o request de verdade:
//	OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT=true \
//	  go run ./labs/02-instructions-output/solucao/exercicio-2-quebrado console
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// Este arquivo é intencionalmente um solucao/ standalone: repete o setup do
// lab (labkit, a tool de timeline, o schema) em vez de importar labs/02, para
// que continue compilando e rodando sozinho mesmo se o lab principal mudar.

type timelineArgs struct {
	Service string `json:"service" jsonschema:"Service name to fetch the deploy and alert timeline for"`
}

type timelineEvent struct {
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

type timelineResult struct {
	Service string          `json:"service"`
	Events  []timelineEvent `json:"events"`
	Found   bool            `json:"found"`
}

var timelines = map[string]timelineResult{
	"checkout-api": {
		Service: "checkout-api",
		Found:   true,
		Events: []timelineEvent{
			{At: "2026-07-27T13:02Z", Kind: "deploy", Detail: "v2.14.0 rolled out to 100% (adds cart lookup by user_id)"},
			{At: "2026-07-27T13:11Z", Kind: "alert", Detail: "p99 latency 200ms -> 3.1s"},
			{At: "2026-07-27T13:14Z", Kind: "alert", Detail: "checkout error rate 0.2% -> 4.2%"},
			{At: "2026-07-27T13:20Z", Kind: "metric", Detail: "postgres seq_scan on table cart up 40x"},
		},
	},
}

// incidentReportSchema — cópia de labs/02-instructions-output/schema.go.
func incidentReportSchema() *genai.Schema {
	return &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"title": {
				Type:        genai.TypeString,
				Description: "One-line incident title, imperative and specific. Max 80 chars.",
			},
			"severity": {
				Type:        genai.TypeString,
				Enum:        []string{"SEV1", "SEV2", "SEV3", "SEV4"},
				Description: "SEV1 = full outage of a critical path; SEV2 = severe degradation; SEV3 = partial or contained impact; SEV4 = cosmetic or internal only.",
			},
			"service": {
				Type:        genai.TypeString,
				Description: "Name of the primary affected service, exactly as the user named it.",
			},
			"summary": {
				Type:        genai.TypeString,
				Description: "Two or three sentences: what broke, observed impact, and when it started.",
			},
			"suspectedCause": {
				Type:        genai.TypeString,
				Description: "Most likely cause given the evidence. Say 'unknown' rather than inventing one.",
			},
			"nextSteps": {
				Type:        genai.TypeArray,
				Items:       &genai.Schema{Type: genai.TypeString},
				Description: "Ordered, concrete remediation actions. Each item is a single action.",
			},
		},
		Required: []string{"title", "severity", "service", "summary", "suspectedCause", "nextSteps"},
	}
}

func main() {
	ctx := context.Background()
	model := labkit.MustModel(ctx)

	timelineTool, err := functiontool.New(functiontool.Config{
		Name:        "get_incident_timeline",
		Description: "Returns the ordered deploy, alert and metric events for a service during the current incident window.",
	}, func(_ agent.Context, args timelineArgs) (timelineResult, error) {
		t, ok := timelines[args.Service]
		if !ok {
			return timelineResult{Service: args.Service, Found: false}, nil
		}
		return t, nil
	})
	if err != nil {
		log.Fatalf("failed to create get_incident_timeline tool: %v", err)
	}

	// O agente único: OutputSchema E Tools no mesmo Config. É exatamente o
	// que o doc comment de llmagent.go:309-311 diz que não deveria ser
	// possível.
	single, err := llmagent.New(llmagent.Config{
		Name:        "incident_reporter_single",
		Model:       model,
		Description: "Investigates an incident and returns a validated IncidentReport JSON, in one agent.",
		Instruction: "You are an SRE investigating a live incident. " +
			"Call get_incident_timeline for the affected service before answering. " +
			"If the timeline returns found=false, still return a JSON report with severity SEV4, " +
			"service set to the name the user gave, and say so in summary and suspectedCause. " +
			"Produce the final IncidentReport JSON. Keep string fields in Brazilian Portuguese.",
		Tools:        []tool.Tool{timelineTool},
		OutputSchema: incidentReportSchema(),
	})
	if err != nil {
		log.Fatalf("failed to create incident_reporter_single: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(single)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}

// O que acontece: FUNCIONA.
//
// A construção do agente não falha (o doc comment de OutputSchema em
// llmagent.go:309-311 — "agent can only reply and cannot use any tools" — não
// é o que o v2.1.0 implementa) e a chamada à API não falha com um 400.
//
// O motivo, verificado em internal/llminternal/outputschema_processor.go:
// como este agente roda com o modelo padrão do lab (ADK_LAB_MODEL/
// "gemini-flash-latest") pela API do Gemini (não Vertex AI), needOutputSchemaProcessor
// (outputschema_processor.go:98-110) dá true — há Tools E o modelo precisa do
// processor (googlellm.NeedsOutputSchemaProcessor, variant.go:100-105: a
// combinação OutputSchema+tools só é nativa em Vertex AI com Gemini 2.0+; a
// API do Gemini nunca suporta a combinação nativamente). Isso faz o ADK:
//
//  1. NÃO setar ResponseSchema/ResponseMIMEType no request
//     (basic_processor.go:53 pula porque needOutputSchemaProcessor é true);
//  2. instalar uma tool sintética extra, "set_model_response", cujos
//     parâmetros SÃO o *genai.Schema do OutputSchema
//     (outputschema_processor.go:55, setModelResponseTool.Declaration);
//  3. acrescentar uma instrução extra ao prompt mandando o modelo usar
//     set_model_response para a resposta final, depois de usar as outras
//     tools que precisar (outputschema_processor.go:33-38, instructionForProcessor).
//
// Rodando com OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT=true dá pra
// ver isso no request: get_incident_timeline aparece do jeito normal, mas a
// resposta final do modelo não é um bloco de texto — é uma FunctionCall para
// set_model_response com os campos do IncidentReport como argumentos. O ADK
// intercepta essa function call (outputschema_processor.go:
// retrieveStructuredModelResponse), valida contra o schema
// (utils.ValidateMapOnSchema, chamado em setModelResponseTool.Run) e
// devolve o JSON como se fosse a resposta final do agente — o chamador não
// vê diferença nenhuma no formato da saída.
//
// Então "funciona" custa um turno de function-calling a mais (uma chamada de
// modelo inteira só para converter texto em set_model_response) e uma
// instrução extra competindo com a Instruction do agente pela atenção do
// modelo — a mesma instrução, palavra por palavra, para QUALQUER OutputSchema
// que o ADK precise empurrar por esse caminho.
//
// Por isso o lab principal ainda separa em dois agentes mesmo sabendo que o
// workaround existe: um agente que investiga E formata tem duas funções
// objetivo competindo no mesmo prompt (investigar bem vs. preencher o schema
// certo), é mais difícil de avaliar quando algo dá errado (falhou a análise
// ou o formato?), e amarra as duas tarefas ao mesmo modelo — quando o
// formatador, sozinho, é barato o bastante para rodar num modelo menor.
// set_model_response não é proibido; é um workaround com custo, e separar em
// dois agentes evita pagar esse custo em vez de confiar que ele nunca vai
// doer.
