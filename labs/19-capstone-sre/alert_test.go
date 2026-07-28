package main

import "testing"

func TestParseAlert(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    Alert
		wantErr bool
	}{
		{
			name: "válido",
			raw:  "checkout-api latency 4.2",
			want: Alert{Service: "checkout-api", Message: "latency", ErrorRatePct: 4.2},
		},
		{
			name: "válido, zero",
			raw:  "auth-gateway ok 0",
			want: Alert{Service: "auth-gateway", Message: "ok", ErrorRatePct: 0},
		},
		{
			name: "válido, cem por cento",
			raw:  "auth-gateway outage 100",
			want: Alert{Service: "auth-gateway", Message: "outage", ErrorRatePct: 100},
		},
		{
			name:    "campos de menos",
			raw:     "checkout-api latency",
			wantErr: true,
		},
		{
			name:    "campos de mais",
			raw:     "checkout-api latency 4.2 extra",
			wantErr: true,
		},
		{
			name:    "taxa não numérica",
			raw:     "checkout-api latency alta",
			wantErr: true,
		},
		{
			name:    "taxa negativa",
			raw:     "checkout-api latency -1",
			wantErr: true,
		},
		{
			name:    "taxa acima de 100",
			raw:     "checkout-api latency 101",
			wantErr: true,
		},
		{
			name:    "vazio",
			raw:     "",
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseAlert(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseAlert(%q) = %+v, nil, want an error", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseAlert(%q) unexpected error: %v", tc.raw, err)
			}
			if got != tc.want {
				t.Errorf("parseAlert(%q) = %+v, want %+v", tc.raw, got, tc.want)
			}
		})
	}
}
