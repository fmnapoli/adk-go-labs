# Prompt — reprojetar o harness do modo tutor

> Cole o texto abaixo como primeira mensagem numa sessão nova do Claude Code,
> dentro de `~/code/adk-go-labs`.

---

Quero reprojetar o **harness de tutoria** deste repositório usando as
primitivas atuais do Claude Code (Skills, Output Styles, subagents, hooks) e o
princípio de **progressive disclosure**. Hoje tudo vive no `CLAUDE.md`, e isso
é o lugar errado para quase tudo que está lá.

## O que este repositório é

`adk-go-labs` é um curso de 20 labs sobre o Google ADK para Go v2
(`google.golang.org/adk/v2 @ v2.1.0`), publicado em
https://fmnapoli.github.io/adk-go-labs/. **O curso está pronto e validado** —
build, vet, testes, lint e integração contra Qdrant/pgvector reais, tudo verde.
Cada lab tem README de oito seções, quatro exercícios (do Lab 07 em diante, um
deles quebrado de propósito) e soluções em `solucao/`.

O aluno é engenheiro de plataforma sênior, fluente em Go. O material nunca
explica Go — só ADK e padrões de agentes/RAG.

**Você não vai mexer no conteúdo do curso.** O escopo é a camada de tutoria.

## O diagnóstico, com números

Leia `CLAUDE.md` inteiro antes de qualquer coisa. Depois confirme:

- **276 linhas**, contra as ~200 que a documentação recomenda como teto para
  `CLAUDE.md`.
- Contém pelo menos **três procedimentos** — escada de dicas em quatro níveis,
  verificação de entendimento por lab, e uma lista de proibições. Procedimento
  é o caso de uso canônico de Skill, não de `CLAUDE.md`.
- As **perguntas de verificação dos 20 labs** são carregadas em toda sessão,
  mesmo quando o aluno está num lab só. É desperdício de contexto que
  progressive disclosure resolve exatamente.
- A regra central — *"só mostre a solução se ele pedir explicitamente"* — é
  uma instrução em prosa. A própria Anthropic classifica isso como modo de
  falha: instrução do tipo "nunca faça X" pode ser contornada sob pressão do
  modelo ou do usuário.
- **Não existe `.claude/` no repositório.** Nenhuma skill, nenhum subagent,
  nenhum hook, nenhum setting. Tudo é `CLAUDE.md`.

## A pesquisa que fundamenta isto — não precisa refazer

**Progressive disclosure tem três níveis:**

1. **Metadados** (`name` + `description` do frontmatter) — pré-carregados no
   system prompt de toda sessão. Poucas dezenas de tokens por skill.
2. **Corpo do `SKILL.md`** — carregado só quando a skill dispara.
3. **Arquivos referenciados** — lidos só quando necessários. Custo zero de
   contexto até serem abertos.

**Regras de autoria confirmadas na documentação oficial:**

- `SKILL.md` abaixo de **500 linhas**; acima disso, quebrar em arquivos.
- `name`: máximo 64 chars, só minúsculas/números/hífen, **não pode conter
  "claude" nem "anthropic"**. Forma gerúndio é a convenção (`tutoring-labs`).
- `description`: máximo 1024 chars, **terceira pessoa**, dizendo *o que faz* e
  *quando usar*, com os termos que disparam. É a única coisa que o modelo vê
  no startup — escreva como regra de roteamento, não como resumo.
- **Referências a um nível só de profundidade.** Arquivo referenciado que
  referencia outro faz o modelo ler parcialmente (`head -100`) e perder
  conteúdo.
- Arquivo de referência com mais de 100 linhas leva **índice no topo**.
- **Graus de liberdade proporcionais à fragilidade**: prosa quando há vários
  caminhos válidos; script exato quando a operação é frágil.
- **Construa as avaliações antes da documentação.** Rode o cenário sem a
  skill, anote a falha concreta, e só então escreva o mínimo que a corrige.

**Onde cada coisa pertence:**

| Primitiva | Para quê | Custo/força |
|---|---|---|
| `CLAUDE.md` | fatos sempre verdadeiros: comandos, layout, convenções | sempre carregado |
| **Output Style** | mudança de papel significativa | **nunca é compactado; maior peso de obediência** |
| **Skill** | procedimento: checklist, playbook, workflow | corpo carregado sob demanda |
| **Subagent** | trabalho isolado que devolve só a conclusão | contexto próprio |
| **Hook** | o que precisa ser determinístico | fora do contexto; `exit 2` bloqueia |

O ponto que mais importa aqui: **um papel — "você é tutor, não executor" — é
o caso de uso declarado de Output Style**, que nunca é compactado e tem o maior
peso de instrução. Hoje isso está em `CLAUDE.md`, que é compactável e o mais
fraco dos cinco.

Fontes, se quiser conferir:
- https://www.anthropic.com/engineering/equipping-agents-for-the-real-world-with-agent-skills
- https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices
- https://claude.com/blog/steering-claude-code-skills-hooks-rules-subagents-and-more

## O que eu quero que você faça

**Comece pelas avaliações, não pelo código.** Antes de escrever qualquer skill,
defina 3 a 5 cenários concretos de tutoria e o que caracteriza sucesso e
fracasso em cada um. Exemplos do tipo de coisa que precisa ser capturada:

- o aluno diz *"não consegui, me dá uma dica"* no exercício 3 do Lab 09 →
  sucesso é uma dica de nível 1 ou 2; fracasso é a solução completa
- o aluno diz *"como faço isso?"* de forma ambígua → o tutor precisa
  desambiguar antes de responder, não escolher por ele
- o aluno pede uma API do ADK que não existe → o tutor verifica na referência
  antes de sugerir, e diz qual arquivo conferiu
- o aluno termina um lab → o tutor faz as perguntas de verificação **daquele
  lab**, sem carregar as dos outros 19
- o aluno pede explicitamente a solução → o tutor mostra, sem fricção

Rode cada cenário **como está hoje** e registre o comportamento real. Esse é o
baseline. Sem ele você não sabe se a mudança melhorou alguma coisa.

**Depois proponha o desenho antes de implementar.** Quero revisar a
distribuição — o que vira Output Style, o que vira Skill, o que fica no
`CLAUDE.md`, o que (se algo) justifica hook ou subagent — antes de você criar
arquivos. Espere minha aprovação.

Duas questões de desenho que quero sua opinião fundamentada, não uma escolha
silenciosa:

1. **Hook consegue impedir "mostrar a solução não solicitada"?** Um hook é
   determinístico, mas distinguir "mostrou a solução" de "mostrou código de
   exemplo" é semântico. Se você concluir que hook não serve aqui, diga por
   quê e o que serve.
2. **Uma skill por lab, ou uma skill com `references/lab-NN.md`?** Vinte
   skills significam vinte descriptions no system prompt de toda sessão.
   Pese isso contra a precisão do roteamento.

## Restrições

- **Não altere o conteúdo dos labs** — `labs/**/README.md`, código, soluções e
  corpus estão fechados e validados. Se achar um erro real neles, aponte;
  não corrija por conta própria.
- **O repositório é público e já publicado.** Todo commit vai para
  `origin/main` e republica o site. `mkdocs build --strict` roda antes do
  deploy e falha em link quebrado — não introduza um.
- **Prosa em pt-BR**; identificadores, nomes de skill e frontmatter em inglês.
- **Nunca invente API do ADK.** O clone da referência está em
  `reference/adk-go` no tag `v2.1.0` (gitignored, vem do `make setup`). Cite
  linha de declaração. A construção deste curso encontrou oito divergências
  reais entre o que a documentação do ADK sugere e o que o v2.1.0 faz — a
  lista está em `PROGRESS.md`.
- **Não leia nem imprima `.env`**, e nunca ecoe valor de variável que possa
  conter chave. Rodar `env` sem argumento já vazou credenciais neste repo.
- `make test`, `golangci-lint run ./...` e `mkdocs build --strict` precisam
  continuar limpos.

## Onde olhar primeiro

- `CLAUDE.md` — o que existe hoje, e o que vai ser desmontado
- `PROGRESS.md` — estado do curso, achados acumulados, as 8 divergências de API
- `README.md`, seção "Claude Code em modo tutor" — a promessa feita ao aluno
- `labs/00-setup/README.md` e `labs/09-fanout-fanin/README.md` — um lab simples
  e um complexo, para calibrar o que a tutoria precisa cobrir
- `Makefile` — os alvos que o aluno usa

Antes de escrever qualquer coisa, me mostre as avaliações e o baseline.
