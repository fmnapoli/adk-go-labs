// Exercício 3 do Lab 10 — de propósito quebrado.
//
// A pergunta do exercício: rode o MESMO nó filho duas vezes sem
// workflow.WithRunID. O que colide, e o que se observa?
//
// # A resposta ingênua — e por que ela está incompleta
//
// A suposição óbvia é "a segunda chamada bate na primeira: mesmo runID,
// erro ou dado sobrescrito". Rodando de verdade DENTRO DE UMA SÓ ativação
// do dynamic node (o caso mais simples: um `for` chamando RunNode(mesmoNó,
// ...) duas vezes seguidas, sem HITL, sem retry), essa suposição está
// ERRADA — nada colide. dynamicSubScheduler.resolveRunID
// (reference/adk-go/workflow/dynamic_scheduler.go:457-468) mantém um
// contador AUTOMÁTICO por nome de filho (runCountByChild), incrementado sob
// mutex a cada chamada: a primeira chamada a RunNode(restartNode, ...)
// recebe runID "1", a segunda recebe "2" — childPath
// "responder/restart@1" e "responder/restart@2", dois eventos distintos,
// zero colisão. O Lab 10's main.go (../../main.go) prova isso na prática:
// o nó "check" roda duas vezes por plano de outage (RunTag "pre"/"post"),
// e TestGraph_WithRunID_SameChildTwiceDistinctIdentity
// (../../plan_test.go) confirma que os dois caminhos NUNCA colidiriam
// mesmo se WithRunID fosse removido — o contador automático já garante
// unicidade dentro de uma ativação.
//
// # Onde a colisão acontece de verdade
//
// A colisão real não está em "chamar duas vezes na mesma ativação" — está
// em "a MESMA posição (mesmo nome de filho, MESMA contagem de chamada)
// aparecer em DUAS ativações diferentes do dynamic node, dentro da mesma
// invocation". Isso acontece sempre que o PRÓPRIO dynamic node é
// re-executado do zero dentro de uma invocação — o caso mais comum é
// workflow.NodeConfig.RetryConfig: se o corpo do DynamicFn falhar (por
// QUALQUER motivo, nem precisa ser o RunNode em si), o motor chama Run()
// de novo, do zero. dynamicNode.Run (dynamic_node.go:100-109) cria um
// dynamicSubScheduler NOVO a cada chamada — o contador
// (runCountByChild) volta a zero. rehydrateCache
// (dynamic_scheduler.go:160-182), porém, escaneia o HISTÓRICO da MESMA
// invocation_id e repovoa resultByPath por childPath — então a SEGUNDA
// ativação, chamando RunNode(restartNode, ...) sem WithRunID, recebe de
// novo runID "1" (o contador reiniciou), childPath
// "responder/restart@1" — o MESMO path que a PRIMEIRA ativação já
// preencheu com sucesso. rehydrateCache acha esse evento antigo e
// devolve o valor em cache SEM rodar restartNode de novo
// (dynamic_scheduler.go:251-254, "Cached (WithRunID replay): the child
// already ran"). O nó "restart" nunca soube que devia rodar de novo — o
// resultado da PRIMEIRA tentativa foi reciclado silenciosamente na
// segunda.
//
// # Rodando este arquivo de verdade
//
//	echo "auth-gateway" | go run ./labs/10-dynamic-nodes/solucao/exercicio-3-quebrado console
//
// Saída real observada (RetryConfig força exatamente 2 ativações — a
// primeira sempre retorna um erro simulado, imitando "algum outro passo do
// playbook falhou de forma transitória e o dynamic node inteiro foi
// re-tentado"):
//
//	Agent -> activation #1: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
//	activation #2: RunNode(restart) fix=false devolveu "restart real-execution #1 for auth-gateway"
//	BROKEN: dynamic node activated 2 time(s) this invocation, "restart" only executed for real 1 time(s) — restart real-execution #1 for auth-gateway
//
// A repetição "real-execution #1" nas duas ativações é a prova:
// restartNode nunca rodou de novo, apesar do motor ter chamado o corpo do
// dynamic node duas vezes. Um operador lendo só "o playbook foi
// re-tentado" concluiria, errado, que o restart físico aconteceu duas
// vezes.
//
// # Como consertar
//
// workflow.WithRunID precisa de um identificador que MUDE entre
// ativações quando a intenção é "refaça o efeito colateral a cada
// tentativa" — não o RunTag fixo que ../../main.go usa (esse é
// deliberadamente estável, porque lá cada RunTag representa uma posição
// LÓGICA fixa dentro de UM plano, não uma tentativa). Este arquivo aceita
// FIX=1 para aplicar exatamente esse conserto — WithRunID amarrado ao
// número da ativação — sem precisar de um segundo binário:
//
//	echo "auth-gateway" | FIX=1 go run ./labs/10-dynamic-nodes/solucao/exercicio-3-quebrado console
//
//	Agent -> activation #1: RunNode(restart) fix=true devolveu "restart real-execution #1 for auth-gateway"
//	activation #2: RunNode(restart) fix=true devolveu "restart real-execution #2 for auth-gateway"
//	FIXED: dynamic node activated 2 time(s) this invocation, "restart" actually executed for real 2 time(s) — restart real-execution #2 for auth-gateway
//
// Com FIX=1, cada tentativa ganha um childPath genuinamente novo
// ("restart@attempt-1", "restart@attempt-2") e restartNode volta a rodar
// a cada retry — "real-execution #2" na segunda ativação, não mais #1.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"sync/atomic"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

func main() {
	ctx := context.Background()

	// FIX=1 aplica o conserto descrito no comentário de pacote acima:
	// workflow.WithRunID amarrado ao número da ativação, para comparar as
	// duas saídas sem precisar de um segundo arquivo. Ausente (padrão),
	// roda a versão quebrada. Ver solucao/README.md para as duas
	// transcrições lado a lado.
	fix := os.Getenv("FIX") == "1"

	// restartReal conta ativações DE VERDADE do nó "restart" — só
	// incrementa quando o corpo da função realmente executa (nunca num
	// cache hit do dynamicSubScheduler).
	var restartReal int32
	restartNode := workflow.NewFunctionNode("restart", func(_ agent.Context, service string) (string, error) {
		n := atomic.AddInt32(&restartReal, 1)
		return fmt.Sprintf("restart real-execution #%d for %s", n, service), nil
	}, workflow.NodeConfig{})

	// activation conta quantas vezes o CORPO do dynamic node rodou nesta
	// invocation — cada retry do motor chama Run() de novo, do zero.
	var activation int32
	responder := workflow.NewDynamicNode[string, string]("responder",
		func(ctx agent.Context, service string, _ func(*session.Event) error) (string, error) {
			act := atomic.AddInt32(&activation, 1)

			// QUEBRADO DE PROPÓSITO (a menos que FIX=1): sem
			// workflow.WithRunID, o contador automático dá "restart@1"
			// nesta ativação — e também na PRÓXIMA (o contador reinicia a
			// cada Run() novo), colidindo com o childPath que a ativação
			// anterior já preencheu. Com FIX=1, o id muda a cada tentativa
			// e a colisão desaparece.
			var opts []workflow.RunNodeOption
			if fix {
				opts = append(opts, workflow.WithRunID(fmt.Sprintf("attempt-%d", act)))
			}
			out, err := workflow.RunNode[string](ctx, restartNode, service, opts...)
			if err != nil {
				return "", fmt.Errorf("restart: %w", err)
			}
			fmt.Fprintf(os.Stderr, "activation #%d: RunNode(restart) fix=%v devolveu %q\n", act, fix, out)

			// Falha simulada só na primeira ativação — imita "algum outro
			// passo real do playbook falhou de forma transitória", forçando
			// o motor a re-tentar o dynamic node inteiro.
			if act == 1 {
				return "", fmt.Errorf("simulated transient failure on activation #1 (some other step failed)")
			}

			label := "BROKEN"
			verb := "only"
			if fix {
				label = "FIXED"
				verb = "actually"
			}
			return fmt.Sprintf(
				"%s: dynamic node activated %d time(s) this invocation, \"restart\" %s executed for real %d time(s) — %s",
				label, act, verb, atomic.LoadInt32(&restartReal), out,
			), nil
		},
		workflow.NodeConfig{
			RetryConfig: &workflow.RetryConfig{
				MaxAttempts:   2,
				InitialDelay:  0,
				MaxDelay:      0,
				BackoffFactor: 1,
				Jitter:        0,
				ShouldRetry:   func(error) bool { return true },
			},
		},
	)

	root, err := workflowagent.New(workflowagent.Config{
		Name:        "exercicio3_missing_run_id",
		Description: "Exercício 3: RunNode chamado sem WithRunID através de um retry do próprio dynamic node.",
		Edges:       workflow.Chain(workflow.Start, responder),
	})
	if err != nil {
		log.Fatalf("workflowagent.New falhou: %v", err)
	}

	config := &launcher.Config{AgentLoader: agent.NewSingleLoader(root)}
	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "run failed: %v\n\n%s\n", err, l.CommandLineSyntax())
		os.Exit(1)
	}
}
