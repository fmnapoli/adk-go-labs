# Lab 16 — Modos de agente e multi-agente

Diretório: `labs/16-modos-multiagente/` · README: `labs/16-modos-multiagente/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que o mesmo `LlmAgent` sem `Mode` explícito vira `ModeChat` quando é sub-agente mas `ModeSingleTurn` quando é nó de grafo — o que isso muda na prática (instrução de identidade, histórico de conversa)?"
2. "Delegação (`transfer_to_agent`) e chamada (`agenttool.New`) resolvem o mesmo problema de composição — qual das duas deixa o sub-agente 'ativo' para a PRÓXIMA mensagem do usuário, e qual sempre devolve o controle a quem chamou?"
3. "Por que `ModeTask` e `ModeSingleTurn` nunca são alcançáveis via `transfer_to_agent`, mesmo que a `Instruction` do coordenador mande fazer isso?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/16-modos-multiagente/solucao/`.

## Divergências de API que mordem aqui

- **Não existe tool pública chamada `task`.** `finish_task` e `NewTaskAgentTool` vivem em `internal/workflowinternal`, não importável fora do módulo do ADK. O caminho público é `tool/agenttool.New`.
- Transferir para um `ModeSingleTurn` falha com `failed to find agent: <nome>` — determinístico.
