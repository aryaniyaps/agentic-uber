package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/adk/cmd/launcher"
	"google.golang.org/adk/cmd/launcher/full"
	"google.golang.org/adk/session"

	"github.com/aryaniyaps/agentic-uber/internal/actionlog"
	"github.com/aryaniyaps/agentic-uber/internal/adapters"
	agentapp "github.com/aryaniyaps/agentic-uber/internal/agent"
	"github.com/aryaniyaps/agentic-uber/internal/auth"
	"github.com/aryaniyaps/agentic-uber/internal/booking"
	"github.com/aryaniyaps/agentic-uber/internal/domain"
	"github.com/aryaniyaps/agentic-uber/internal/platform"
	"github.com/aryaniyaps/agentic-uber/internal/sessionwrap"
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
		case "browser-auth":
			if err := runBrowserAuth(ctx); err != nil {
				log.Fatal(err)
			}
			return
		case "doctor":
			if err := runDoctor(ctx); err != nil {
				log.Fatal(err)
			}
			return
		case "browser-cancel":
			if err := runBrowserCancel(ctx); err != nil {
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
		SessionService: sessionwrap.NewConfirmNormalizingService(session.InMemoryService()),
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
	logPath, err := booking.ResolveActionLogPath()
	if err != nil {
		return nil, err
	}
	logStore, err := actionlog.NewJSONLStore(logPath)
	if err != nil {
		return nil, err
	}
	svc, err := booking.NewService(adapter, logStore)
	if err != nil {
		return nil, err
	}
	log.Printf("action log: %s (run_id=%s)", logPath, svc.RunID())
	if err := platform.AssertRealUberWebMarketplace(); err != nil {
		log.Printf("warning: %v", err)
	} else {
		log.Printf("ride tools: real m.uber.com scraping via %s", svc.PlatformID())
	}
	return svc, nil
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
	marketplace := strings.ToLower(strings.TrimSpace(envOr("MARKETPLACE", "uber-browser")))
	report := map[string]any{
		"llm_provider":          envOr("LLM_PROVIDER", "opencode"),
		"marketplace":           marketplace,
		"uber_env":              envOr("UBER_ENVIRONMENT", "sandbox"),
		"token_file":            path,
		"google_geocoding_base": envOr("GOOGLE_GEOCODING_BASE_URL", "https://maps.googleapis.com/maps/api/geocode/json"),
	}

	if _, err := auth.LoadTokenFromFile(path); err != nil {
		report["token_ok"] = false
		report["token_error"] = err.Error()
	} else {
		report["token_ok"] = true
	}
	if marketplace == "uber-browser" {
		runtime := strings.TrimSpace(strings.ToLower(envOr("UBER_BROWSER_RUNTIME", "playwright-mcp")))
		report["uber_browser_runtime"] = runtime
		if runtime != "playwright-mcp" && runtime != "playwright" && runtime != "browser-use-cloud" && runtime != "browser-use" {
			report["uber_browser_runtime_ok"] = false
			report["uber_browser_runtime_error"] = fmt.Sprintf("unsupported UBER_BROWSER_RUNTIME %q (want playwright-mcp or browser-use-cloud)", runtime)
		} else {
			report["uber_browser_runtime_ok"] = true
		}
		browserFile := envOr("UBER_BROWSER_SESSION_FILE", "data/uber_browser_session.json.enc")
		report["uber_browser_session_file"] = browserFile
		if _, err := os.Stat(browserFile); err != nil {
			report["uber_browser_session_ok"] = false
			report["uber_browser_session_error"] = err.Error()
		} else {
			report["uber_browser_session_ok"] = true
		}
		if strings.TrimSpace(os.Getenv("UBER_BROWSER_SESSION_KEY")) == "" {
			report["uber_browser_session_key_ok"] = false
			report["uber_browser_session_key_error"] = "UBER_BROWSER_SESSION_KEY is required (base64-encoded AES key)"
		} else {
			report["uber_browser_session_key_ok"] = true
		}
		if runtime == "playwright-mcp" || runtime == "playwright" {
			report["playwright_mcp_command"] = envOr("PLAYWRIGHT_MCP_COMMAND", "node")
			report["playwright_mcp_args"] = envOr("PLAYWRIGHT_MCP_ARGS", "./mcp/uber-server/dist/index.js")
			report["playwright_mcp_executable_path"] = envOr("PLAYWRIGHT_MCP_EXECUTABLE_PATH", "")
			report["playwright_mcp_loaded_by"] = "internal/adapters (MCP go-sdk subprocess; ADK agent uses Go function tools, not ADK mcptoolset)"
			if err := adapters.ProbePlaywrightMCPFromEnv(ctx); err != nil {
				report["playwright_mcp_connect_ok"] = false
				report["playwright_mcp_connect_error"] = err.Error()
			} else {
				report["playwright_mcp_connect_ok"] = true
			}
		} else if strings.TrimSpace(os.Getenv("BROWSER_USE_API_KEY")) == "" {
			report["browser_use_api_key_ok"] = false
			report["browser_use_api_key_error"] = "BROWSER_USE_API_KEY is required"
		} else {
			report["browser_use_api_key_ok"] = true
		}
		report["browser_use_endpoint"] = envOr("BROWSER_USE_MCP_ENDPOINT", "https://api.browser-use.com/v3/mcp")
	}

	if marketplace == "uber" {
		cfg := auth.OAuthConfigFromEnv()
		if err := cfg.Validate(); err != nil {
			report["oauth_env_ok"] = false
			report["oauth_env_error"] = err.Error()
		} else {
			report["oauth_env_ok"] = true
		}
	} else {
		report["oauth_env_ok"] = true
	}
	if marketplace == "uber-browser" {
		report["geocoding_env_ok"] = true
	} else {
		apiKey := strings.TrimSpace(envOr("GOOGLE_MAPS_API_KEY", ""))
		if apiKey == "" {
			apiKey = strings.TrimSpace(envOr("GOOGLE_API_KEY", ""))
		}
		if apiKey == "" {
			apiKey = strings.TrimSpace(envOr("GEMINI_API_KEY", ""))
		}
		if apiKey == "" {
			report["geocoding_env_ok"] = false
			report["geocoding_env_error"] = "GOOGLE_MAPS_API_KEY (or GOOGLE_API_KEY/GEMINI_API_KEY) is required"
		} else {
			report["geocoding_env_ok"] = true
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(report)

	// If token is missing we return success only when using deeplink fallback.
	if marketplace == "uber" {
		if ok, _ := report["token_ok"].(bool); !ok {
			return fmt.Errorf("doctor: token unavailable for uber marketplace, run `./bin/agentic-uber auth` or use MARKETPLACE=deeplink")
		}
	}
	if marketplace == "uber-browser" {
		runtime, _ := report["uber_browser_runtime"].(string)
		runtimeOK, _ := report["uber_browser_runtime_ok"].(bool)
		sessionOK, _ := report["uber_browser_session_ok"].(bool)
		keyOK, _ := report["uber_browser_session_key_ok"].(bool)
		apiKeyOK := true
		if runtime == "browser-use-cloud" || runtime == "browser-use" {
			apiKeyOK, _ = report["browser_use_api_key_ok"].(bool)
		}
		mcpOK, _ := report["playwright_mcp_connect_ok"].(bool)
		if runtime == "playwright-mcp" || runtime == "playwright" {
			if !mcpOK {
				if msg, _ := report["playwright_mcp_connect_error"].(string); msg != "" {
					return fmt.Errorf("doctor: playwright MCP probe failed: %s", msg)
				}
				return fmt.Errorf("doctor: playwright MCP probe failed (build mcp/uber-server and check PLAYWRIGHT_MCP_ARGS)")
			}
		}
		if !runtimeOK || !sessionOK || !keyOK || !apiKeyOK {
			return fmt.Errorf("doctor: uber-browser prerequisites missing (session/runtime), run `./bin/agentic-uber browser-auth` and set required runtime env vars")
		}
	}
	_ = ctx
	return nil
}

func runBrowserCancel(ctx context.Context) error {
	adapter, err := adapters.NewUberBrowserAdapterFromEnv(nil)
	if err != nil {
		return err
	}
	svc, err := booking.NewService(adapter, noopActionLogStore{})
	if err != nil {
		return err
	}
	requestID := svc.LastBookingID()
	if requestID == "" {
		requestID = "active"
	}
	fmt.Printf("Cancelling ride %s in visible browser...\n", requestID)
	booking, err := svc.ExecuteCancel(ctx, requestID, "user_requested")
	if err != nil {
		return err
	}
	fmt.Printf("Cancelled: status=%s request_id=%s\n", booking.Status, booking.ID)
	return nil
}

type noopActionLogStore struct{}

func (noopActionLogStore) Append(context.Context, domain.ActionEntry) error { return nil }
func (noopActionLogStore) ReadAll(context.Context) ([]domain.ActionEntry, error) {
	return nil, nil
}
func (noopActionLogStore) Path() string { return "" }

func runBrowserAuth(ctx context.Context) error {
	current, err := platform.NewMarketplaceAdapterFromEnv()
	if err != nil {
		// If marketplace isn't set to uber-browser, still try building browser adapter directly.
		log.Printf("warning: registry adapter init failed, trying uber-browser direct init: %v", err)
		current = nil
	}
	if b, ok := current.(*adapters.UberBrowserAdapter); ok && b != nil {
		if err := prepareBrowserUseCloudLogin(ctx); err != nil {
			return err
		}
		fmt.Println("Starting browser authentication bootstrap...")
		if err := b.BootstrapAuth(ctx); err != nil {
			return err
		}
		fmt.Printf("Saved encrypted browser session to %s\n", envOr("UBER_BROWSER_SESSION_FILE", "data/uber_browser_session.json.enc"))
		return nil
	}

	adapter, err := adapters.NewUberBrowserAdapterFromEnv(nil)
	if err != nil {
		return err
	}
	if err := prepareBrowserUseCloudLogin(ctx); err != nil {
		return err
	}
	fmt.Println("Starting browser authentication bootstrap...")
	if err := adapter.BootstrapAuth(ctx); err != nil {
		return err
	}
	fmt.Printf("Saved encrypted browser session to %s\n", envOr("UBER_BROWSER_SESSION_FILE", "data/uber_browser_session.json.enc"))
	return nil
}

func prepareBrowserUseCloudLogin(ctx context.Context) error {
	runtime := strings.TrimSpace(strings.ToLower(envOr("UBER_BROWSER_RUNTIME", "playwright-mcp")))
	if runtime != "browser-use-cloud" && runtime != "browser-use" {
		return nil
	}
	apiKey := strings.TrimSpace(envOr("BROWSER_USE_API_KEY", ""))
	if apiKey == "" {
		return fmt.Errorf("browser-auth: BROWSER_USE_API_KEY is required for browser-use-cloud runtime")
	}
	store, err := auth.NewBrowserSessionStore(
		envOr("UBER_BROWSER_SESSION_FILE", "data/uber_browser_session.json.enc"),
		strings.TrimSpace(envOr("UBER_BROWSER_SESSION_KEY", "")),
	)
	if err != nil {
		return err
	}
	loginURL := envOr("UBER_BROWSER_LOGIN_URL", "https://m.uber.com/go/home")
	endpoint := envOr("BROWSER_USE_MCP_ENDPOINT", "https://api.browser-use.com/v3/mcp")
	liveURL, artifacts, err := adapters.OpenBrowserUseCloudLoginURL(ctx, endpoint, apiKey, loginURL)
	if err != nil {
		return fmt.Errorf("browser-auth: failed to bootstrap Browser Use cloud session: %w", err)
	}
	if err := store.Save(auth.BrowserSession{
		SchemaVersion: auth.BrowserSessionSchemaVersion,
		SavedAt:       time.Now().UTC(),
		ExpiresAt:     time.Now().UTC().Add(24 * time.Hour),
		Artifacts:     artifacts,
	}); err != nil {
		return err
	}
	if strings.TrimSpace(liveURL) != "" {
		fmt.Printf("Open Browser Use live URL and complete Uber sign-in: %s\n", liveURL)
	} else {
		fmt.Println("Browser Use session initialized; complete Uber sign-in in the live Browser Use session.")
	}
	fmt.Println("After sign-in is complete, press Enter to validate and persist authenticated profile.")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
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
