package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
	"google.golang.org/adk/session"

	"github.com/aryaniyaps/agentic-uber/internal/actionlog"
	agentapp "github.com/aryaniyaps/agentic-uber/internal/agent"
	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/platform"
)

func main() {
	// Load local .env for CLI usage; existing environment variables still take precedence.
	_ = godotenv.Load()

	ctx := context.Background()

	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "auth":
			if err := runAuth(ctx); err != nil {
				log.Fatal(err)
			}
			return
		case "doctor":
			if err := runDoctor(ctx); err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	svc, err := newBookingService()
	if err != nil {
		log.Fatal(err)
	}
	a, err := agentapp.Build(ctx, svc)
	if err != nil {
		log.Fatal(err)
	}

	cfg := &launcher.Config{
		AgentLoader:    agentapp.NewSingleLoader(a),
		SessionService: session.InMemoryService(),
	}
	var callbackServer *auth.CallbackServer
	if shouldStartCallbackServer(args) {
		callbackServer, err = auth.NewCallbackServer(auth.OAuthConfigFromEnv().RedirectURL)
		if err != nil {
			log.Fatal(err)
		}
		defer func() {
			closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := callbackServer.Close(closeCtx); err != nil {
				log.Printf("callback server shutdown warning: %v", err)
			}
		}()
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, cfg, args); err != nil {
		log.Fatalf("launcher failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}

func newBookingService() (*booking.Service, error) {
	adapter, err := platform.NewMarketplaceAdapterFromEnv()
	if err != nil {
		return nil, err
	}
	logPath := filepath.Join("logs", "runs", time.Now().UTC().Format("20060102T150405Z")+".jsonl")
	logStore, err := actionlog.NewJSONLStore(logPath)
	if err != nil {
		return nil, err
	}
	return booking.NewService(adapter, logStore)
}

func runAuth(ctx context.Context) error {
	cfg := auth.OAuthConfigFromEnv()
	callbackServer, err := auth.NewCallbackServer(cfg.RedirectURL)
	if err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if closeErr := callbackServer.Close(closeCtx); closeErr != nil {
			log.Printf("callback server shutdown warning: %v", closeErr)
		}
	}()

	url, state, err := cfg.AuthorizeURL()
	if err != nil {
		return err
	}
	fmt.Println("Open this URL in your browser and complete Uber OAuth:")
	fmt.Println(url)
	fmt.Printf("\nExpected state: %s\n", state)
	fmt.Printf("Waiting for callback at %s ...\n", cfg.RedirectURL)

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	payload, err := callbackServer.Wait(waitCtx)
	if err != nil {
		return err
	}
	if err := payload.Validate(state); err != nil {
		return err
	}

	tok, err := cfg.ExchangeCode(ctx, payload.Code)
	if err != nil {
		return err
	}

	path := envOr("UBER_TOKEN_FILE", "data/uber_tokens.json")
	if err := auth.SaveTokenToFile(path, tok); err != nil {
		return err
	}
	fmt.Printf("Saved token to %s\n", path)
	return nil
}

func runDoctor(ctx context.Context) error {
	path := envOr("UBER_TOKEN_FILE", "data/uber_tokens.json")
	report := map[string]any{
		"llm_provider": envOr("LLM_PROVIDER", "opencode"),
		"marketplace":  envOr("MARKETPLACE", "uber"),
		"uber_env":     envOr("UBER_ENVIRONMENT", "sandbox"),
		"token_file":   path,
		"pelias_base":  envOr("PELIAS_BASE_URL", ""),
	}

	if _, err := auth.LoadTokenFromFile(path); err != nil {
		report["token_ok"] = false
		report["token_error"] = err.Error()
	} else {
		report["token_ok"] = true
	}

	cfg := auth.OAuthConfigFromEnv()
	if err := cfg.Validate(); err != nil {
		report["oauth_env_ok"] = false
		report["oauth_env_error"] = err.Error()
	} else {
		report["oauth_env_ok"] = true
	}
	if strings.TrimSpace(envOr("PELIAS_BASE_URL", "")) == "" {
		report["pelias_env_ok"] = false
		report["pelias_env_error"] = "PELIAS_BASE_URL is required"
	} else {
		report["pelias_env_ok"] = true
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)

	// If token is missing we return success only when using deeplink fallback.
	if ok, _ := report["token_ok"].(bool); !ok && strings.ToLower(envOr("MARKETPLACE", "uber")) != "deeplink" {
		return fmt.Errorf("doctor: token unavailable for uber marketplace, run `./bin/agentic-uber auth` or use MARKETPLACE=deeplink")
	}
	_ = ctx
	return nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func shouldStartCallbackServer(args []string) bool {
	if len(args) == 0 {
		return true
	}
	return strings.EqualFold(args[0], "console")
}
