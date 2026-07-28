package main

import (
	"strings"
	"testing"
)

// TestParseApproval restates Lab 11's approval_test.go for this lab's copy
// of the same contract: the three rejected shapes (absent, malformed,
// out-of-enum) plus the happy path in both decisions.
func TestParseApproval(t *testing.T) {
	tests := []struct {
		name        string
		raw         any
		want        Approval
		wantErr     bool
		errContains string
	}{
		{
			name: "approve sem motivo",
			raw:  map[string]any{"decision": "approve"},
			want: Approval{Decision: DecisionApprove},
		},
		{
			name: "approve com motivo",
			raw:  map[string]any{"decision": "approve", "reason": "on-call confirmou o alerta"},
			want: Approval{Decision: DecisionApprove, Reason: "on-call confirmou o alerta"},
		},
		{
			name: "reject com motivo",
			raw:  map[string]any{"decision": "reject", "reason": "aguardar postmortem"},
			want: Approval{Decision: DecisionReject, Reason: "aguardar postmortem"},
		},
		{
			name: "Approval já tipado passa direto",
			raw:  Approval{Decision: DecisionReject, Reason: "duplicado"},
			want: Approval{Decision: DecisionReject, Reason: "duplicado"},
		},
		{
			name:        "ausente: raw nil",
			raw:         nil,
			wantErr:     true,
			errContains: "missing response",
		},
		{
			name:        "malformada: string solta",
			raw:         "approve",
			wantErr:     true,
			errContains: "malformed response",
		},
		{
			name:        "malformada: array",
			raw:         []any{"approve"},
			wantErr:     true,
			errContains: "malformed response",
		},
		{
			name:        "fora do enum: decision vazia",
			raw:         map[string]any{"decision": ""},
			wantErr:     true,
			errContains: "is not one of",
		},
		{
			name:        "fora do enum: decision desconhecida",
			raw:         map[string]any{"decision": "maybe"},
			wantErr:     true,
			errContains: "is not one of",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseApproval(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseApproval(%#v) = %+v, nil, want an error containing %q", tc.raw, got, tc.errContains)
				}
				if tc.errContains != "" && !strings.Contains(err.Error(), tc.errContains) {
					t.Errorf("parseApproval(%#v) error = %q, want it to contain %q", tc.raw, err.Error(), tc.errContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseApproval(%#v) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseApproval(%#v) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}
