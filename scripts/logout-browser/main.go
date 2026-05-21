// One-off: clear Uber browser session for a fresh manual test.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/aryaniyaps/agentic-uber/internal/adapters"
	"github.com/aryaniyaps/agentic-uber/internal/platform"
)

func main() {
	_ = godotenv.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	adapter, err := platform.NewMarketplaceAdapterFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	capable, ok := adapter.(adapters.AuthCapable)
	if !ok {
		log.Fatalf("marketplace %q does not support logout", adapter.PlatformID())
	}
	if err := capable.Logout(ctx); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Logged out: cleared ~/.striderlabs/uber session files and encrypted browser session.")
	os.Exit(0)
}
