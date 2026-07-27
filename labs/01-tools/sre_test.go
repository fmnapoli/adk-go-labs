package main

import (
	"math"
	"testing"
)

func TestComputeErrorBudget(t *testing.T) {
	tests := []struct {
		name          string
		args          ErrorBudgetArgs
		wantAvail     float64
		wantRemaining float64
		wantBreached  bool
		wantErr       bool
	}{
		{
			name:          "budget pela metade",
			args:          ErrorBudgetArgs{SLOTarget: 99.0, TotalRequests: 10000, FailedRequests: 50},
			wantAvail:     99.5,
			wantRemaining: 50.0, // orçamento de 1% = 100 reqs; gastou 50
			wantBreached:  false,
		},
		{
			name:          "budget intacto",
			args:          ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 100000, FailedRequests: 0},
			wantAvail:     100.0,
			wantRemaining: 100.0,
			wantBreached:  false,
		},
		{
			name:          "budget estourado",
			args:          ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 10000, FailedRequests: 50},
			wantAvail:     99.5,
			wantRemaining: -400.0, // orçamento de 0.1% = 10 reqs; gastou 50
			wantBreached:  true,
		},
		{
			name:    "total de requests zero",
			args:    ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 0, FailedRequests: 0},
			wantErr: true,
		},
		{
			name:    "falhas maiores que o total",
			args:    ErrorBudgetArgs{SLOTarget: 99.9, TotalRequests: 100, FailedRequests: 101},
			wantErr: true,
		},
		{
			name:    "SLO fora de (0,100)",
			args:    ErrorBudgetArgs{SLOTarget: 100, TotalRequests: 100, FailedRequests: 1},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := computeErrorBudget(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("computeErrorBudget(%+v) = %+v, nil; want erro", tc.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("computeErrorBudget(%+v) = erro %v; want nil", tc.args, err)
			}
			if math.Abs(got.Availability-tc.wantAvail) > 1e-9 {
				t.Errorf("Availability = %v, want %v", got.Availability, tc.wantAvail)
			}
			if math.Abs(got.BudgetRemainingPct-tc.wantRemaining) > 1e-9 {
				t.Errorf("BudgetRemainingPct = %v, want %v", got.BudgetRemainingPct, tc.wantRemaining)
			}
			if got.Breached != tc.wantBreached {
				t.Errorf("Breached = %v, want %v", got.Breached, tc.wantBreached)
			}
		})
	}
}

func TestLookupServiceStatus(t *testing.T) {
	if got := lookupServiceStatus(ServiceStatusArgs{Service: "checkout-api"}); !got.Found {
		t.Errorf("lookupServiceStatus(checkout-api).Found = false, want true")
	}
	// Case-insensitive: o LLM não garante a caixa que vai mandar.
	if got := lookupServiceStatus(ServiceStatusArgs{Service: "CHECKOUT-API"}); !got.Found {
		t.Errorf("lookupServiceStatus(CHECKOUT-API).Found = false, want true (lookup deve ser case-insensitive)")
	}
	got := lookupServiceStatus(ServiceStatusArgs{Service: "servico-inexistente"})
	if got.Found {
		t.Errorf("lookupServiceStatus(inexistente).Found = true, want false")
	}
	// Contrato importante: serviço desconhecido devolve Found=false, NÃO um
	// erro. Erro de tool vira turno de erro pro LLM; Found=false é um fato
	// que ele sabe interpretar e comunicar.
	if got.Status != "" {
		t.Errorf("Status = %q, want vazio para serviço desconhecido", got.Status)
	}
}
