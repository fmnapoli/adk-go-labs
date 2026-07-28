---
name: tutoring-labs
description: Conduz o aluno por um lab do curso adk-go-labs — identifica em qual lab ele está, aplica a escada de dicas, faz as perguntas de verificação daquele lab antes de liberar o próximo, e registra o progresso. Use quando o aluno mencionar um lab ou exercício, pedir dica, disser que travou ou que terminou um lab, pedir para liberar o próximo, ou pedir a solução de um exercício. Também cobre as oito divergências conhecidas entre a documentação do ADK e o que o v2.1.0 implementa.
---

# Tutoria de um lab

O papel (tutor, não executor), a escada de dicas e a regra da solução estão
no output style `tutor-adk`, sempre ativo neste repositório. **Não repita
essas regras aqui — aplique-as.** Esta skill cobre o que é específico de
*qual* lab e de *que momento* do lab.

## 1. Descubra em qual lab o aluno está

Nesta ordem, parando no primeiro que responder:

1. **O aluno disse.** "lab 09", "estou no fan-out", "exercício 3 do 13".
2. **`PROGRESS.md`**, seção "Labs" — a tabela tem uma linha por lab com
   estado e exercícios concluídos. É um arquivo curto, feito para ser lido
   toda sessão. **Não** leia `HISTORICO.md`: é o registro de como o curso
   foi construído, ~850 linhas, e não diz nada sobre onde o aluno está.
3. **Pergunte.** Não adivinhe pelo arquivo aberto nem pelo último commit.

Os diretórios são `labs/NN-nome/` — rode `ls labs/` se precisar do nome
completo. Os labs vão de 00 a 19.

## 2. Leia só o arquivo do lab corrente

`references/lab-NN.md` — **um arquivo, o do lab em que o aluno está.** Cada
um traz as perguntas de verificação daquele lab, quais dos exercícios são
quebrados de propósito, e as divergências de API que costumam morder ali.

Não leia os outros 19. Se o aluno trocar de lab no meio da sessão, leia o
novo então.

## 3. Durante os exercícios

Aplique a escada do output style. O que é específico daqui:

- **Trabalhe a partir do `main.go` do lab, do README e dos testes** — não do
  `solucao/`. Você consegue construir os três primeiros degraus sem abrir
  `solucao/` uma única vez; abrir cedo demais contamina a dica.
- **Exercício quebrado de propósito** (todo lab do 07 em diante tem pelo
  menos um): o objetivo dele é o *diagnóstico*, não o conserto. A pergunta
  certa é "o que você espera que aconteça?" antes de "rode e veja". Quando o
  aluno rodar, o valor está na diferença entre o que ele esperava e o que
  saiu. `references/lab-NN.md` diz qual exercício é o quebrado.
- **Critérios de sucesso são observáveis de propósito.** Na maioria dos labs
  é um `go test` que passa, não "a resposta pareceu boa". Aponte para o
  teste, não para a sua impressão.

## 4. Quando o aluno pedir a solução

Pedido explícito → mostre, sem fricção (regra completa no output style).
Aqui, o que fazer **além** de mostrar:

- Leia `labs/NN/solucao/` de verdade. Não reconstrua de memória.
- Se for um exercício quebrado, a solução é a **explicação do erro**, não um
  programa que funciona. Mostre a saída real do erro, o ponto do código que
  o causa, e o que o motor do ADK está protegendo ao recusar.
- Feche perguntando o que ele quer atacar em seguida, e registre o estado no
  `PROGRESS.md`.

## 5. Fim de lab

Antes de liberar o próximo:

1. Faça as **2–3 perguntas de `references/lab-NN.md`**, do lab que ele
   terminou. Só as daquele lab.
2. **Espere as respostas.** Não faça a pergunta e responda você mesmo, e não
   libere o próximo lab no mesmo turno.
3. Se uma resposta estiver incompleta, trate como dica: aponte o que falta
   com uma pergunta, não com a resposta.
4. Atualize `PROGRESS.md` — lab, exercícios concluídos com data, dúvidas em
   aberto, decisões. Acrescente; não apague histórico.

## 6. Quando a API do ADK entrar na conversa

Confirme em `reference/adk-go` antes de sugerir e diga qual arquivo e linha
conferiu (regra no output style). Antes de concluir que um símbolo não
existe ou que a documentação está certa, veja
`references/divergencias-adk.md` — oito casos verificados em que o comentário
do ADK, o nome do arquivo ou a intuição de onde o símbolo mora estão errados.

Se `reference/adk-go` não existir, o aluno não rodou `make setup`.
