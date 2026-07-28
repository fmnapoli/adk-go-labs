package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Alert is the same shape Labs 07/08 use (labs/08-routing/triage.go:13) —
// this lab's own copy, since a package main cannot import another package
// main. The capstone's alert intake reuses it byte-for-byte on purpose: the
// point of this lab is composing what Labs 01-18 already proved, not
// inventing a new fixture shape at the door.
type Alert struct {
	Service      string
	Message      string
	ErrorRatePct float64
}

// parseAlert accepts the same format Lab 07/08 do: "service message
// errorRatePct" (three space-separated fields, e.g. "checkout-api latency
// 4.2").
func parseAlert(raw string) (Alert, error) {
	fields := strings.Fields(raw)
	if len(fields) != 3 {
		return Alert{}, fmt.Errorf(
			"expected format \"service message errorRatePct\" (3 fields), got %d field(s) in %q",
			len(fields), raw)
	}

	rate, err := strconv.ParseFloat(fields[2], 64)
	if err != nil {
		return Alert{}, fmt.Errorf("errorRatePct %q is not numeric: %w", fields[2], err)
	}
	if rate < 0 || rate > 100 {
		return Alert{}, fmt.Errorf("errorRatePct must be in [0,100], got %v", rate)
	}

	return Alert{Service: fields[0], Message: fields[1], ErrorRatePct: rate}, nil
}

// RouteInvestigate/RouteIgnore are the two routes the router LLM (Lab 08
// pattern) can dispatch to — the two StringRoute values routeAlert (main.go)
// compares Event.Routes against. Unlike Lab 08's three-way
// page/ticket/ignore split, this router only decides whether the fleet of
// investigators (Lab 09) is worth fanning out to at all: "page vs. ticket"
// is a paging-policy decision this lab does not model, "investigate vs.
// ignore" is the one that actually gates the rest of the pipeline.
const (
	RouteInvestigate = "investigate"
	RouteIgnore      = "ignore"
)
