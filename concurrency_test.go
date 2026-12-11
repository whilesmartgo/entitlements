package entitlements_test

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/str"

	"github.com/whilesmartgo/entitlements"
)

// These tests need writes that other connections see, so they run outside
// RefreshDatabase's uncommitted transaction, against a real server.
func committedApp(t *testing.T) *laraveltest.Client {
	t.Helper()
	if os.Getenv("TEST_DATABASE_URL") == "" {
		t.Skip("set TEST_DATABASE_URL to a disposable PostgreSQL or MySQL database")
	}
	client := laraveltest.New(t, options(), laraveltest.Env(map[string]string{"DATABASE_URL": databaseURL()}))
	client.Command("migrate:fresh --force").AssertSuccessful()

	return client
}

func race(n int, fn func(i int) error) []error {
	start := make(chan struct{})
	errs := make([]error, n)
	var group sync.WaitGroup
	for i := range n {
		group.Go(func() {
			<-start
			errs[i] = fn(i)
		})
	}
	close(start)
	group.Wait()

	return errs
}

func TestConcurrentUsesCannotSpendTheSameCredit(t *testing.T) {
	client := committedApp(t)
	ctx := client.Context()
	ledger := entitlements.From(ctx)
	owner := entitlements.Owner{Type: "organization", ID: str.ULID()}
	if err := ledger.Grant(ctx, owner, "deliveries", "grant", 3); err != nil {
		t.Fatal(err)
	}

	errs := race(12, func(i int) error {
		return ledger.Consume(ctx, owner, "deliveries", fmt.Sprintf("delivery:%d", i), 1)
	})

	var accepted, refused int
	for _, err := range errs {
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, entitlements.ErrInsufficient):
			refused++
		default:
			t.Fatalf("consume: %v", err)
		}
	}
	if accepted != 3 || refused != 9 {
		t.Fatalf("accepted %d, refused %d; want 3 and 9", accepted, refused)
	}
	if units, err := ledger.Balance(ctx, owner, "deliveries"); err != nil || units != 0 {
		t.Fatalf("balance %d, %v; want 0", units, err)
	}
}

func TestConcurrentRetriesOfOneOperationCountOnce(t *testing.T) {
	client := committedApp(t)
	ctx := client.Context()
	ledger := entitlements.From(ctx)
	owner := entitlements.Owner{Type: "organization", ID: str.ULID()}

	for _, err := range race(8, func(int) error { return ledger.Grant(ctx, owner, "deliveries", "stripe:in_1", 5) }) {
		if err != nil {
			t.Fatalf("first grants racing: %v", err)
		}
	}
	for _, err := range race(8, func(int) error { return ledger.Consume(ctx, owner, "deliveries", "delivery:w1", 2) }) {
		if err != nil {
			t.Fatalf("retried use: %v", err)
		}
	}
	if units, err := ledger.Balance(ctx, owner, "deliveries"); err != nil || units != 3 {
		t.Fatalf("balance %d, %v; want 3", units, err)
	}
	if entries, err := ledger.Entries(ctx, owner, "deliveries"); err != nil || len(entries) != 2 {
		t.Fatalf("entries %+v, %v; want 2", entries, err)
	}
}
