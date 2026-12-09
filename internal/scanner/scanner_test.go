package scanner

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AleksZyro/DepRadar/internal/model"
	"github.com/AleksZyro/DepRadar/internal/registry"
)

type blockedProvider struct {
	started chan string
	release chan struct{}
}

func (p blockedProvider) Releases(ctx context.Context, name string) ([]string, error) {
	select {
	case p.started <- name:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-p.release:
		return []string{"1.0.0"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestWorkerLimitAndCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	provider := blockedProvider{make(chan string, 3), make(chan struct{})}
	deps := []model.Dependency{
		{Ecosystem: model.NPM, Name: "one"},
		{Ecosystem: model.NPM, Name: "two"},
		{Ecosystem: model.NPM, Name: "three"},
	}
	policy, err := NewPolicy([]string{"npm:one", "npm:two", "npm:three"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := Scan(ctx, model.Inventory{Dependencies: deps}, registry.Sources{model.NPM: provider}, policy, 2)
		done <- err
	}()
	for range 2 {
		select {
		case <-provider.started:
		case <-ctx.Done():
			t.Fatal("workers did not start")
		}
	}
	select {
	case name := <-provider.started:
		t.Fatalf("request %s exceeded worker limit", name)
	case <-time.After(30 * time.Millisecond):
	}
	select {
	case provider.release <- struct{}{}:
	case <-ctx.Done():
		t.Fatal("worker failed to finish")
	}
	select {
	case <-provider.started:
	case <-ctx.Done():
		t.Fatal("remaining request did not start")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not stop the scan")
	}
}
