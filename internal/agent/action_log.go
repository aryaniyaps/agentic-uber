package agent

import (
	"context"
	"encoding/json"
	"reflect"

	adktool "google.golang.org/adk/tool"

	"github.com/aryaniyaps/agentic-uber/internal/booking"
)

func toolContextDetails(ctx adktool.Context) map[string]any {
	if ctx == nil {
		return map[string]any{}
	}
	return map[string]any{
		"session_id":       ctx.SessionID(),
		"invocation_id":    ctx.InvocationID(),
		"function_call_id": ctx.FunctionCallID(),
		"user_id":          ctx.UserID(),
		"app_name":         ctx.AppName(),
	}
}

func mergeActionDetails(ctx adktool.Context, extra map[string]any) map[string]any {
	out := toolContextDetails(ctx)
	for k, v := range extra {
		out[k] = v
	}
	return out
}

func argsToLogMap(args any) map[string]any {
	if args == nil {
		return nil
	}
	b, err := json.Marshal(args)
	if err != nil {
		return map[string]any{"value": reflect.TypeOf(args).String()}
	}
	var out map[string]any
	if json.Unmarshal(b, &out) != nil {
		return map[string]any{"raw": string(b)}
	}
	return out
}

func logToolPhase(svc *booking.Service, ctx adktool.Context, phase, action string, extra map[string]any) {
	_ = svc.LogPhase(context.Background(), phase, action, mergeActionDetails(ctx, extra))
}

func logToolRequested(svc *booking.Service, ctx adktool.Context, action string, args any) {
	logToolPhase(svc, ctx, "requested", action, map[string]any{
		"request": argsToLogMap(args),
	})
}

func logToolExecuted(svc *booking.Service, ctx adktool.Context, action string, extra map[string]any) {
	logToolPhase(svc, ctx, "executed", action, extra)
}

func logToolFailed(svc *booking.Service, ctx adktool.Context, action string, err error, extra map[string]any) {
	if extra == nil {
		extra = map[string]any{}
	}
	extra["error"] = err.Error()
	logToolPhase(svc, ctx, "failed", action, extra)
}

func logToolVerified(svc *booking.Service, ctx adktool.Context, action string, extra map[string]any) {
	logToolPhase(svc, ctx, "verified", action, extra)
}
