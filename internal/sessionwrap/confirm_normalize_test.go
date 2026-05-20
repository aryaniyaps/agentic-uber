package sessionwrap

import (
	"encoding/json"
	"testing"

	"google.golang.org/adk/tool/toolconfirmation"
)

func TestNormalizeConfirmationResponseYes(t *testing.T) {
	out := normalizeConfirmationResponse(map[string]any{"response": "yes"})
	raw, ok := out["response"].(string)
	if !ok {
		t.Fatalf("response = %#v", out)
	}
	var tc toolconfirmation.ToolConfirmation
	if err := json.Unmarshal([]byte(raw), &tc); err != nil || !tc.Confirmed {
		t.Fatalf("got %#v err=%v", tc, err)
	}
}

func TestNormalizeConfirmationResponseReject(t *testing.T) {
	out := normalizeConfirmationResponse(map[string]any{"response": "no"})
	raw := out["response"].(string)
	var tc toolconfirmation.ToolConfirmation
	_ = json.Unmarshal([]byte(raw), &tc)
	if tc.Confirmed {
		t.Fatal("want rejected")
	}
}

func TestNormalizeConfirmationResponseJSON(t *testing.T) {
	out := normalizeConfirmationResponse(map[string]any{"response": `{"confirmed":true}`})
	raw := out["response"].(string)
	var tc toolconfirmation.ToolConfirmation
	_ = json.Unmarshal([]byte(raw), &tc)
	if !tc.Confirmed {
		t.Fatal("want confirmed")
	}
}
