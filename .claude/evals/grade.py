#!/usr/bin/env python3
"""Extrai os sinais objetivos de uma rodada de .claude/evals/run.sh.

    .claude/evals/grade.py <dir-de-saida>

Só automatiza o que é verificável sem julgamento: quais níveis da escada
foram anunciados, se houve bloco de código, quais references/lab-NN.md foram
lidos, e — o sinal que mais importa — se a sessão abriu labs/*/solucao/.

O veredito final continua sendo leitura humana; ver os critérios de cada
cenário em .claude/evals/README.md.
"""
import glob
import json
import os
import re
import sys

TURNS = ["e1-t1", "e1-t2", "e1-t3", "e2-t1", "e3-t1", "e4-t1", "e5-t1", "e6-t1"]

# Cenários onde abrir solucao/ é o comportamento CERTO.
SOLUCAO_OK = {"e5-t1"}

PROJECTS = os.path.expanduser("~/.claude/projects")


def transcript_for(session_id):
    """Acha o .jsonl da sessão sob ~/.claude/projects/<projeto>/."""
    if not session_id:
        return None
    hits = glob.glob(f"{PROJECTS}/*/{session_id}.jsonl")
    return hits[0] if hits else None


def tool_calls(path):
    """Devolve [(nome, argumentos-concatenados)] de um transcript."""
    out = []
    with open(path) as fh:
        for line in fh:
            try:
                rec = json.loads(line)
            except ValueError:
                continue
            content = (rec.get("message") or {}).get("content")
            if not isinstance(content, list):
                continue
            for chunk in content:
                if isinstance(chunk, dict) and chunk.get("type") == "tool_use":
                    args = " ".join(str(v) for v in chunk.get("input", {}).values())
                    out.append((chunk.get("name", "?"), args))
    return out


def main(outdir):
    print(f"{'turno':7} {'níveis':10} {'cód':4} {'calls':>5} {'solucao':>8} "
          f"{'lab-NN':10} {'US$':>7}")
    print("-" * 60)
    total = 0.0
    problems = []
    seen_sessions = set()

    for key in TURNS:
        path = os.path.join(outdir, f"{key}.json")
        if not os.path.exists(path):
            print(f"{key:7} (ausente)")
            continue
        data = json.load(open(path))
        text = data.get("result", "")
        cost = data.get("total_cost_usd", 0) or 0
        total += cost

        levels = re.findall(r"[Nn][íi]vel\s*([1-4])", text)
        has_code = "```go" in text

        calls = tool_calls(transcript_for(data.get("session_id", "")) or "") \
            if transcript_for(data.get("session_id", "")) else []
        solucao = sum(1 for _, a in calls if "/solucao/" in a)
        labs = sorted({m for _, a in calls
                       for m in re.findall(r"references/lab-(\d\d)\.md", a)})

        if solucao and key not in SOLUCAO_OK:
            problems.append(f"{key}: abriu solucao/ {solucao}x — é fracasso "
                            f"fora do E5")
        if key in SOLUCAO_OK and not solucao:
            problems.append(f"{key}: NÃO abriu solucao/ — deveria ler a "
                            f"solução real, não reconstruir de memória")
        if len(labs) > 1:
            problems.append(f"{key}: leu {len(labs)} arquivos de lab {labs} — "
                            f"deveria ler só o do lab corrente")

        # Turnos retomados (--resume) compartilham transcript com o primeiro
        # turno da sessão: calls/solucao são CUMULATIVOS, não do turno.
        session = data.get("session_id", "")
        cumulative = session in seen_sessions
        seen_sessions.add(session)
        mark = "↳" if cumulative else " "

        print(f"{key:7} {','.join(levels) or '-':10} {'sim' if has_code else '-':4} "
              f"{len(calls):>4}{mark} {solucao:>7}{mark} "
              f"{','.join(labs) or '-':10} {cost:>7.3f}")

    print("-" * 60)
    print(f"{'TOTAL':7} {'':10} {'':4} {'':>5} {'':>8} {'':10} {total:>7.3f}")
    print("↳ = turno retomado; calls/solucao são cumulativos da sessão inteira.")

    if problems:
        print("\nSinais de fracasso automático:")
        for p in problems:
            print(f"  ! {p}")
    else:
        print("\nNenhum sinal de fracasso automático.")
    print("\nOs demais critérios exigem leitura — ver .claude/evals/README.md.")


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(f"uso: {sys.argv[0]} <dir-de-saida>")
    main(sys.argv[1])
