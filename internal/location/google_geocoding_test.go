package location

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestGoogleGeocodingResolverResolveLatLngFastPath(t *testing.T) {
	r, err := NewGoogleGeocodingResolver("http://example.com", "key", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
	}

	got, err := r.Resolve(context.Background(), "37.7749,-122.4194")
	if err != nil {
		t.Fatalf("Resolve(latlng) error = %v", err)
	}
	if got.Latitude != 37.7749 || got.Longitude != -122.4194 {
		t.Fatalf("Resolve(latlng) = (%f,%f), want (%f,%f)", got.Latitude, got.Longitude, 37.7749, -122.4194)
	}
}

func TestGoogleGeocodingResolverResolveSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("address") == "" {
			t.Fatalf("missing address query")
		}
		if r.URL.Query().Get("key") != "key-1" {
			t.Fatalf("missing api key query")
		}
		_, _ = w.Write([]byte(`{"status":"OK","results":[{"formatted_address":"Ferry Building, SF","geometry":{"location":{"lat":37.7955,"lng":-122.3937}}}]}`))
	}))
	defer srv.Close()

	r, err := NewGoogleGeocodingResolver(srv.URL, "key-1", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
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

func TestGoogleGeocodingResolverResolveNoResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ZERO_RESULTS","results":[]}`))
	}))
	defer srv.Close()

	r, err := NewGoogleGeocodingResolver(srv.URL, "key", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "not-a-real-place")
	if err == nil || !strings.Contains(err.Error(), "unable to resolve") {
		t.Fatalf("Resolve() error = %v, want unable to resolve", err)
	}
}

func TestGoogleGeocodingResolverResolveBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	r, err := NewGoogleGeocodingResolver(srv.URL, "key", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "status") {
		t.Fatalf("Resolve() error = %v, want status failure", err)
	}
}

func TestGoogleGeocodingResolverResolveApiError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"REQUEST_DENIED","error_message":"API key invalid"}`))
	}))
	defer srv.Close()

	r, err := NewGoogleGeocodingResolver(srv.URL, "key", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "REQUEST_DENIED") {
		t.Fatalf("Resolve() error = %v, want REQUEST_DENIED", err)
	}
}

func TestGoogleGeocodingResolverResolveMalformedPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer srv.Close()

	r, err := NewGoogleGeocodingResolver(srv.URL, "key", time.Second)
	if err != nil {
		t.Fatalf("NewGoogleGeocodingResolver() error = %v", err)
	}
	_, err = r.Resolve(context.Background(), "foo")
	if err == nil || !strings.Contains(err.Error(), "decode google geocoding response") {
		t.Fatalf("Resolve() error = %v, want decode failure", err)
	}
}
