# Lab 17 — MCP

> **Esqueleto.** Este lab ainda não foi implementado. Objetivo e Conceitos já
> estão definidos; Teoria, Passo a passo, Exercícios, Critérios de sucesso e
> Troubleshooting entram quando chegarmos aqui.

## Objetivo

Conectar um agente a um MCP (Model Context Protocol) server externo usando
`tool/mcptoolset.New`, que devolve um `tool.Toolset` — não uma `tool.Tool`
individual — cujas tools concretas só existem depois que o handshake com o
server acontece. O ponto central: as tools não são mais código deste
repositório. Não há `functiontool.Config` para inspecionar, não há
`Declaration()` escrita à mão — o schema e o comportamento vêm inteiramente
do processo remoto (ou local, via stdio) do outro lado do `mcp.Transport`, o
que muda como se debuga (não dá para colocar um breakpoint na tool) e como
se confia nela (o servidor pode mudar de comportamento sem o agente saber).

## Conceitos

| Símbolo | Pacote | Fonte de referência |
|---|---|---|
| `mcptoolset.New(cfg Config) (tool.Toolset, error)` | `tool/mcptoolset` | `reference/adk-go/tool/mcptoolset/set.go` |
| `mcptoolset.Config` (`Client`, `Transport`, `Endpoint`, `Auth`) | `tool/mcptoolset` | `reference/adk-go/tool/mcptoolset/set.go` |
| `Toolset` (interface) | `tool` | `reference/adk-go/tool/tool.go` |

- `Config.Endpoint`, se setado e `Transport` for nil, monta um transporte
  HTTP streamable (`mcp.StreamableClientTransport`) automaticamente — só é
  preciso construir um `mcp.Transport` manualmente para stdio ou casos
  customizados.
- `Config.Auth` exige transporte HTTP: combinar `Auth` com um transporte não
  HTTP (por exemplo, um comando stdio) é erro de configuração, não algo que
  falha silenciosamente.
- Um `tool.Toolset` (não um `tool.Tool`) é o tipo devolvido — o agente
  recebe uma coleção de tools resolvida em runtime, cujo conteúdo (nomes,
  schemas) só se conhece depois de consultar o server.

## Próximo lab

[Lab 18 — Telemetria](../18-telemetria/README.md)
