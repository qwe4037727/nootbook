package v2

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeProvider struct {
	candidate candidate
	err       error
	calls     int
}

func (f *fakeProvider) Decide(_ context.Context, _ ActorView) (candidate, error) {
	f.calls++
	if f.err != nil {
		return candidate{}, f.err
	}
	return f.candidate, nil
}

func TestActorViewFiltersPrivateKnowledge(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()

	han, err := engine.ActorView(ctx, "ash-kingdom", "char_han_jin")
	if err != nil {
		t.Fatalf("han view: %v", err)
	}
	foundCanary := false
	for _, fact := range han.Facts {
		if fact.FactKey == "canary_secret" {
			foundCanary = true
		}
	}
	if !foundCanary {
		t.Fatalf("han should see canary fact: %+v", han.Facts)
	}

	su, err := engine.ActorView(ctx, "ash-kingdom", "char_su_he")
	if err != nil {
		t.Fatalf("su view: %v", err)
	}
	for _, fact := range su.Facts {
		if fact.FactKey == "canary_secret" || fact.FactKey == "gray_port_surplus" {
			t.Fatalf("su should not see %s", fact.FactKey)
		}
	}
	for _, action := range su.AllowedActions {
		if action == "OpenGranary" {
			t.Fatal("non-lord actor must not be offered OpenGranary")
		}
	}
	if _, err := engine.ActorView(ctx, "ash-kingdom", "char_missing"); !errors.Is(err, ErrActorNotFound) {
		t.Fatalf("missing actor err = %v", err)
	}
	_ = store
}

func TestModelCandidateIsUsedWhenAvailable(t *testing.T) {
	_, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{candidate: candidate{
		ActorID: "char_han_jin", Issuer: "agent", Kind: "RequestAid", TargetID: "city_gray_port",
		Args: map[string]any{"amount": 50}, Facts: []string{"gray_port_surplus"}, Level: 3,
	}}
	engine.SetProvider(provider)
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "llm-ok", Mode: "step", Count: 1})
	if err != nil || provider.calls != 1 {
		t.Fatalf("run err = %v, calls = %d", err, provider.calls)
	}
	if result.Degraded {
		t.Fatal("successful model call must not be degraded")
	}
	events, _ := engine.store.Events(ctx, "ash-kingdom", 0, 200)
	found := false
	for _, event := range events {
		if event.Kind == "AidRequested" && strings.Contains(event.Summary, "50 石") {
			found = true
		}
	}
	if !found {
		t.Fatalf("model candidate not applied: %+v", events)
	}
	proposals, _ := engine.store.Proposals(ctx, "ash-kingdom", "executed")
	for _, proposal := range proposals {
		if proposal.Kind == "RequestAid" && proposal.Issuer == "agent" {
			return
		}
	}
	t.Fatal("agent proposal not recorded")
}

func TestModelFailureDegradesToL1(t *testing.T) {
	store, engine := seededEngine(t)
	ctx := context.Background()
	provider := &fakeProvider{err: errors.New("model timeout")}
	engine.SetProvider(provider)
	result, err := engine.Run(ctx, RunCommand{WorldID: "ash-kingdom", IdempotencyKey: "llm-fail", Mode: "step", Count: 1})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !result.Degraded {
		t.Fatal("expected degraded result")
	}
	events, _ := store.Events(ctx, "ash-kingdom", 0, 200)
	degraded, fallback := false, false
	for _, event := range events {
		if event.Kind == "AgentDegraded" {
			degraded = true
		}
		if event.Kind == "AidRequested" && strings.Contains(event.Summary, "120 石") {
			fallback = true
		}
	}
	if !degraded || !fallback {
		t.Fatalf("degraded = %v, l1 fallback = %v", degraded, fallback)
	}
}
