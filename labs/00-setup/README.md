# Lab 00 — Setup e quickstart

## Objetivo

Sair do zero até um agente Gemini respondendo tanto em um REPL de terminal
quanto em uma Web UI, entendendo as quatro peças que compõem qualquer
programa ADK Go — `model.LLM`, `llmagent`, `launcher.Config` e `Launcher` —
e onde exatamente as credenciais entram nesse fluxo. Este é o único lab do
repositório que monta essas peças à mão; a partir do Lab 01, `internal/labkit`
faz esse wiring por você para que cada `main.go` mostre só o conceito novo.

## Conceitos

| Símbolo | Onde |
|---|---|
| `model/gemini.NewModel` | [`model/gemini/gemini.go:49`](https://github.com/google/adk-go/blob/v2.1.0/model/gemini/gemini.go#L49) |
| `agent/llmagent.New` + `Config` | [`agent/llmagent/llmagent.go:182`](https://github.com/google/adk-go/blob/v2.1.0/agent/llmagent/llmagent.go#L182) |
| `agent.NewSingleLoader` | [`agent/loader.go:43`](https://github.com/google/adk-go/blob/v2.1.0/agent/loader.go#L43) |
| `cmd/launcher.Config` | [`cmd/launcher/launcher.go:58`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/launcher.go#L58) |
| `cmd/launcher/full.NewLauncher` | [`cmd/launcher/full/full.go:31`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/full/full.go#L31) |
| `web.Sublauncher` (interface) | [`cmd/launcher/web/web.go:70`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/web/web.go#L70) |

Exemplo oficial equivalente: [`examples/quickstart/main.go`](https://github.com/google/adk-go/blob/v2.1.0/examples/quickstart/main.go).

## Teoria

O `Launcher` é uma camada de transporte plugável sobre o mesmo `agent.Agent`:
o mesmo agente construído em `main.go` pode ser servido por um REPL de
terminal, por uma Web UI, por uma API REST, por A2A ou por pubsub/eventarc —
sem que uma linha do agente mude. Quem decide *como* servir é o subcomando
passado em `os.Args`; quem decide *o que* é servido é o `agent.Agent` que
você constrói antes de chamar `l.Execute`.

`web` não é um servidor único: é um host de **sublaunchers**, cada um
montando as suas próprias rotas. `web.Parse`
([`web.go:126-140`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/web/web.go#L126-L140))
varre os argumentos restantes e ativa cada keyword que reconhece, então eles
se acumulam. Por isso a Web UI precisa de **dois**: `webui` serve o Angular
estático em `/ui/`
([`webui.go:122`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/web/webui/webui.go#L122))
e `api` serve a REST API em `/api`
([`api.go:143`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/web/api/api.go#L143)),
que é onde vive o `list-apps` que a página chama ao abrir. Com só `webui` a
página carrega, pinta a tela e toma 404 — front sem back. E note que os dois
se acham por *configuração*, não por descoberta: `webui -api_server_address`
e `api -webui_address` (CORS) têm defaults fixos em `localhost:8080`, o que
explica por que trocar `-port` sem trocar as duas flags quebra a UI.

`Instruction` não é uma string estática: é um template resolvido pelo ADK
contra o session state em runtime. Placeholders como `{chave}` são
substituídos a cada turno (Lab 03 explora isso a fundo); por enquanto, a
`Instruction` deste lab não usa nenhum, então ela se comporta como um system
prompt fixo.

Achado real deste lab: perguntado "em que pacote fica o launcher de console
do adk/v2?", este mesmo agente — sem tools, sem retrieval, sem acesso ao
código-fonte — respondeu com confiança total citando
`google.golang.org/adk/cmd/launcher` numa tentativa e
`google.golang.org/adk/runner` noutra. Nenhum dos dois pacotes existe; o real
é `google.golang.org/adk/v2/cmd/launcher/console` (composto em
[`cmd/launcher/full/full.go:31`](https://github.com/google/adk-go/blob/v2.1.0/cmd/launcher/full/full.go#L31),
via `console.NewLauncher()`). Um agente sem tools e sem grounding só tem os pesos do
treinamento para responder: o que ele produz é uma resposta *fluente*, não
uma resposta *fundamentada*, e a olho nu fluência é indistinguível de
correção. É a motivação concreta do Lab 01 (tools dão ao agente um jeito de
consultar a informação em vez de recordá-la de memória) e do Lab 05 (RAG
fundamenta a resposta no seu próprio corpus). Note que a `Instruction` deste
agente já instrui explicitamente admitir incerteza em vez de chutar — e
mesmo assim ele chutou, o que vale guardar sobre os limites de instruções
como mecanismo de controle.

```mermaid
flowchart LR
    ENV[".env<br/>GOOGLE_API_KEY"] --> M["gemini.NewModel<br/>→ model.LLM"]
    M --> A["llmagent.New<br/>→ agent.Agent"]
    A --> SL["agent.NewSingleLoader"]
    SL --> C["launcher.Config"]
    C --> L["full.NewLauncher()"]
    L -->|"arg: console"| CON["REPL no terminal"]
    L -->|"args: web webui api"| WEB["Web UI :8080/ui/<br/>+ REST API :8080/api"]
```

## Passo a passo

1. `cp .env.example .env` e preencha `GOOGLE_API_KEY` com uma chave do
   [Google AI Studio](https://aistudio.google.com/apikey).
2. `make setup` valida que você tem Go 1.26+, que a chave está preenchida e
   clona `reference/adk-go` na tag usada por este repositório.
3. `make run-00` sobe o agente no REPL — pergunte algo sobre ADK Go e veja a
   resposta.
4. `make run-00 ARGS="web webui api"` sobe a Web UI; abra a URL impressa no log
   (por padrão `http://localhost:8080/ui/`) e converse pelo navegador.
5. Leia `main.go` de cima a baixo mapeando cada bloco numerado (`1.` a `4.`)
   contra os nós do diagrama acima — cada comentário corresponde a uma seta.

## Exercícios

1. *(fácil)* Mude o `Instruction` para o agente recusar qualquer pergunta que
   não seja sobre ADK Go, e verifique a recusa. Depois remova a frase de
   recusa e observe a diferença — a instrução é o único controle de
   comportamento disponível aqui.
2. *(médio)* Troque `gemini-flash-latest` por um alias inválido
   (`gemini-nao-existe`) e classifique: o erro aparece em `NewModel` ou na
   primeira chamada ao modelo? Explique por quê a partir de `gemini.go:49-81`.
3. *(médio)* Faça o lab funcionar via **Vertex AI** em vez de API key:
   `GOOGLE_GENAI_USE_VERTEXAI=true` + `GOOGLE_CLOUD_PROJECT` +
   `GOOGLE_CLOUD_LOCATION` e `gcloud auth application-default login`. Dica: o
   que se passa para `cfg` quando a autenticação vem do ambiente?
4. *(difícil)* Substitua `full.NewLauncher()` por `prod.NewLauncher()` (veja
   `reference/adk-go/cmd/launcher/prod/`). O que deixa de funcionar? Por que
   um binário de produção não deveria embarcar a Web UI?

## Critérios de sucesso

- (a) `make run-00` responde a uma pergunta sobre ADK no terminal.
- (b) `ARGS="web webui api"` serve a UI e a conversa aparece no navegador.
- (c) Você consegue apontar, sem olhar este README, qual linha do `main.go`
  decide *o que* o agente é e qual decide *como* ele é servido.
- (d) Rodar `env -u GOOGLE_API_KEY go run ./labs/00-setup console` (bypassa o
  `.env` que `make run-00` sempre carrega) produz a mensagem de erro do bloco
  numerado `1.` em `main.go`, não um panic.

## Troubleshooting

| Erro | Causa |
|---|---|
| `GOOGLE_API_KEY não definida` | `.env` não foi exportado; use `make run-00` ou `set -a && . ./.env && set +a`. |
| `go: ... requires go >= 1.26.5` | `GOTOOLCHAIN` está fixo; use `GOTOOLCHAIN=auto`. |
| `Error 400 ... API key not valid` | Chave errada ou de projeto sem a Generative Language API habilitada. |
| `Error 404 ... models/... is not found` | Alias de modelo inválido (exercício 2). |
| `run failed: cannot parse following arguments: [...]` | Subcomando do launcher digitado errado (ex.: `consle`); a própria mensagem lista os subcomandos válidos (`console`, `web`). |
| Web UI carrega mas mostra `Failed to load agents` / `404` em `/api/list-apps` | Faltou o sublauncher `api`. `webui` serve só o front; use `web webui api`. |
| Web UI abre em branco | Confira a porta impressa no log — o `web` imprime uma linha por sublauncher ativo (`webui: .../ui/`, `api: .../api`). |
| Web UI não conversa numa porta diferente de 8080 | Os defaults se apontam mutuamente: `webui -api_server_address` e `api -webui_address`. Mudou `-port`, mude as duas. |

## Próximo lab

[Lab 01 — Tools](../01-tools/README.md)
