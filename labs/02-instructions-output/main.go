// Lab 02 — Instructions e structured output.
//
// Duas ideias:
//
//  1. Instruction é um template. {chave} é resolvido contra o session state em
//     runtime; {chave?} torna a resolução opcional. Se a chave não existe e
//     você não usou "?", o agente falha. (O state em si é o Lab 03.)
//
//  2. OutputSchema faz o agente responder JSON validado contra um
//     *genai.Schema — e muda como o ADK monta o request.
//
//     O comentário em llmagent.go:309-311 diz que OutputSchema desabilita
//     tools. Isso NÃO é o que o v2.1.0 faz. O caminho real, em
//     internal/llminternal/basic_processor.go:53 e
//     internal/llminternal/outputschema_processor.go:98-110:
//
//       OutputSchema, sem tools ......... ResponseSchema nativo
//       OutputSchema + tools, Gemini API  tool sintética set_model_response
//       OutputSchema + tools, Vertex AI
//         com gemini-N.N (N>=2) ......... ResponseSchema nativo
//       Mode = ModeTask ................. schema vai pelos args de finish_task
//
//     Ainda assim, o padrão que este lab ensina é separar em dois agentes:
//     um investiga com tools e prosa livre, outro estrutura. Não porque o
//     framework obriga, mas porque um agente com um trabalho só é mais fácil
//     de avaliar, versionar e trocar de modelo. O exercício 2 te faz medir
//     essa diferença em vez de acreditar nela.
//
//	go run ./labs/02-instructions-output console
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

	"github.com/fmnapoli/adk-go-labs/internal/labkit"
)

// timelineArgs/timelineResult é a tool do investigador: os eventos brutos que
// ele precisa para escrever a prosa que o estruturador vai formatar.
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

	// Agente 1 — investiga. Tem tool, escreve prosa livre. Sem OutputSchema.
	//
	// OutputKey grava o texto final no session state sob "investigation", o
	// que permite ao próximo agente referenciá-lo por template. O mecanismo é
	// o assunto do Lab 03; aqui ele só mostra por que a separação em dois
	// agentes é prática.
	investigator, err := llmagent.New(llmagent.Config{
		Name:        "investigator",
		Model:       model,
		Description: "Investigates an incident using the timeline tool and writes a free-form analysis.",
		Instruction: "You are an SRE investigating a live incident. " +
			"Call get_incident_timeline for the affected service before analysing anything. " +
			"Write a short free-form analysis: what broke, the observed impact, when it started, " +
			"and the most likely cause given the timeline. " +
			"If the timeline returns found=false, say so and stop. " +
			"Do not output JSON. Write in Brazilian Portuguese.",
		Tools:     []tool.Tool{timelineTool},
		OutputKey: "investigation",
	})
	if err != nil {
		log.Fatalf("failed to create investigator: %v", err)
	}

	// Agente 2 — estrutura. Sem tools, com OutputSchema. Como não há tools,
	// needOutputSchemaProcessor é false e o ADK usa ResponseSchema nativo:
	// o caminho mais barato e mais confiável.
	//
	// ModeSingleTurn: completa a tarefa e devolve o controle sem conversar
	// com o usuário — exatamente o que um formatador deve fazer.
	//
	// A Instruction usa {investigation?} — o "?" evita que o agente exploda
	// quando a chave ainda não existe no state (por exemplo, se o usuário
	// invocar o estruturador direto).
	structurer, err := llmagent.New(llmagent.Config{
		Name:         "report_structurer",
		Model:        model,
		Description:  "Turns a free-form incident analysis into a validated IncidentReport JSON.",
		Mode:         llmagent.ModeSingleTurn,
		OutputSchema: incidentReportSchema(),
		Instruction: "Convert the incident analysis below into the required JSON structure. " +
			"Do not add facts that are not in the analysis; if the cause is not stated, use \"unknown\". " +
			"Keep the free-form text's language (Brazilian Portuguese) in the string fields.\n\n" +
			"ANALYSIS:\n{investigation?}",
	})
	if err != nil {
		log.Fatalf("failed to create report_structurer: %v", err)
	}

	// Root coordena. investigator (Mode default = chat) é alcançado por
	// transfer_to_agent, que o ADK injeta automaticamente — a mecânica
	// completa é o Lab 16. report_structurer (Mode: ModeSingleTurn) NÃO
	// entra nessa lista: agentes ModeSingleTurn/ModeTask são excluídos de
	// transfer_to_agent (internal/llminternal/agent_transfer.go,
	// isUntransferableMode) e viram uma tool comum instalada automaticamente
	// no root (installTaskTools em llmagent.go, via
	// internal/workflowinternal/single_turn_tool.go). Na prática o root
	// "chama" report_structurer como qualquer outra function tool — a
	// Instruction abaixo fala em "transferir" pelos dois porque é assim que
	// o desenho aparenta do ponto de vista do prompt, mas o mecanismo por
	// baixo dos dois sub-agentes é diferente.
	root, err := llmagent.New(llmagent.Config{
		Name:      "incident_reporter",
		Model:     model,
		SubAgents: []agent.Agent{investigator, structurer},
		Instruction: "You coordinate incident reporting. " +
			"First transfer to investigator to analyse the incident. " +
			"Once the analysis exists, transfer to report_structurer to produce the final JSON. " +
			"Present the JSON to the user verbatim, without commentary.",
	})
	if err != nil {
		log.Fatalf("failed to create root agent: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
