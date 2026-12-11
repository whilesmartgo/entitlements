package entitlements_test

import (
	"crypto/rand"
	"errors"
	ent "github.com/whilesmartgo/entitlements"
	"sync"
	"testing"
)

func TestDeliveryRetries(t *testing.T) {
	db := testDB(t)
	l := ent.Ledger{DB: db}
	ctx := t.Context()
	owner := rand.Text()
	if err := l.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := l.Consume(ctx, owner, "delivery", "wrap1", 1); !errors.Is(err, ent.ErrInsufficient) {
		t.Fatal(err)
	}
	for range 2 {
		if err := l.Grant(ctx, owner, "delivery", "payment1", 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Grant(ctx, owner, "delivery", "payment1", 3); !errors.Is(err, ent.ErrConflict) {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if err := l.Consume(ctx, owner, "delivery", "wrap1", 1); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	if n, err := l.Balance(ctx, owner, "delivery"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if err := l.Consume(ctx, "other", "delivery", "wrap2", 1); !errors.Is(err, ent.ErrInsufficient) {
		t.Fatal(err)
	}
	if err := l.Consume(ctx, owner, "exports", "wrap2", 1); !errors.Is(err, ent.ErrInsufficient) {
		t.Fatal(err)
	}
}

func TestConcurrentDeliveriesCannotSpendTheSameCredit(t *testing.T) {
	db := testDB(t)
	ledger := ent.Ledger{DB: db}
	ctx := t.Context()
	if err := ledger.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	owner := rand.Text()
	if err := ledger.Grant(ctx, owner, "delivery", "purchase", 1); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, wrap := range []string{"first", "second"} {
		go func() { <-start; results <- ledger.Consume(ctx, owner, "delivery", wrap, 1) }()
	}
	close(start)
	var accepted, refused int
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			accepted++
		case errors.Is(err, ent.ErrInsufficient):
			refused++
		default:
			t.Fatalf("consume credit: %v", err)
		}
	}
	if accepted != 1 || refused != 1 {
		t.Fatalf("accepted %d, refused %d", accepted, refused)
	}
	balance, err := ledger.Balance(ctx, owner, "delivery")
	if err != nil || balance != 0 {
		t.Fatalf("balance %d, error %v", balance, err)
	}
}
