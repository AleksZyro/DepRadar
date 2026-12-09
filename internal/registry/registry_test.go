package registry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviders(t *testing.T) {
	tests := []struct {
		name, path, body string
		provider         func(source) Provider
		want             []string
	}{
		{"@scope/pkg", "/@scope%2Fpkg", `{"versions":{"1.0.0":{},"2.0.0":{"deprecated":"old"}}}`, func(s source) Provider { return npm{s} }, []string{"1.0.0"}},
		{"example", "/pypi/example/json", `{"releases":{"1.0":[{"yanked":false}],"2.0":[{"yanked":true}],"3.0":[]}}`, func(s source) Provider { return pypi{s} }, []string{"1.0"}},
		{"example.com/Owner/mod", "/example.com/!owner/mod/@v/list", "v1.2.0\nv1.10.0\n", func(s source) Provider { return goProxy{s} }, []string{"v1.10.0"}},
		{"example", "/query", `{"data":[{"id":"Wrong","version":"999.0.0"},{"id":"Example","version":"2.0.0","versions":[{"version":"1.0.0"}]}]}`, func(s source) Provider { return nuget{s} }, []string{"1.0.0", "2.0.0"}},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.path == "/example.com/!owner/mod/@v/list" && r.URL.Path == "/example.com/!owner/mod/@v/v1.10.0.mod" {
					fmt.Fprint(w, "module example.com/Owner/mod\n\nretract [v1.0.0, v1.3.0]\n")
					return
				}
				if !strings.EqualFold(r.URL.EscapedPath(), tc.path) || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
					t.Errorf("unexpected request %s %s", r.Method, r.URL.EscapedPath())
				}
				if tc.path == "/query" && (r.URL.Query().Get("q") != "packageid:example" || r.URL.Query().Get("prerelease") != "false" || r.URL.Query().Get("semVerLevel") != "2.0.0") {
					t.Errorf("unexpected query %v", r.URL.Query())
				}
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			releases, err := tc.provider(source{newClient(time.Second), server.URL}).Releases(t.Context(), tc.name)
			slices.Sort(releases)
			if err != nil || !slices.Equal(releases, tc.want) {
				t.Fatalf("got %v (%v), want %v", releases, err, tc.want)
			}
		})
	}
}

func TestHTTPFailures(t *testing.T) {
	for _, tc := range []struct {
		name           string
		initial, count int
		retryAfter     string
	}{
		{"retry temporary failure", 503, 2, ""},
		{"retry rate limit", 429, 2, "0"},
		{"decline long retry window", 429, 1, "120"},
		{"missing package", 404, 1, ""},
		{"never follow redirects", 302, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.Header().Set("Retry-After", tc.retryAfter)
					w.Header().Set("Location", "/never")
					w.WriteHeader(tc.initial)
					return
				}
				fmt.Fprint(w, "ok")
			}))
			defer server.Close()
			client := newClient(time.Second)
			data, err := client.get(t.Context(), server.URL, "")
			if tc.count == 2 && (err != nil || string(data) != "ok") {
				t.Fatalf("got %q, %v", data, err)
			}
			if tc.count == 1 && err == nil {
				t.Fatal("expected an error")
			}
			if tc.initial == 404 && !errors.Is(err, ErrNotFound) {
				t.Fatalf("got %v", err)
			}
			if calls.Load() != int32(tc.count) {
				t.Fatalf("got %d requests, want %d", calls.Load(), tc.count)
			}
			if tc.retryAfter == "120" {
				if _, err := client.get(t.Context(), server.URL+"/other", ""); err == nil || calls.Load() != 1 {
					t.Fatalf("long rate limit did not block a second request: %v", err)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := newClient(time.Second).get(ctx, server.URL, "")
		done <- err
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(time.Second):
		t.Fatal("no HTTP request reached the server")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not unblock request")
	}
}
