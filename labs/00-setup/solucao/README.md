# Soluções — Lab 00

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — persona que recusa perguntas fora de escopo | [`exercicio-1-persona/main.go`](exercicio-1-persona/main.go) — `go run ./labs/00-setup/solucao/exercicio-1-persona console` |
| 2 — classificar o erro do alias inválido | Diagnóstico, ver abaixo (sem diretório próprio) |
| 3 — rodar via Vertex AI | [`exercicio-3-vertex/main.go`](exercicio-3-vertex/main.go) — `go run ./labs/00-setup/solucao/exercicio-3-vertex console` |
| 4 — trocar `full.NewLauncher()` por `prod.NewLauncher()` | Diagnóstico, ver abaixo (sem diretório próprio) |

Os exercícios 2 e 4 são de diagnóstico, não de código — não há um "programa
certo" para escrever, só uma pergunta para responder lendo a referência. Por
isso a numeração dos diretórios pula de 1 para 3.

## Exercício 2 — diagnóstico

`gemini.NewModel` (`reference/adk-go/model/gemini/gemini.go:49-81`) só cria o
`genai.Client` e guarda o nome do modelo (`modelName`) na struct
`geminiModel`. Ele não faz nenhuma chamada de rede para validar que o nome
corresponde a um modelo existente — não há round-trip até que algo chame
`GenerateContent`.

Logo, com `gemini-nao-existe`:

- `gemini.NewModel` **não falha**: devolve um `model.LLM` válido, só que
  apontando para um nome que o backend não reconhece.
- O erro só aparece **na primeira chamada ao modelo** (a primeira mensagem do
  usuário), como `Error 404, Message: models/gemini-nao-existe is not found
  for API version v1beta, ...`.

Verificado neste lab chamando `NewModel` e depois `GenerateContent`
diretamente: `NewModel` retorna sucesso; `GenerateContent` retorna
`Error 404 ... models/gemini-nao-existe is not found`.

## Exercício 4 — diagnóstico

`prod.NewLauncher()` (`reference/adk-go/cmd/launcher/prod/prod.go`) embarca
só `api.NewLauncher()` (REST API) e `a2a.NewLauncher()` (A2A) dentro de
`web.NewLauncher(...)` — sem `console.NewLauncher()` e sem
`webui.NewLauncher()`. Ou seja, com `prod.NewLauncher()`:

- O subcomando `console` deixa de existir.
- O subcomando `web` continua existindo, mas sem a Web UI — só REST API e
  A2A ficam disponíveis.

Por que um binário de produção não deveria embarcar a Web UI: a Web UI é uma
ferramenta de desenvolvimento (inspeção de eventos, troca de sessão, replay)
servida como assets estáticos + endpoints adicionais. Embarcá-la em produção
expande a superfície de ataque (mais rotas HTTP expostas, potencialmente sem
autenticação pensada para uso público) e o peso da imagem, sem servir a
nenhum caso de uso do runtime em si — quem consome o agente em produção fala
REST/A2A, não navega uma UI.
