package main

import (
	"slices"
	"testing"
)

func TestAppendIncident(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want []string
	}{
		{
			name: "state vazio (chave ausente)",
			raw:  nil,
			want: []string{"checkout-api/SEV2"},
		},
		{
			name: "state em memória devolve []string",
			raw:  []string{"auth-gateway/SEV1"},
			want: []string{"auth-gateway/SEV1", "checkout-api/SEV2"},
		},
		{
			// Round-trip por JSON (SQLite) transforma []string em []any.
			// Este é o caso que quebra na troca de backend.
			name: "state vindo do SQLite devolve []any",
			raw:  []any{"auth-gateway/SEV1"},
			want: []string{"auth-gateway/SEV1", "checkout-api/SEV2"},
		},
		{
			name: "deduplica repetido",
			raw:  []any{"checkout-api/SEV2"},
			want: []string{"checkout-api/SEV2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := appendIncident(tc.raw, "checkout-api", "SEV2")
			if err != nil {
				t.Fatalf("appendIncident(%#v) = erro %v", tc.raw, err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("appendIncident(%#v) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestAppendIncident_RejectsUnknownShape(t *testing.T) {
	if _, err := appendIncident(42, "s", "SEV1"); err == nil {
		t.Fatal("appendIncident(42) = nil erro, want erro para tipo inesperado no state")
	}
}
