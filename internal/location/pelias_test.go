package location

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPeliasResolverResolveLatLngFastPath(t *testing.T) {
	r, err := NewPeliasResolver("http://example.com", "", time.Second)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}

	got, err := r.Resolve(context.Background(), "37.7749,-122.4194")
	if err != nil {
		t.Fatalf("Resolve(latlng) error = %v", err)
	}
	if got.Latitude != 37.7749 || got.Longitude != -122.4194 {
		t.Fatalf("Resolve(latlng) = (%f,%f), want (%f,%f)", got.Latitude, got.Longitude, 37.7749, -122.4194)
	}
}

func TestPeliasResolverResolveSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/search" {
			t.Fatalf("path = %q, want %q", r.URL.Path, "/v1/search")
		}
		_, _ = w.Write([]byte(`{"features":[{"geometry":{"type":"Point","coordinates":[-122.3937,37.7955]},"properties":{"label":"Ferry Building, SF"}}]}`))
	}))
	defer srv.Close()

	r, err := NewPeliasResolver(srv.URL, "", time.Second)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}
	got, err := r.Resolve(context.Background(), "ferry building")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got.Address != "Ferry Building, SF" {
		t.Fatalf("address = %q, want %q", got.Address, "Ferry Building, SF")
	}
	if got.Latitude != 37.7955 || got.Longitude != -122.3937 {
		t.Fatalf("coords = (%f,%f), want (%f,%f)", got.Latitude, got.Longitude, 37.7955, -122.3937)
	}
}

func TestPeliasResolverResolveNoResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"features":[]}`))
	}))
	defer srv.Close()

	r, err := NewPeliasResolver(srv.URL, "", time.Second)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "not-a-real-place")
	if err == nil || !strings.Contains(err.Error(), "unable to resolve") {
		t.Fatalf("Resolve() error = %v, want unable to resolve", err)
	}
}

func TestPeliasResolverResolveBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	r, err := NewPeliasResolver(srv.URL, "", time.Second)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "status") {
		t.Fatalf("Resolve() error = %v, want status failure", err)
	}
}

func TestPeliasResolverResolveMalformedPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer srv.Close()

	r, err := NewPeliasResolver(srv.URL, "", time.Second)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "decode pelias response") {
		t.Fatalf("Resolve() error = %v, want decode failure", err)
	}
}

func TestPeliasResolverResolveTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(50 * time.Millisecond)
		_, _ = w.Write([]byte(`{"features":[]}`))
	}))
	defer srv.Close()

	r, err := NewPeliasResolver(srv.URL, "", 10*time.Millisecond)
	if err != nil {
		t.Fatalf("NewPeliasResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Fatalf("Resolve() error = %v, want request failure", err)
	}
}
