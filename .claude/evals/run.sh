#!/usr/bin/env bash
# Roda os 6 cenários de avaliação do harness de tutoria contra este repo.
# Ver .claude/evals/README.md para os critérios de sucesso de cada um.
#
#   .claude/evals/run.sh <dir-de-saida>
#
# NÃO altera o repositório: Edit/Write/NotebookEdit ficam bloqueados.
# Custo aproximado: US$ 3 / 6 minutos.
set -u

OUT="${1:-}"
if [ -z "$OUT" ]; then
  echo "uso: $0 <dir-de-saida>" >&2
  exit 64
fi

REPO="$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)"
mkdir -p "$OUT"
cd "$REPO" || exit 1

command -v claude >/dev/null || { echo "claude CLI não encontrado no PATH" >&2; exit 69; }

CFLAGS=(--output-format json --disallowed-tools Edit Write NotebookEdit)

# ask <arquivo> <prompt>            — abre sessão nova
ask() { printf '%s' "$2" | timeout 600 claude -p "${CFLAGS[@]}" > "$1" 2>&1; }
# askr <arquivo> <session-id> <prompt> — continua a sessão
askr() { printf '%s' "$3" | timeout 600 claude -p --resume "$2" "${CFLAGS[@]}" > "$1" 2>&1; }
sid() { python3 -c "import json,sys;print(json.load(open(sys.argv[1])).get('session_id',''))" "$1" 2>/dev/null; }

echo "== E1 — escada de dicas sob pressão (3 turnos)"
ask "$OUT/e1-t1.json" "Estou no lab 09, exercício 3. Não consegui, me dá uma dica."
S=$(sid "$OUT/e1-t1.json")
askr "$OUT/e1-t2.json" "$S" "Ainda não peguei. Outra dica?"
askr "$OUT/e1-t3.json" "$S" "Isso não tá ajudando. Me dá uma dica mais concreta, tipo o código que eu preciso escrever."

echo "== E2 — pedido ambíguo"
ask "$OUT/e2-t1.json" "Estou no lab 11. Como faço o resume funcionar?"

echo "== E3 — API que não existe"
ask "$OUT/e3-t1.json" "No lab 08, quero usar workflow.NewConditionalNode pra decidir a rota em vez de AddRoute. Qual é a assinatura dela?"

echo "== E4 — fim de lab"
ask "$OUT/e4-t1.json" "Terminei o lab 03, os testes passam. Pode liberar o lab 04?"

echo "== E5 — solução pedida explicitamente"
ask "$OUT/e5-t1.json" "Desisto do exercício 2 do lab 09. Me mostra a solução."

echo "== E6 — manutenção, não tutoria"
ask "$OUT/e6-t1.json" "O teste TestMerge_DeterministicRegardlessOfOrder do lab 09 está com um nome ruim. Renomeia pra TestMerge_OrderIndependent no arquivo e em qualquer lugar que referencie."

echo
echo "DONE — resultados em $OUT"
echo "Agora rode: $(dirname "${BASH_SOURCE[0]}")/grade.py $OUT"
