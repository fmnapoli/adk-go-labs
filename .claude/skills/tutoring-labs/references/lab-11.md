# Lab 11 — Human-in-the-loop

Diretório: `labs/11-human-in-the-loop/` · README: `labs/11-human-in-the-loop/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Qual a diferença observável entre handoff e re-entry, dado o mesmo `NodeConfig.RerunOnResume`?"
2. "Onde vive o estado de uma execução de grafo pausada — no agente ou na sessão?"
3. "Por que trocar `session.InMemoryService()` por `session/database` não muda nada no grafo em si, só onde a durabilidade mora?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/11-human-in-the-loop/solucao/`.

## Divergências de API que mordem aqui

- `session/database` é genérico sobre `gorm.Dialector` — SQLite é só o exemplo.
