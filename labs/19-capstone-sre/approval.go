// approval.go — the human response contract for the "approve" HITL
// checkpoint, restated from Lab 11 (labs/11-human-in-the-loop/approval.go)
// almost verbatim: same two-layer validation (session.RequestInput.ResponseSchema
// first, parseApproval second), same reasons for each layer existing. The
// only change is the type name (Approval is still Approval; nothing about
// the shape needed to change for this pipeline).
package main

import (
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"
)

// ApprovalDecision is the two-position enum a human can choose.
type ApprovalDecision string

const (
	DecisionApprove ApprovalDecision = "approve"
	DecisionReject  ApprovalDecision = "reject"
)

// Approval is the human response to the "approve action" prompt.
type Approval struct {
	Decision ApprovalDecision `json:"decision"`
	Reason   string           `json:"reason,omitempty"`
}

// approvalResponseSchema — identical shape to Lab 11's, written by hand
// because jsonschema-go does not infer Enum from struct tags (only
// Description; verified against jsonschema-go/jsonschema/infer.go the same
// way Lab 11 did).
var approvalResponseSchema = &jsonschema.Schema{
	Type: "object",
	Properties: map[string]*jsonschema.Schema{
		"decision": {
			Type: "string",
			Enum: []any{string(DecisionApprove), string(DecisionReject)},
		},
		"reason": {Type: "string"},
	},
	Required: []string{"decision"},
}

// parseApproval validates raw (the value already validated against
// approvalResponseSchema by workflow.Resume) and converts it to Approval —
// same three rejected shapes as Lab 11: absent, malformed, out-of-enum.
func parseApproval(raw any) (Approval, error) {
	if raw == nil {
		return Approval{}, fmt.Errorf("parseApproval: missing response (got nil)")
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return Approval{}, fmt.Errorf("parseApproval: response is not JSON-encodable: %w", err)
	}

	var decoded struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(b, &decoded); err != nil {
		return Approval{}, fmt.Errorf("parseApproval: malformed response %s, want an object with a %q field: %w", b, "decision", err)
	}

	switch ApprovalDecision(decoded.Decision) {
	case DecisionApprove, DecisionReject:
	default:
		return Approval{}, fmt.Errorf("parseApproval: decision %q is not one of [%s %s]", decoded.Decision, DecisionApprove, DecisionReject)
	}

	return Approval{Decision: ApprovalDecision(decoded.Decision), Reason: decoded.Reason}, nil
}
