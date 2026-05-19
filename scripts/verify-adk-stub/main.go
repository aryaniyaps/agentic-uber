// Package main is a compile-only stub to verify ADK Go imports match ground-truth APIs.
// Run: go build -o /dev/null ./scripts/verify-adk-stub/...
package main

import (
	"context"

	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/tool/functiontool"
	"google.golang.org/adk/tool/toolconfirmation"
)

func main() {
	var _ llmagent.Config
	var _ functiontool.Config
	var _ toolconfirmation.ToolConfirmation
	_ = context.Background()
}
