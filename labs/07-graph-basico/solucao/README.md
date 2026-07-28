# Soluções — Lab 07

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — inserir um quarto nó no meio | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — `Chain` vs `EdgeBuilder.Add` | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 3 — tipo de saída não bate com o de entrada do seguinte | [`exercicio-3-quebrado/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/07-graph-basico/solucao/exercicio-3-quebrado) |
| 4 — grafo como sub-agente de um `llmagent` | Diagnóstico, ver `../README.md` (sem diretório próprio) |

Os exercícios 1, 2 e 4 são de diagnóstico — não há um "programa certo" para
escrever, só uma mudança pequena (ou nenhuma, no caso do 4, que é só um
esboço a rodar e descartar) para exercitar e uma conclusão para tirar da
saída real; a seção Teoria e a seção Exercícios do README do lab já trazem
os achados observados durante a implementação.

## Exercício 3 — tipo de saída não bate com o de entrada do seguinte

### O que existe

[`exercicio-3-quebrado/main.go`](exercicio-3-quebrado/main.go) é uma cópia
standalone e deliberadamente quebrada do grafo do lab (duplicação
intencional — cada solução deste lab roda sozinha, sem importar o pacote
`main` do lab pai, que o Go não permite de qualquer forma). A única
diferença real está no nó `enrich`:

```go
// QUEBRADO DE PROPÓSITO: devolve só a severidade (string), não o
// Enriched inteiro que o nó "render" abaixo espera.
enrichNodeBroken := workflow.NewFunctionNode("enrich", func(_ agent.Context, input Alert) (string, error) {
    return enrich(input).Severity, nil
}, workflow.NodeConfig{})
```

`renderNode` continua declarado com `input Enriched` — o "refactor"
simulado mudou o tipo de saída de um lado da edge sem atualizar o outro.

### Onde o erro realmente aparece

O arquivo tem dois pontos de checagem explícitos e comentados:

1. **Construção** — `workflowagent.New` (que chama `workflow.New` por
   baixo) é chamado e o `err` é checado logo em seguida. Rodando o
   arquivo, esse `err` é `nil` — a construção **não** falha, e o programa
   imprime um log confirmando isso antes de seguir para o launcher.
2. **Execução** — só quando o grafo roda uma mensagem de verdade
   (`go run .../exercicio-3-quebrado console` com um input válido) o
   mismatch aparece, dentro do primeiro evento do nó `render`.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/07-graph-basico/... && go test ./labs/07-graph-basico/
```
```
ok  	github.com/fmnapoli/adk-go-labs/labs/07-graph-basico	0.005s
```

```bash
echo "checkout-api latency 4.2" | go run ./labs/07-graph-basico/solucao/exercicio-3-quebrado console
```
```
2026/07/28 00:47:47 workflowagent.New (construção) NÃO falhou — grafo "alert_pipeline_broken" construído normalmente apesar do mismatch de tipos entre "enrich" e "render".


User -> 
Agent -> 
AGENT_ERROR: new function node: invalid input type, expected *main.Enriched: json: cannot unmarshal string into Go value of type main.Enriched
warning
User -> 
EOF detected, exiting...
```

(o console não ecoa o texto digitado quando o stdin vem de um pipe — só o
prompt `User -> ` aparece vazio; a resposta do grafo é a linha `Agent ->`.)

Duas observações sobre essa saída real:

- A construção do grafo (linha de log com timestamp) roda e conclui
  **antes** de qualquer entrada de usuário — confirma que
  `workflowagent.New` não tem visibilidade nenhuma sobre o mismatch, ele
  só existe uma vez que um input concreto passa pelo `enrich` errado.
- A linha solta `warning` depois do `AGENT_ERROR` é a saída (`Output`) que
  o nó `enrich` — quebrado, mas ele mesmo executou sem erro — realmente
  produziu antes de `render` falhar ao recebê-la. O console imprime esse
  evento de qualquer forma: o erro interrompe o grafo em `render`, mas não
  apaga o evento de output que `enrich` já havia emitido. É um lembrete de
  que "o grafo falhou" não significa "nenhum nó rodou" — os nós antes do
  ponto de falha já produziram (e a sessão já registrou) seus outputs.

### Por que a checagem não acontece na construção

`NewFunctionNode` (a função que o lab e este exercício usam) nunca passa um
schema explícito para o construtor interno — `inputSchema`/`outputSchema`
ficam `nil` (`reference/adk-go/workflow/function_node.go:63`, chamando
`newFunctionNodeWithResolvedSchemas` com `nil, nil`). A validação estática
de schemas do grafo, `validateStaticSchemas`
(`reference/adk-go/workflow/validation.go:487-503`), só compara
`edge.From.OutputSchema()` com `edge.To.InputSchema()` quando **os dois**
não são `nil` — com ambos `nil`, ela pula silenciosamente
(`if outResolved == nil || inResolved == nil { continue }`). A checagem que
de fato existe mora dentro do wrapper que cada `FunctionNode` gera em volta
da função Go (`function_node.go:251-260`): ele tenta uma asserção de tipo
Go direta (`input.(IN)`) e, se falhar, tenta converter via
`typeutil.ConvertToWithJSONSchema` (um round-trip por JSON) antes de
desistir com o erro visto acima. Ambos os caminhos só rodam quando o nó é
efetivamente ativado — daí o erro aparecer na execução, não na construção.
