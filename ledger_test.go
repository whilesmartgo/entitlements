package entitlements_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/whilesmartgo/entitlements"
)

func TestGrantsAndUseAreCountedOncePerOperation(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	ledger := entitlements.From(ctx)

	if err := ledger.Consume(ctx, org, "deliveries", "delivery:w1", 1); !errors.Is(err, entitlements.ErrInsufficient) {
		t.Fatalf("consume before any grant: %v", err)
	}
	for range 2 {
		if err := ledger.Grant(ctx, org, "deliveries", "stripe:in_1", 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := ledger.Grant(ctx, org, "deliveries", "stripe:in_1", 3); !errors.Is(err, entitlements.ErrConflict) {
		t.Fatalf("replayed grant with other units: %v", err)
	}
	for range 3 {
		if err := ledger.Consume(ctx, org, "deliveries", "delivery:w1", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := ledger.Consume(ctx, org, "deliveries", "delivery:w1", 2); !errors.Is(err, entitlements.ErrConflict) {
		t.Fatalf("replayed use with other units: %v", err)
	}

	if units, err := ledger.Balance(ctx, org, "deliveries"); err != nil || units != 1 {
		t.Fatalf("balance %d, %v; want 1", units, err)
	}
	entries, err := ledger.Entries(ctx, org, "deliveries")
	if err != nil || len(entries) != 2 || entries[0].Delta != -1 || entries[1].Delta != 2 {
		t.Fatalf("entries %+v, %v", entries, err)
	}
}

func TestAllowancesAreKeptPerOwnerAndMeter(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	ledger := entitlements.From(ctx)
	if err := ledger.Grant(ctx, org, "deliveries", "grant", 5); err != nil {
		t.Fatal(err)
	}

	other := entitlements.Owner{Type: "organization", ID: "o2"}
	sameIDOtherType := entitlements.Owner{Type: "user", ID: "o1"}
	for name, consume := range map[string]func() error{
		"other owner":         func() error { return ledger.Consume(ctx, other, "deliveries", "u", 1) },
		"same id, other type": func() error { return ledger.Consume(ctx, sameIDOtherType, "deliveries", "u", 1) },
		"other meter":         func() error { return ledger.Consume(ctx, org, "exports", "u", 1) },
	} {
		if err := consume(); !errors.Is(err, entitlements.ErrInsufficient) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if units, _ := ledger.Balance(ctx, org, "deliveries"); units != 5 {
		t.Fatalf("balance %d, want 5", units)
	}
}

func TestInvalidInputIsRefused(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	ledger := entitlements.From(ctx)

	for name, err := range map[string]error{
		"zero grant":      ledger.Grant(ctx, org, "deliveries", "g", 0),
		"negative use":    ledger.Consume(ctx, org, "deliveries", "c", -1),
		"empty meter":     ledger.Grant(ctx, org, "", "g", 1),
		"empty owner":     ledger.Grant(ctx, entitlements.Owner{}, "deliveries", "g", 1),
		"blank operation": ledger.Grant(ctx, org, "deliveries", " ", 1),
		"long operation":  ledger.Grant(ctx, org, "deliveries", strings.Repeat("x", 192), 1),
	} {
		if !errors.Is(err, entitlements.ErrInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestARouteThatRunsOutAnswersPaymentRequired(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()
	if err := entitlements.From(ctx).Grant(ctx, org, "deliveries", "grant", 1); err != nil {
		t.Fatal(err)
	}

	client.PostJSON("/api/deliveries/w1", nil).AssertNoContent()
	client.PostJSON("/api/deliveries/w1", nil).AssertNoContent()
	client.PostJSON("/api/deliveries/w2", nil).AssertStatus(402).
		AssertHeader("Content-Type", "application/problem+json").
		AssertJSONPath("code", "insufficient_allowance")
}
