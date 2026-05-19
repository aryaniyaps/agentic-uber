package location

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aryaniyaps/agentic-uber/internal/domain"
)

// Resolver resolves a free-form location query into coordinates.
type Resolver interface {
	Resolve(ctx context.Context, query string) (domain.Location, error)
}

// ParseLatLng parses a "lat,lng" string when coordinates are explicitly provided.
func ParseLatLng(query string) (domain.Location, bool, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return domain.Location{}, false, fmt.Errorf("location: empty query")
	}

	parts := strings.Split(q, ",")
	if len(parts) != 2 {
		return domain.Location{}, false, nil
	}
	lat, latErr := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lng, lngErr := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if latErr != nil || lngErr != nil {
		return domain.Location{}, false, nil
	}
	return domain.Location{
		Address:   q,
		Latitude:  lat,
		Longitude: lng,
	}, true, nil
}

// HasCoordinates reports whether a location has usable coordinates.
func HasCoordinates(loc domain.Location) bool {
	// Zero-value domain.Location is the unresolved sentinel in this codebase.
	return !(loc.Latitude == 0 && loc.Longitude == 0)
}
