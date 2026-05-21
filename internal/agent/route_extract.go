package agent

import (
	"regexp"
	"strings"

	adktool "google.golang.org/adk/tool"
)

var (
	routeExplicitFromRE = regexp.MustCompile(`(?i)from\s+(.+?)\s+to\s+(.+)`)
	routeSimpleToRE     = regexp.MustCompile(`(?i)^(.+?)\s+to\s+(.+)$`)
	routeTrimRE         = regexp.MustCompile(`^[,\s.]+|[,\s.]+$`)
)

// extractPickupDestination parses common ride phrasing ("from A to B", "A to B").
func extractPickupDestination(text string) (pickup, destination string, ok bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", false
	}
	var m []string
	if m = routeExplicitFromRE.FindStringSubmatch(text); len(m) < 3 {
		m = routeSimpleToRE.FindStringSubmatch(text)
	}
	if len(m) < 3 {
		return "", "", false
	}
	pickup = cleanRouteFragment(m[1])
	destination = cleanRouteFragment(m[2])
	if pickup == "" || destination == "" {
		return "", "", false
	}
	return pickup, destination, true
}

func cleanRouteFragment(s string) string {
	s = strings.TrimSpace(s)
	s = routeTrimRE.ReplaceAllString(s, "")
	// Drop trailing intent clauses the model often leaves on the destination.
	for _, cut := range []string{", cheapest", " cheapest", " please", " now"} {
		if i := strings.Index(strings.ToLower(s), cut); i > 0 {
			s = strings.TrimSpace(s[:i])
		}
	}
	return routeTrimRE.ReplaceAllString(s, "")
}

func userMessageText(ctx adktool.Context) string {
	content := ctx.UserContent()
	if content == nil {
		return ""
	}
	var parts []string
	for _, p := range content.Parts {
		if p != nil && strings.TrimSpace(p.Text) != "" {
			parts = append(parts, strings.TrimSpace(p.Text))
		}
	}
	return strings.Join(parts, "\n")
}

func mapStringArg(args map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := args[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func setMapStringArg(args map[string]any, key, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	args[key] = value
}

// enrichRouteFromUserText fills missing pickup/destination from natural-language user text.
func enrichRouteFromUserText(userText, toolName string, args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	out := make(map[string]any, len(args)+2)
	for k, v := range args {
		out[k] = v
	}

	pickup := mapStringArg(out, "pickup", "address", "location")
	destination := mapStringArg(out, "destination")

	if pickup == "" || destination == "" {
		if u, d, ok := extractPickupDestination(userText); ok {
			if pickup == "" {
				pickup = u
			}
			if destination == "" {
				destination = d
			}
		}
	}

	switch toolName {
	case "set_route":
		setMapStringArg(out, "pickup", pickup)
		setMapStringArg(out, "destination", destination)
	case "set_pickup":
		if pickup == "" {
			pickup = destination
		}
		setMapStringArg(out, "pickup", pickup)
		setMapStringArg(out, "address", pickup)
	case "set_destination":
		setMapStringArg(out, "destination", destination)
		setMapStringArg(out, "address", destination)
	}
	return out
}

// enrichRouteToolArgs fills missing pickup/destination when the LLM emitted empty tool args
// (common with some OpenCode models). Uses the current user message text.
func enrichRouteToolArgs(ctx adktool.Context, toolName string, args map[string]any) map[string]any {
	return enrichRouteFromUserText(userMessageText(ctx), toolName, args)
}

// routeTools is the set of tools that accept pickup/destination arguments (set_* only; get_ride_options must not bypass validation).
var routeTools = map[string]struct{}{
	"set_route":       {},
	"set_pickup":      {},
	"set_destination": {},
}

func isRouteTool(name string) bool {
	_, ok := routeTools[name]
	return ok
}

// beforeToolFillRouteArgs ADK callback: repair empty route tool arguments from user text.
func beforeToolFillRouteArgs(ctx adktool.Context, t adktool.Tool, args map[string]any) (map[string]any, error) {
	if t == nil || !isRouteTool(t.Name()) {
		return nil, nil
	}
	// Return enriched args only when we can add something missing.
	enriched := enrichRouteToolArgs(ctx, t.Name(), args)
	if mapStringArg(enriched, "pickup", "address", "location") == "" &&
		mapStringArg(enriched, "destination") == "" {
		return nil, nil
	}
	if mapStringArg(args, "pickup", "address", "location") != "" &&
		mapStringArg(args, "destination") != "" {
		return nil, nil
	}
	return enriched, nil
}
