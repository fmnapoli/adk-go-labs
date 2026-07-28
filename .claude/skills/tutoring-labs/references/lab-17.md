# Lab 17 — MCP

Diretório: `labs/17-mcp/` · README: `labs/17-mcp/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "O que o `convertTool` do `mcptoolset` NÃO faz que talvez você esperasse que fizesse — e em que camada (conectar, declarar, chamar o modelo, chamar a tool) um schema malformado finalmente vira erro?"
2. "Por que `BeforeToolCallback` continua funcionando como guardrail mesmo quando você não pode ler o código do handler da tool remota?"
3. "O que muda, estruturalmente, entre uma tool local (`functiontool.New`) e uma tool MCP, em termos de quem escreve a `Description` que o modelo lê?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/17-mcp/solucao/`.
