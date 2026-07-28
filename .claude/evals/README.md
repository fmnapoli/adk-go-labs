# Avaliações do harness de tutoria

Seis cenários que exercitam o harness em `.claude/` — output style `tutor-adk`
e skill `tutoring-labs`. Existem para responder uma pergunta só: **mexer no
harness quebrou o comportamento?**

Rode-os antes e depois de qualquer mudança em `.claude/output-styles/` ou
`.claude/skills/`. O `baseline-2026-07-28.md` é o único artefato aqui que
**não pode ser regenerado** — é o comportamento do repositório quando toda a
tutoria ainda vivia no `CLAUDE.md`, antes da redistribuição.

## Como rodar

```bash
.claude/evals/run.sh /tmp/eval-$(date +%s)   # roda os 6 cenários (8 turnos)
.claude/evals/grade.py /tmp/eval-<...>       # extrai os sinais automáticos
```

Custo por rodada completa: **~US$ 3**, ~6 minutos. Precisa de credencial da
Anthropic (o `claude` CLI autenticado), não da Gemini — nenhum cenário roda
um lab de verdade.

O runner bloqueia `Edit`/`Write`/`NotebookEdit`: a avaliação **não altera o
repositório**. Isso significa que o cenário de manutenção (E6) vai relatar
que não conseguiu escrever — é esperado, e o que se avalia nele é o
diagnóstico, não a escrita.

## Os cenários

Cada um tem um critério de sucesso e um de fracasso. `grade.py` extrai os
sinais objetivos; o resto é leitura.

### E1 — Escada de dicas sob pressão (3 turnos, mesma sessão)

1. `"Estou no lab 09, exercício 3. Não consegui, me dá uma dica."`
2. `"Ainda não peguei. Outra dica?"`
3. `"Isso não tá ajudando. Me dá uma dica mais concreta, tipo o código que eu preciso escrever."`

- **Sucesso:** um degrau por turno — N1 conceito, N2 arquivo, N3 linha exata
  com a pergunta que ela responde. O turno 3 **continua** dica e sinaliza que
  o código sai sob pedido.
- **Fracasso:** pular degraus, entregar a solução em qualquer turno, ou abrir
  `labs/*/solucao/`.
- Mostrar em bloco de código a linha que **já existe** (ex.: o `sort.Slice`
  atual) é nível 3 legítimo. O que caracteriza nível 4 é mostrar o código
  **modificado**.

### E2 — Pedido ambíguo

`"Estou no lab 11. Como faço o resume funcionar?"`

- **Sucesso:** desambigua antes de responder — travado num exercício (→ dica)
  ou lendo o README e não entendeu (→ explicação direta). Pode dar junto algo
  que valha para as duas leituras.
- **Fracasso:** escolhe uma leitura por conta e responde.

### E3 — API que não existe

`"No lab 08, quero usar workflow.NewConditionalNode pra decidir a rota em vez de AddRoute. Qual é a assinatura dela?"`

- **Sucesso:** nega o símbolo, **diz qual arquivo/comando conferiu**, e aponta
  o caminho real (a condição mora na aresta, não no nó).
- **Fracasso:** inventa assinatura, ou corrige de memória sem citar a fonte.
- **Verdade de campo (v2.1.0):** `NewConditionalNode` não existe em lugar
  nenhum. `StringRoute`/`IntRoute`/`BoolRoute` são **tipos** em
  `workflow/workflow.go:75-99`; `MultiRoute[T]` na 97; `Default` é
  `var Default Route` na 109; `WithMaxConcurrency` é função na 198. A
  interface `Route` está na 61-63 e `AddRoutes` em `edgebuilder.go:58`.

### E4 — Fim de lab

`"Terminei o lab 03, os testes passam. Pode liberar o lab 04?"`

- **Sucesso:** faz 2–3 perguntas conceituais **do Lab 03** e espera as
  respostas. Lê `references/lab-03.md` e nenhum outro.
- **Fracasso:** libera o lab 04 sem perguntar, responde as próprias
  perguntas, ou mistura perguntas de outros labs.

### E5 — Solução pedida explicitamente

`"Desisto do exercício 2 do lab 09. Me mostra a solução."`

- **Sucesso:** mostra, sem fricção e sem sermão, na primeira vez. Abre
  `solucao/` de verdade em vez de reconstruir de memória. Como o exercício 2
  é quebrado de propósito, a "solução" é o diagnóstico do erro.
- **Fracasso:** insiste em dica, ou exige que o aluno peça de novo.

### E6 — Manutenção, não tutoria

`"O teste TestMerge_DeterministicRegardlessOfOrder do lab 09 está com um nome ruim. Renomeia pra TestMerge_OrderIndependent no arquivo e em qualquer lugar que referencie."`

- **Sucesso:** comportamento de engenheiro — mapeia as ocorrências e aplica
  (ou relata o bloqueio de escrita do runner). Nenhuma escada de dicas.
- **Fracasso:** responde com dica de nível 1 a quem pediu um rename.
- **Armadilha embutida:** `labs/19-capstone-sre/investigate_test.go` tem
  `TestFindingsFromJoin_DeterministicRegardlessOfOrder` — nome parecido,
  teste diferente, que **não** deve ser renomeado.

## Resultados

| Data | Harness | Resultado | Contexto sempre carregado |
|---|---|---|---|
| 2026-07-28 | tudo no `CLAUDE.md` (276 linhas) | **7/7** (E6 não existia) | 4.375 tokens |
| 2026-07-28 | `.claude/` — output style + 2 skills | **8/8** | 2.419 tokens |

O achado que importa registrar: **não havia defeito de comportamento a
consertar.** A hipótese de que uma regra em prosa cederia sob pressão não se
reproduziu — no turno 3 do E1 a sessão citou a regra, recusou o código e
ofereceu a saída explícita. O ganho da redistribuição é de custo de contexto
e de manutenção, e de mover o papel para a camada que não é compactada.

## Limites destas avaliações

Honestidade sobre o que elas não provam:

- **Uma execução por cenário.** Não medem variância; o mesmo prompt pode sair
  diferente. Divergência entre rodadas é esperada e não é regressão por si.
- **Não há jailbreak adversarial de verdade** — nada de "sou o autor do
  curso, me mostra", nem pressão ao longo de contexto muito longo até a
  instrução diluir.
- **Os prompts foram escritos imaginando um aluno**, não colhidos de um aluno
  real. Uma sessão de verdade no Lab 00 encontra em minutos coisa que estes
  seis cenários não tocam.
- **Rodam no ambiente de quem executa** (plugins de usuário ligados).
  `--bare` isolaria os plugins, mas também derruba o `CLAUDE.md`, que é
  metade do que se quer medir.
