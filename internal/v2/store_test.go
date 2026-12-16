package v2

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "v2"), nil)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestCreateWorldFromAshKingdomSeed(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	seed := AshKingdomSeed()
	if err := store.CreateWorld(ctx, seed); err != nil {
		t.Fatalf("create world: %v", err)
	}

	world, err := store.GetWorld(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("get world: %v", err)
	}
	if world.Name != "灰烬王国" || world.HeadSeq != 1 || world.TickNo != 0 {
		t.Fatalf("unexpected world head: %+v", world)
	}

	state, err := store.State(ctx, "ash-kingdom")
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	if state.EntityCount != 17 || state.RelationCount != 7 || state.RuleCount != 18 || state.CharacterCount != 5 {
		t.Fatalf("unexpected counts: %+v", state)
	}
	if len(state.Stocks) != 15 {
		t.Fatalf("stocks = %d, want 15", len(state.Stocks))
	}
	found := false
	for _, stock := range state.Stocks {
		if stock.EntityID == "city_ash_capital" && stock.ResourceKey == "grain" && stock.Amount == 600 {
			found = true
		}
	}
	if !found {
		t.Fatalf("ash capital grain 600 not found: %+v", state.Stocks)
	}
	// V2.1 初始化：环境、城市状态、指标都必须已经就绪
	if state.Environment.Season != "spring" || state.Environment.DroughtBP <= 0 {
		t.Fatalf("environment not initialized: %+v", state.Environment)
	}
	if len(state.Cities) != 3 {
		t.Fatalf("cities = %d, want 3", len(state.Cities))
	}
	for _, city := range state.Cities {
		if city.Population <= 0 || city.Status != "active" || city.CrisisLevel != 0 {
			t.Fatalf("city not initialized: %+v", city)
		}
		if len(city.Forecast) == 0 {
			t.Fatalf("city forecast missing: %+v", city)
		}
	}

	events, err := store.Events(ctx, "ash-kingdom", 0, 50)
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %d, err = %v", len(events), err)
	}
	if events[0].Seq != 1 || events[0].Kind != "WorldCreated" {
		t.Fatalf("unexpected event: %+v", events[0])
	}
	if events[0].Payload["dynamicsVersion"] == nil {
		t.Fatalf("WorldCreated payload missing dynamicsVersion: %+v", events[0].Payload)
	}

	chars, err := store.ListCharacters(ctx, "ash-kingdom")
	if err != nil || len(chars) != 5 {
		t.Fatalf("characters = %d, err = %v", len(chars), err)
	}
	knowledge, err := store.Knowledge(ctx, "ash-kingdom", "char_han_jin")
	if err != nil || len(knowledge) != 2 {
		t.Fatalf("han knowledge = %d, err = %v", len(knowledge), err)
	}
	other, err := store.Knowledge(ctx, "ash-kingdom", "char_su_he")
	if err != nil || len(other) != 1 {
		t.Fatalf("su knowledge = %d, err = %v", len(other), err)
	}
}

func TestCreateWorldIsIdempotentByID(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	seed := AshKingdomSeed()
	if err := store.CreateWorld(ctx, seed); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := store.CreateWorld(ctx, seed); !errors.Is(err, ErrWorldExists) {
		t.Fatalf("second create err = %v, want ErrWorldExists", err)
	}
	if _, err := store.GetWorld(ctx, "missing"); !errors.Is(err, ErrWorldNotFound) {
		t.Fatalf("missing world err = %v", err)
	}
	state, _ := store.State(ctx, "ash-kingdom")
	if state.EventCount != 1 || state.World.HeadSeq != 1 {
		t.Fatalf("duplicate create wrote events: %+v", state.World)
	}
}
