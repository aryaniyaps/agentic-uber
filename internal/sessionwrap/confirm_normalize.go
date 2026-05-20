package sessionwrap

import (
	"context"
	"encoding/json"
	"strings"

	"google.golang.org/adk/session"
	"google.golang.org/adk/tool/toolconfirmation"
)

// ConfirmNormalizingService wraps a session.Service and fixes ADK web UI
// confirmation replies like {"response":"yes"} into proper ToolConfirmation JSON.
type ConfirmNormalizingService struct {
	inner session.Service
}

func NewConfirmNormalizingService(inner session.Service) session.Service {
	if inner == nil {
		inner = session.InMemoryService()
	}
	return &ConfirmNormalizingService{inner: inner}
}

func (s *ConfirmNormalizingService) Create(ctx context.Context, req *session.CreateRequest) (*session.CreateResponse, error) {
	return s.inner.Create(ctx, req)
}

func (s *ConfirmNormalizingService) Get(ctx context.Context, req *session.GetRequest) (*session.GetResponse, error) {
	return s.inner.Get(ctx, req)
}

func (s *ConfirmNormalizingService) List(ctx context.Context, req *session.ListRequest) (*session.ListResponse, error) {
	return s.inner.List(ctx, req)
}

func (s *ConfirmNormalizingService) Delete(ctx context.Context, req *session.DeleteRequest) error {
	return s.inner.Delete(ctx, req)
}

func (s *ConfirmNormalizingService) AppendEvent(ctx context.Context, sess session.Session, event *session.Event) error {
	if event != nil {
		normalizeConfirmationEvent(event)
	}
	return s.inner.AppendEvent(ctx, sess, event)
}

func normalizeConfirmationEvent(event *session.Event) {
	if event == nil || event.Content == nil {
		return
	}
	for _, part := range event.Content.Parts {
		if part == nil || part.FunctionResponse == nil {
			continue
		}
		fr := part.FunctionResponse
		if fr.Name != toolconfirmation.FunctionCallName || fr.Response == nil {
			continue
		}
		fr.Response = normalizeConfirmationResponse(fr.Response)
	}
}

func normalizeConfirmationResponse(resp map[string]any) map[string]any {
	if resp == nil {
		return map[string]any{"confirmed": false}
	}

	// Already correct shape: {"confirmed": true, ...}
	if _, ok := resp["confirmed"]; ok && len(resp) <= 2 {
		return resp
	}

	raw, hasResponseKey := resp["response"]
	if !hasResponseKey {
		return resp
	}

	// Web UI wraps everything in "response".
	if s, ok := raw.(string); ok {
		if tc, ok := parseToolConfirmationString(s); ok {
			return toolConfirmationMap(tc)
		}
	}

	// Fallback: marshal whole map and try again.
	b, err := json.Marshal(resp)
	if err != nil {
		return resp
	}
	if tc, ok := parseToolConfirmationString(string(b)); ok {
		return toolConfirmationMap(tc)
	}
	return resp
}

func parseToolConfirmationString(s string) (toolconfirmation.ToolConfirmation, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return toolconfirmation.ToolConfirmation{}, false
	}

	// Plain words from the ADK web confirm text box.
	switch strings.ToLower(s) {
	case "yes", "y", "approve", "approved", "confirm", "confirmed", "ok", "okay", "book", "proceed", "go ahead", "go":
		return toolconfirmation.ToolConfirmation{Confirmed: true}, true
	case "no", "n", "reject", "rejected", "deny", "denied", "cancel", "cancelled", "canceled", "stop":
		return toolconfirmation.ToolConfirmation{Confirmed: false}, true
	}

	var tc toolconfirmation.ToolConfirmation
	if err := json.Unmarshal([]byte(s), &tc); err != nil {
		return toolconfirmation.ToolConfirmation{}, false
	}
	return tc, true
}

func toolConfirmationMap(tc toolconfirmation.ToolConfirmation) map[string]any {
	b, err := json.Marshal(tc)
	if err != nil {
		if tc.Confirmed {
			return map[string]any{"confirmed": true}
		}
		return map[string]any{"confirmed": false}
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		if tc.Confirmed {
			return map[string]any{"confirmed": true}
		}
		return map[string]any{"confirmed": false}
	}
	// ADK web client path: single "response" key with JSON string value.
	return map[string]any{"response": string(b)}
}
