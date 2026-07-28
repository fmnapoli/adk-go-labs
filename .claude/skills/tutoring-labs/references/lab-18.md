# Lab 18 — Telemetria

Diretório: `labs/18-telemetria/` · README: `labs/18-telemetria/README.md`

## Perguntas de verificação

Faça 2–3 destas ao fim do lab e **espere as respostas** antes de
liberar o próximo. São conceituais de propósito — não pergunte sintaxe.

1. "Por que `OTEL_EXPORTER_OTLP_ENDPOINT` sozinho já basta para exportar traces, sem nenhuma `telemetry.Option` de configuração?"
2. "Por que os seis spans `invoke_node` do fan-out/fan-in aparecem como IRMÃOS do span raiz, não aninhados seguindo a forma visual do grafo?"
3. "No exercício quebrado (sem `Shutdown`), a árvore de spans no terminal continua perfeita mesmo quando nada chega ao coletor — o que isso ensina sobre confiar só no que aparece no terminal?"

## Exercício quebrado de propósito

**Exercício 4.** O objetivo dele é o *diagnóstico*, não o
conserto. Antes de mandar rodar, pergunte o que ele espera que
aconteça — o valor está na diferença entre a expectativa e a saída
real. Solução de referência em `labs/18-telemetria/solucao/`.

## Divergências de API que mordem aqui

- Os nomes de span (`invoke_agent`, `invoke_node`, `execute_tool`) **não são constantes públicas** — vivem em `internal/telemetry`. O pacote público `telemetry` cobre a configuração do SDK OTel, não os nomes.
