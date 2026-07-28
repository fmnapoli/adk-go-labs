// spans.go turns the flat slice of finished spans OTel hands back — a
// tracetest.SpanStubs, the exact type both main() (reading the in-memory
// exporter after a live run) and main_test.go (reading it after an offline
// run) work with — into a readable tree, and defines overlaps: the one-line
// test for "these two spans were genuinely in flight at the same instant,"
// the span-level proof of concurrency this lab's tests use to complement
// Lab 09's wall-clock proof (investigators_test.go's
// TestFanOut_MaxConcurrencyTiming).
package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// overlaps reports whether spans a and b were both in flight at some common
// instant. Two half-open intervals [start,end) overlap iff each starts
// before the other ends — the standard interval-overlap test, applied here
// to span StartTime/EndTime instead of the usual numeric range.
func overlaps(a, b tracetest.SpanStub) bool {
	return a.StartTime.Before(b.EndTime) && b.StartTime.Before(a.EndTime)
}

// spanNames extracts Name from every stub, in the order given — used only to
// build readable "no span named X, have: [...]" test/assertion messages.
func spanNames(spans tracetest.SpanStubs) []string {
	names := make([]string, len(spans))
	for i, s := range spans {
		names[i] = s.Name
	}
	return names
}

// findSpan returns the first stub named name.
func findSpan(spans tracetest.SpanStubs, name string) (tracetest.SpanStub, bool) {
	for _, s := range spans {
		if s.Name == name {
			return s, true
		}
	}
	return tracetest.SpanStub{}, false
}

// children returns every span in spans whose Parent points at parent,
// sorted by StartTime — the order renderSpanTree prints siblings in.
func children(spans tracetest.SpanStubs, parent trace.SpanContext) tracetest.SpanStubs {
	var out tracetest.SpanStubs
	for _, s := range spans {
		if s.Parent.SpanID() == parent.SpanID() {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartTime.Before(out[j].StartTime) })
	return out
}

// rootSpan returns the one span in spans with no parent inside the set — the
// trace root (an invalid/zero Parent SpanContext, since nothing started it).
func rootSpan(spans tracetest.SpanStubs) (tracetest.SpanStub, bool) {
	for _, s := range spans {
		if !s.Parent.IsValid() {
			return s, true
		}
	}
	return tracetest.SpanStub{}, false
}

// renderSpanTree writes a human-readable span tree to w: each line is
// "<indent><name>  start=+<offset from root> dur=<span duration>", children
// indented under their parent and ordered by start time. Sibling spans that
// overlap the previous sibling are marked "(concurrent)" — this is what
// makes the fan-out visible directly in the printed tree, not just in the
// timestamps a reader would otherwise have to compare by hand.
func renderSpanTree(w io.Writer, spans tracetest.SpanStubs) {
	root, ok := rootSpan(spans)
	if !ok {
		_, _ = fmt.Fprintln(w, "(no root span found — was the graph actually run?)")
		return
	}
	printSpanNode(w, spans, root, root.StartTime, nil, 0)
}

func printSpanNode(w io.Writer, spans tracetest.SpanStubs, s tracetest.SpanStub, t0 time.Time, prevSibling *tracetest.SpanStub, depth int) {
	indent := strings.Repeat("  ", depth)
	offset := s.StartTime.Sub(t0).Round(time.Microsecond)
	dur := s.EndTime.Sub(s.StartTime).Round(time.Microsecond)
	concurrent := ""
	if prevSibling != nil && overlaps(s, *prevSibling) {
		concurrent = "  (concurrent)"
	}
	_, _ = fmt.Fprintf(w, "%s%-28s start=+%-12s dur=%-10s%s\n", indent, s.Name, offset, dur, concurrent)

	kids := children(spans, s.SpanContext)
	var prev *tracetest.SpanStub
	for i := range kids {
		printSpanNode(w, spans, kids[i], t0, prev, depth+1)
		prev = &kids[i]
	}
}
