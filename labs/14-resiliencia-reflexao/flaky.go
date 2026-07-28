package main

import (
	"errors"
	"fmt"
)

// ErrTransient marca uma falha do tipo que passa sozinha: um blip de rede,
// uma dependência momentaneamente sobrecarregada, um lock que outro processo
// solta em instantes. É o único tipo de erro que vale a pena tentar de novo
// sem mudar nada.
var ErrTransient = errors.New("transient dependency error")

// ErrPermanent marca uma falha que retry nenhum resolve — o equivalente SRE
// de um HTTP 4xx: o pedido em si está errado (serviço inexistente, argumento
// inválido), então repeti-lo sem mudança só repete o mesmo erro. É o erro
// usado pelo Exercício 3 (quebrado de propósito) para medir o custo de
// ignorar essa distinção.
var ErrPermanent = errors.New("permanent client error")

// flakyFailCount é quantas das primeiras tentativas flakyCall falha antes de
// suceder — simula uma dependência que blipa e se recupera sozinha,
// exatamente o cenário que ErrTransient descreve.
const flakyFailCount = 2

// flakyCall é determinística e pura: sem relógio, sem aleatoriedade, sem
// I/O. attempt é 1-indexado — a Nª ativação deste nó NESTA execução do
// grafo (quem conta é o chamador, não flakyCall). As tentativas
// 1..flakyFailCount falham com um ErrTransient embrulhado; qualquer
// tentativa depois disso sucede.
func flakyCall(attempt int) error {
	if attempt <= flakyFailCount {
		return fmt.Errorf("flaky-call: attempt %d/%d failed (dependency still recovering): %w", attempt, flakyFailCount, ErrTransient)
	}
	return nil
}

// classifyErr é o ShouldRetry usado pelos modos "default" e "tuned": só
// retry em erro transitório reconhecido como tal (via errors.Is, então um
// ErrTransient embrulhado várias camadas de fmt.Errorf("%w", ...) ainda
// classifica certo). nil, erro permanente, context.DeadlineExceeded (ver
// modo "timeout" em main.go) e qualquer erro desconhecido são todos
// não-retryable — a política aqui é um allowlist, não um blocklist: só
// reagimos ao que sabemos ser seguro repetir. Ver README Teoria para por
// que essa escolha importa mais que o valor de MaxAttempts.
func classifyErr(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrTransient)
}
