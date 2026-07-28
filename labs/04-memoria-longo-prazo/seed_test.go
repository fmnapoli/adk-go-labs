package main

import (
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/memory"
	"google.golang.org/adk/v2/session"
)

// validSeverities é o conjunto aceito para PastIncident.Severity. Mantido
// aqui (em vez de dentro de seed.go) porque só o teste precisa dele.
var validSeverities = map[string]bool{
	"SEV1": true,
	"SEV2": true,
	"SEV3": true,
	"SEV4": true,
}

// TestPastIncidentsFixture_FieldsComplete garante que nenhum incidente do
// fixture tem campo vazio. O fixture é dado de teste: se alguém adicionar um
// incidente pela metade (por exemplo, esquecer a Resolution), a busca por
// palavras (memory/inmemory.go:162 extractWords) fica silenciosamente pior —
// menos palavras indexadas, menos chance de match — sem que nada quebre em
// tempo de execução. Este teste torna esse tipo de esquecimento um FAIL.
func TestPastIncidentsFixture_FieldsComplete(t *testing.T) {
	if len(pastIncidents) < 5 {
		t.Fatalf("len(pastIncidents) = %d, want >= 5", len(pastIncidents))
	}
	if len(pastIncidents) > 8 {
		t.Fatalf("len(pastIncidents) = %d, want <= 8", len(pastIncidents))
	}

	for i, inc := range pastIncidents {
		if inc.Service == "" {
			t.Errorf("pastIncidents[%d].Service is empty", i)
		}
		if inc.Severity == "" {
			t.Errorf("pastIncidents[%d].Severity is empty", i)
		}
		if inc.Summary == "" {
			t.Errorf("pastIncidents[%d].Summary is empty", i)
		}
		if inc.Resolution == "" {
			t.Errorf("pastIncidents[%d].Resolution is empty", i)
		}
	}
}

// TestPastIncidentsFixture_SeverityKnown garante que toda Severity pertence
// ao conjunto SEV1..SEV4 — o mesmo vocabulário usado no Lab 03.
func TestPastIncidentsFixture_SeverityKnown(t *testing.T) {
	for i, inc := range pastIncidents {
		if !validSeverities[inc.Severity] {
			t.Errorf("pastIncidents[%d].Severity = %q, want one of SEV1..SEV4", i, inc.Severity)
		}
	}
}

// TestPastIncidentsFixture_ServicesRepeat garante que a busca tem o que
// discriminar: pelo menos um Service aparece em 2+ incidentes com
// Resolution diferente. Sem isso, o exercício 3 (mesma palavra-chave,
// resultados que precisam ser desambiguados) não tem como acontecer.
func TestPastIncidentsFixture_ServicesRepeat(t *testing.T) {
	bySvc := map[string][]string{}
	for _, inc := range pastIncidents {
		bySvc[inc.Service] = append(bySvc[inc.Service], inc.Resolution)
	}

	found := false
	for svc, resolutions := range bySvc {
		if len(resolutions) < 2 {
			continue
		}
		if resolutions[0] != resolutions[1] {
			found = true
			t.Logf("service %q repeats with distinct resolutions", svc)
		}
	}
	if !found {
		t.Fatal("no service repeats across incidents with distinct resolutions")
	}
}

// TestIncidentToSession verifica o que realmente importa para
// memory.InMemoryService.AddSessionToMemory: cada evento carrega
// event.LLMResponse.Content com Parts[].Text não vazio (é isso que
// extractWords tokeniza — memory/inmemory.go:67-74), o autor é um valor
// coerente ("user" ou "model" — os únicos papéis que este lab produz), e o
// texto concatenado de todos os eventos contém o nome do serviço e ao menos
// uma palavra distintiva da resolução. Isso é o que garante que uma busca
// por essas palavras (exercício 1) realmente encontra o incidente.
func TestIncidentToSession(t *testing.T) {
	ctx := t.Context()
	svc := session.InMemoryService()

	for _, inc := range pastIncidents {
		inc := inc
		t.Run(inc.Service+"/"+inc.Severity, func(t *testing.T) {
			s, err := incidentToSession(ctx, svc, "memory_lab_test", "sre_user", inc)
			if err != nil {
				t.Fatalf("incidentToSession(%+v) error = %v", inc, err)
			}
			if s == nil {
				t.Fatal("incidentToSession returned nil session")
			}
			if s.Events().Len() == 0 {
				t.Fatal("session has zero events; AddSessionToMemory has nothing to index")
			}

			var texts []string
			for ev := range s.Events().All() {
				if ev.Author != genai.RoleUser && ev.Author != genai.RoleModel {
					t.Errorf("event author = %q, want %q or %q", ev.Author, genai.RoleUser, genai.RoleModel)
				}
				if ev.Content == nil {
					t.Errorf("event author=%q has nil LLMResponse.Content; AddSessionToMemory skips it entirely", ev.Author)
					continue
				}
				for _, part := range ev.Content.Parts {
					if part.Text == "" {
						t.Errorf("event author=%q has an empty Part.Text", ev.Author)
						continue
					}
					texts = append(texts, part.Text)
				}
			}

			all := strings.ToLower(strings.Join(texts, " "))

			if !strings.Contains(all, strings.ToLower(inc.Service)) {
				t.Errorf("concatenated event text does not contain service %q:\n%s", inc.Service, all)
			}

			resolutionWord := distinctiveWord(t, inc.Resolution)
			if !strings.Contains(all, strings.ToLower(resolutionWord)) {
				t.Errorf("concatenated event text does not contain resolution word %q:\n%s", resolutionWord, all)
			}
		})
	}
}

// TestIncidentToSession_IndexedByMemoryService fecha o loop até o ponto que
// o lab realmente ensina: a sessão sintética, uma vez passada por
// AddSessionToMemory, fica de fato buscável por memory.Service.SearchMemory
// — usando o nome do serviço como query — e uma query sem nenhuma palavra em
// comum com o corpus não acha nada. É a prova, em código, do "match por
// palavras, não semântico" que memory/inmemory.go:162 (extractWords) e
// memory/inmemory.go:143 (checkMapsIntersect) implementam.
func TestIncidentToSession_IndexedByMemoryService(t *testing.T) {
	ctx := t.Context()
	sessionSvc := session.InMemoryService()
	memSvc := memory.InMemoryService()

	const appName, userID = "memory_lab_test", "sre_user"

	inc := pastIncidents[0]
	s, err := incidentToSession(ctx, sessionSvc, appName, userID, inc)
	if err != nil {
		t.Fatalf("incidentToSession error = %v", err)
	}
	if err := memSvc.AddSessionToMemory(ctx, s); err != nil {
		t.Fatalf("AddSessionToMemory error = %v", err)
	}

	// Query pelo nome do serviço: palavra literalmente presente no evento
	// gerado por incidentToSession, portanto deve casar.
	resp, err := memSvc.SearchMemory(ctx, &memory.SearchRequest{
		Query: inc.Service, AppName: appName, UserID: userID,
	})
	if err != nil {
		t.Fatalf("SearchMemory(%q) error = %v", inc.Service, err)
	}
	if len(resp.Memories) == 0 {
		t.Errorf("SearchMemory(%q) = 0 memories, want >= 1 (service name is a literal word in the seeded session)", inc.Service)
	}

	// Query sem nenhuma palavra em comum com o corpus: nenhuma dessas
	// palavras foi escrita em nenhum PastIncident, então o match por
	// palavras não tem nada para casar.
	const noOverlapQuery = "xyzzy-nonexistent-vocabulary-plugh"
	resp, err = memSvc.SearchMemory(ctx, &memory.SearchRequest{
		Query: noOverlapQuery, AppName: appName, UserID: userID,
	})
	if err != nil {
		t.Fatalf("SearchMemory(%q) error = %v", noOverlapQuery, err)
	}
	if len(resp.Memories) != 0 {
		t.Errorf("SearchMemory(%q) = %d memories, want 0 (query shares no word with the corpus)", noOverlapQuery, len(resp.Memories))
	}
}

// distinctiveWord devolve uma palavra de resolution com pelo menos 5
// caracteres, sem espaços — o suficiente para não ser um artigo/preposição
// que apareceria em qualquer frase por acidente. Falha o teste (em vez de
// silenciosamente escolher uma palavra ruim) se a resolution não tiver
// nenhuma palavra assim, porque nesse caso o fixture está fraco demais para
// o que o teste quer provar.
func distinctiveWord(t *testing.T, resolution string) string {
	t.Helper()
	for _, w := range strings.Fields(resolution) {
		w = strings.Trim(w, ".,;:")
		if len(w) >= 5 {
			return w
		}
	}
	t.Fatalf("resolution %q has no word with >= 5 chars to use as a distinctive marker", resolution)
	return ""
}
