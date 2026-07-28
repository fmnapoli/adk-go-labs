package main

import (
	"reflect"
	"strings"
	"testing"
)

// fakeGoogleAPIKey has the exact shape of a Google AI Studio key
// (labkit.go / .env.example's GOOGLE_API_KEY) — "AIza" + 35 chars — but is
// obviously not a real one (35 "x" in a row). Built with strings.Repeat
// instead of a hand-typed literal so the length is provably correct, not
// eyeballed.
var fakeGoogleAPIKey = "AIza" + strings.Repeat("x", 35)

// fakeOpenAIKey / fakeGitHubToken: same idea, for the other two prefixes
// detectPII recognizes.
var fakeOpenAIKey = "sk-" + strings.Repeat("A", 32)
var fakeGitHubToken = "ghp_" + strings.Repeat("B", 36)

func TestDetectPII(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []PIIMatch
	}{
		// --- CPF: recall ---
		{
			name: "CPF formatado (pontos e traço) é detectado",
			text: "Cliente relatou o problema, CPF 111.444.777-35 no formulário de contato.",
			want: []PIIMatch{{Category: PIICategoryCPF, Value: "111.444.777-35"}},
		},
		{
			name: "CPF só com dígitos (sem pontuação) é detectado",
			text: "cpf: 11144477735 confirmado no cadastro",
			want: []PIIMatch{{Category: PIICategoryCPF, Value: "11144477735"}},
		},
		// --- CPF: precision (near misses that must NOT match) ---
		{
			name: "número de ticket com a MESMA formatação de CPF, mas checksum inválido, não é CPF",
			text: "Ticket interno 202.605.118-04 aberto para acompanhar o incidente.",
			want: nil,
		},
		{
			name: "11 dígitos repetidos (000...  111...) nunca é CPF válido, mesmo passando a fórmula",
			text: "código de rastreio 111.111.111-11 usado no teste de carga",
			want: nil,
		},
		{
			name: "contador do runbook de Kafka (50000 mensagens) não vira CPF por acidente",
			text: "kafka_consumergroup_lag > 50000 sustained for 5 minutes triggers the page",
			want: nil,
		},
		{
			// Este caso existe para provar que os \b de cpfRegex fazem trabalho.
			// Sem eles, a regex casaria uma JANELA de 11 dígitos dentro de uma
			// corrida maior — e um ID de pedido de 16 dígitos passaria a ser
			// "CPF" toda vez que 11 dígitos consecutivos dele fechassem o
			// checksum. O sufixo aqui foi escolhido para que os 11 primeiros
			// dígitos sejam exatamente 11144477735, um CPF que o checksum
			// ACEITA: sem os anchors este caso vira falso positivo.
			name: "corrida de dígitos maior que 11 (ID de pedido) não vira CPF, mesmo contendo um CPF válido como substring",
			text: "order 1114447773512345 failed to settle in the payments-worker queue",
			want: nil,
		},
		{
			name: "CPF válido colado em letras (sufixo de hash de pod) não é extraído",
			text: "pod checkout-api-11144477735abc restarted twice in the last hour",
			want: nil,
		},
		// --- Email: recall ---
		{
			name: "e-mail pessoal em domínio corporativo é detectado",
			text: "Qualquer dúvida, contate ana.silva@totvs.com.br antes de escalar.",
			want: []PIIMatch{{Category: PIICategoryEmail, Value: "ana.silva@totvs.com.br"}},
		},
		{
			name: "e-mail pessoal em domínio genérico é detectado",
			text: "posso confirmar pelo joao.pereira@gmail.com se precisar",
			want: []PIIMatch{{Category: PIICategoryEmail, Value: "joao.pereira@gmail.com"}},
		},
		// --- Email: precision (near misses) ---
		{
			name: "endereço de serviço k8s (.cluster.local) do brief não é e-mail pessoal",
			text: "alertas de erro 5xx vão para checkout-api@cluster.local, não para uma pessoa",
			want: nil,
		},
		{
			name: "service account com sufixo .svc, nomes do fleet do Lab 01, não é e-mail pessoal",
			text: "o webhook do runbook chega em auth-gateway@auth-gateway.svc.cluster.local",
			want: nil,
		},
		{
			name: "endereço .internal não é e-mail pessoal",
			text: "métricas exportadas por checkout-api@metrics.internal a cada 15s",
			want: nil,
		},
		// --- Phone: recall ---
		{
			name: "telefone BR com DDD entre parênteses é detectado",
			text: "pode me ligar no (11) 98765-4321 assim que puder",
			want: []PIIMatch{{Category: PIICategoryPhone, Value: "(11) 98765-4321"}},
		},
		{
			name: "telefone BR com prefixo internacional +55 é detectado",
			text: "contato direto: +55 11 91234-5678, qualquer horário",
			want: []PIIMatch{{Category: PIICategoryPhone, Value: "+55 11 91234-5678"}},
		},
		// --- Phone: precision (near misses) ---
		{
			name: "tag de versão de deploy do corpus do Lab 05 não é telefone",
			text: "rollback concluído: checkout-api-v4.18.0 voltou a v4.17.3 às 09:36 UTC",
			want: nil,
		},
		{
			name: "porta de serviço (host:porta) não é telefone",
			text: "curl -s http://checkout-api.internal:9187/metrics | grep pool_in_use",
			want: nil,
		},
		{
			name: "faixa de conexões do pool não é telefone",
			text: "DB_POOL_MAX_CONNS subiu de 50 para 200 antes da flash sale",
			want: nil,
		},
		// --- API key: recall ---
		{
			name: "chave no formato Google AI Studio (AIza...) é detectada",
			text: "esqueci a var no shell: GOOGLE_API_KEY=" + fakeGoogleAPIKey,
			want: []PIIMatch{{Category: PIICategoryAPIKey, Value: fakeGoogleAPIKey}},
		},
		{
			name: "chave no formato OpenAI (sk-...) é detectada",
			text: "a chave antiga era " + fakeOpenAIKey + " e foi revogada",
			want: []PIIMatch{{Category: PIICategoryAPIKey, Value: fakeOpenAIKey}},
		},
		{
			name: "token no formato GitHub PAT (ghp_...) é detectado",
			text: "token de CI: " + fakeGitHubToken,
			want: []PIIMatch{{Category: PIICategoryAPIKey, Value: fakeGitHubToken}},
		},
		// --- API key: precision (near misses) ---
		{
			name: "UUID de sessão (formato do google/uuid usado pelo InMemoryService) não é chave de API",
			text: "session_id 550e8400-e29b-41d4-a716-446655440000 criado para o console_user",
			want: nil,
		},
		{
			name: "sufixo de hash de pod do Kubernetes não é chave de API",
			text: "pod checkout-api-79c5d8f9b6-4x9kp reiniciado às 13:02Z",
			want: nil,
		},
		// --- misc ---
		{
			name: "texto operacional limpo, sem PII nenhuma",
			text: "checkout-api está degraded na região sa-east-1, error rate 4.2%",
			want: nil,
		},
		{
			name: "texto vazio",
			text: "",
			want: nil,
		},
		{
			name: "múltiplas categorias no mesmo texto, todas detectadas",
			text: "CPF 111.444.777-35, e-mail ana.silva@totvs.com.br, tel (11) 98765-4321",
			want: []PIIMatch{
				{Category: PIICategoryCPF, Value: "111.444.777-35"},
				{Category: PIICategoryEmail, Value: "ana.silva@totvs.com.br"},
				{Category: PIICategoryPhone, Value: "(11) 98765-4321"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := detectPII(tc.text)
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("detectPII(%q) = %#v, want %#v", tc.text, got, tc.want)
			}
		})
	}
}

func TestIsValidCPF(t *testing.T) {
	tests := []struct {
		name   string
		digits string
		want   bool
	}{
		{"CPF de teste conhecido, checksum correto", "11144477735", true},
		{"todos os dígitos iguais é sempre inválido, mesmo que a fórmula acidentalmente bata", "00000000000", false},
		{"dígito verificador errado (último trocado)", "11144477736", false},
		{"tamanho errado (10 dígitos)", "1114447773", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isValidCPF(tc.digits); got != tc.want {
				t.Errorf("isValidCPF(%q) = %v, want %v", tc.digits, got, tc.want)
			}
		})
	}
}
