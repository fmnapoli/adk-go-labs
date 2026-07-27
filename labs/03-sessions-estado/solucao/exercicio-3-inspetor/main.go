// Solução do exercício 3 do Lab 03 — Sessions e estado.
//
// Programa standalone, sem agente e sem LLM: abre o mesmo arquivo SQLite que
// labs/03-sessions-estado grava com ADK_LAB_SESSION=sqlite, usa só
// session.Service.List e session.Service.Get — a mesma interface que o
// agente usa por baixo — para listar as sessões gravadas, imprimir os
// eventos de cada uma em ordem e mostrar o state final.
//
//	go run ./labs/03-sessions-estado/solucao/exercicio-3-inspetor [db-path]
//
// Sem argumento, olha ./data/sessions.db (o path default do lab). List
// exige AppName/UserID (reference/adk-go/session/service.go:78-81 — não há
// "listar tudo" no Service); este programa tenta as duas combinações que
// labs/03-sessions-estado/main.go realmente usa: "console_app"/"console_user"
// (modo `console`, hardcoded dentro do próprio console launcher —
// reference/adk-go/cmd/launcher/console/console.go:88) e
// "sessions_lab_resume"/"sre_user" (modo `resume`, definido em main.go).
//
// Este arquivo é intencionalmente um solucao/ standalone: não importa
// labs/03-sessions-estado, para continuar compilando e rodando sozinho
// mesmo que o lab principal mude (mesmo espírito das soluções dos Labs 01 e
// 02 — ver labs/01-tools/solucao/README.md).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/session/database"
)

// scope é a dupla AppName/UserID que o Service.List exige.
type scope struct {
	appName string
	userID  string
}

var knownScopes = []scope{
	{appName: "console_app", userID: "console_user"},
	{appName: "sessions_lab_resume", userID: "sre_user"},
}

func main() {
	dbPath := "./data/sessions.db"
	if len(os.Args) > 1 {
		dbPath = os.Args[1]
	}

	// Logger silencioso: o probe de app_states/user_states do GORM loga
	// "record not found" em Error por padrão, mesmo quando isso é esperado
	// (este lab nunca grava state de app/usuário). Ver o mesmo ajuste em
	// labs/03-sessions-estado/main.go.
	quietGorm := &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)}
	svc, err := database.NewSessionService(sqlite.Open(dbPath), quietGorm)
	if err != nil {
		log.Fatalf("failed to open %s: %v", dbPath, err)
	}

	ctx := context.Background()
	found := 0
	for _, sc := range knownScopes {
		listResp, err := svc.List(ctx, &session.ListRequest{AppName: sc.appName, UserID: sc.userID})
		if err != nil {
			log.Fatalf("List(app=%s, user=%s): %v", sc.appName, sc.userID, err)
		}
		if len(listResp.Sessions) == 0 {
			continue
		}
		found += len(listResp.Sessions)
		fmt.Printf("=== app=%q user=%q — %d sessão(ões) ===\n", sc.appName, sc.userID, len(listResp.Sessions))
		for _, s := range listResp.Sessions {
			printSession(ctx, svc, sc, s.ID())
		}
	}
	if found == 0 {
		fmt.Printf("nenhuma sessão encontrada em %s para as combinações app/user conhecidas — "+
			"rode o lab com ADK_LAB_SESSION=sqlite primeiro.\n", dbPath)
		os.Exit(1)
	}
}

// printSession usa só Service.Get — a mesma chamada que o runner faz antes
// de cada turno — para buscar a sessão, e imprime seus eventos, em ordem, e
// o state final.
func printSession(ctx context.Context, svc session.Service, sc scope, sessionID string) {
	getResp, err := svc.Get(ctx, &session.GetRequest{AppName: sc.appName, UserID: sc.userID, SessionID: sessionID})
	if err != nil {
		log.Fatalf("Get(%s): %v", sessionID, err)
	}
	sess := getResp.Session

	fmt.Printf("\n--- sessão %s (última atualização %s) ---\n",
		sess.ID(), sess.LastUpdateTime().Format(time.RFC3339))

	fmt.Println("eventos, em ordem:")
	i := 0
	for ev := range sess.Events().All() {
		i++
		text := ""
		if ev.Content != nil {
			for _, p := range ev.Content.Parts {
				text += p.Text
			}
		}
		fmt.Printf("  [%d] author=%-18s stateDelta=%v texto=%q\n", i, ev.Author, ev.Actions.StateDelta, text)
	}

	fmt.Println("state final:")
	for k, v := range sess.State().All() {
		fmt.Printf("  %s = %#v (%T)\n", k, v, v)
	}
}
