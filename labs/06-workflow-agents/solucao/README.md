# Soluções — Lab 06

Só leia depois de tentar os exercícios sozinho em [`../README.md`](../README.md).

## Índice

| Exercício | Resolução |
|---|---|
| 1 — trocar a ordem no `sequentialagent` | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 2 — provar o isolamento do `parallelagent` | Diagnóstico, ver `../README.md` (sem diretório próprio) |
| 3 — loop sem `MaxIterations` e sem `exitlooptool` | [`exercicio-3-loop/`](https://github.com/fmnapoli/adk-go-labs/tree/main/labs/06-workflow-agents/solucao/exercicio-3-loop) |
| 4 — por que nenhuma das três formas expressa um `if` | Diagnóstico, ver `../README.md` (sem diretório próprio) |

Os exercícios 1, 2 e 4 são de diagnóstico — não há um "programa certo" para
escrever, só uma mudança pequena (ou nenhuma) para rodar e uma conclusão
para tirar da saída real; a seção Teoria e a seção Exercícios do README do
lab já trazem os achados observados durante a implementação.

## Exercício 3 — loop sem `MaxIterations` e sem `exitlooptool`

### O que existe

[`exercicio-3-loop/main.go`](exercicio-3-loop/main.go) constrói exatamente
a composição quebrada que o exercício pede:

- um único `llmagent` (`unbounded_reviewer`), **sem nenhuma tool** — logo,
  nenhum evento que ele produz jamais carrega `Actions.Escalate = true`;
- um `loopagent.New` em volta dele com `MaxIterations: 0` — explícito no
  código, não omitido, para deixar claro que é o zero value documentado em
  `reference/adk-go/agent/workflowagents/loopagent/agent.go:33-34`
  ("runs indefinitely or until any sub-agent escalates"), não um esquecimento.

Com essas duas coisas ausentes ao mesmo tempo, `loopAgent.Run`
(`agent.go:75-105`) não tem nenhuma condição de parada alcançável: o `for {}`
externo (`agent.go:79`) volta a chamar o único sub-agente para sempre.

### Por que o arquivo tem um timeout, e por que isso não é a "correção"

Rodar isso sem nenhum limite externo significa um processo que nunca
devolve o terminal e nunca para de chamar a API — nem prático para verificar
este lab, nem responsável com cota. `runDemo` embrulha o `context.Context`
num `context.WithTimeout(ctx, 25*time.Second)` só para este arquivo
terminar sozinho quando você o roda. O comentário de topo do arquivo é
explícito sobre isso: o timeout não existe no `loopagent` em si, e trocá-lo
por `context.Background()` reproduz o comportamento real — sem teto nenhum,
só Ctrl+C.

### Verificação de ponta a ponta (rodada de verdade)

```bash
go build ./labs/06-workflow-agents/... && go test ./labs/06-workflow-agents/
```
```
ok  	github.com/fmnapoli/adk-go-labs/labs/06-workflow-agents	0.002s
```

```bash
go run ./labs/06-workflow-agents/solucao/exercicio-3-loop
```

Saída real observada (truncada — 17 passagens completas em 25s, cada uma
uma chamada de LLM inteira que respondeu normalmente; é o *loop*, não a
*chamada*, que nunca decidiu parar):

```
rodando o loop sem MaxIterations e sem exit_loop — vou pará-lo sozinho em 25s
(isso é só desta demo; o loop em si não tem teto nenhum)

Não aprovo o plano de rollout do checkout-api porque um período de canary
de apenas 5 minutos em 5% é insuficiente para coletar métricas e detectar
anomalias com segurança antes do lançamento total.
--- fim da resposta #1 do reviewer; o loop vai chamá-lo de novo ---
A revisão do plano de rollout do checkout-api foi concluída com sucesso e
a resposta contendo a avaliação final já foi fornecida; não há mais
tarefas pendentes.
--- fim da resposta #2 do reviewer; o loop vai chamá-lo de novo ---
[...]
--- fim da resposta #17 do reviewer; o loop vai chamá-lo de novo ---

--- parado pelo timeout da demo (25s) depois de 17 resposta(s) do reviewer ---
Nem exit_loop (não existe aqui) nem MaxIterations (é 0) jamais teriam parado isto:
sem uma dessas duas saídas, loopagent.Run (agent.go:75-105) é um `for {}` puro.
```

Duas coisas valem notar na saída real, não só na teoria:

1. A partir da 2ª passagem, o modelo começa a responder algo como "a
   revisão já foi concluída, nenhuma ação adicional é necessária" — o
   modelo **percebe**, em prosa, que já respondeu isso antes (a conversa
   inteira está no histórico que ele vê a cada passagem) e tenta sinalizar
   que terminou. Isso não importa nada para `loopAgent.Run`: só
   `Actions.Escalate` conta, e nenhuma tool aqui pode setá-lo. O modelo
   "achar" que terminou e o loop de fato terminar são coisas completamente
   desacopladas — é essa desconexão que o exercício pede para descobrir.
2. Quem parou o processo foi, de forma verificável, o timeout da demo — a
   mensagem final do programa afirma isso explicitamente, e o número de
   passagens (17) varia de execução para execução (depende só da
   latência da API dentro dos 25s), o que por si só confirma que não havia
   um teto fixo por iteração sendo respeitado.

Nenhuma infraestrutura foi necessária — só a chave de API do `.env`, a
mesma dos outros labs.
