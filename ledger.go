package entitlements

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// Owner is the record that holds an allowance, such as an organization.
type Owner struct {
	Type string
	ID   string
}

// Entry is one recorded grant (positive delta) or consumption (negative).
type Entry struct {
	ID        int64      `json:"-"`
	OwnerType string     `json:"owner_type"`
	OwnerID   string     `json:"owner_id"`
	Meter     string     `json:"meter"`
	Operation string     `json:"operation"`
	Delta     int64      `json:"delta"`
	CreatedAt *time.Time `json:"created_at"`
}

// TableName names the entries table.
func (Entry) TableName() string { return "entitlement_entries" }

const attempts = 3

// Balance returns the units owner has left on meter.
func (l *Ledger) Balance(ctx context.Context, owner Owner, meter string) (int64, error) {
	if !valid(owner, meter, "x") {
		return 0, ErrInput
	}
	units, err := balances(owner, meter).Value[int64](ctx, "units")
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}

	return units, err
}

// Entries returns owner's recorded operations on meter, newest first.
func (l *Ledger) Entries(ctx context.Context, owner Owner, meter string) ([]Entry, error) {
	if !valid(owner, meter, "x") {
		return nil, ErrInput
	}

	return model.Query[Entry]().
		Where("owner_type", "=", owner.Type).
		Where("owner_id", "=", owner.ID).
		Where("meter", "=", meter).
		OrderByDesc("id").
		Get(ctx)
}

// Grant adds units to owner's meter once per operation. Name operations
// after the business event, such as "stripe:in_123". Repeating an operation
// with the same units does nothing; with different units it returns
// ErrConflict.
func (l *Ledger) Grant(ctx context.Context, owner Owner, meter, operation string, units int64) error {
	if units <= 0 {
		return ErrInput
	}

	return apply(ctx, owner, meter, operation, units)
}

// Consume takes units from owner's meter once per operation, or returns
// ErrInsufficient and records nothing when the balance can't cover them.
// Repeating a recorded operation with the same units does nothing.
func (l *Ledger) Consume(ctx context.Context, owner Owner, meter, operation string, units int64) error {
	if units <= 0 {
		return ErrInput
	}

	return apply(ctx, owner, meter, operation, -units)
}

func apply(ctx context.Context, owner Owner, meter, operation string, delta int64) error {
	if !valid(owner, meter, operation) {
		return ErrInput
	}

	return db.TransactionWithAttempts(ctx, attempts, func(ctx context.Context) error {
		now := date.Now(ctx)
		balance := balances(owner, meter)
		// The upsert takes the balance row's write lock before anything is
		// read, so operations on one owner and meter run one at a time.
		_, err := db.Table("entitlement_balances").UpsertSet(ctx,
			[]db.Values{{"owner_type": owner.Type, "owner_id": owner.ID, "meter": meter, "units": 0, "created_at": now, "updated_at": now}},
			[]string{"owner_type", "owner_id", "meter"},
			db.Values{"units": db.Raw("entitlement_balances.units")},
		)
		if err != nil {
			return err
		}
		if _, err := balance.LockForUpdate().Value[int64](ctx, "units"); err != nil {
			return err
		}
		recorded, err := db.Table("entitlement_entries").
			Where("owner_type", "=", owner.Type).
			Where("owner_id", "=", owner.ID).
			Where("meter", "=", meter).
			Where("operation", "=", operation).
			LockForUpdate().
			Value[int64](ctx, "delta")
		if err == nil {
			if recorded != delta {
				return ErrConflict
			}

			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		changed, err := balance.
			Where("units", ">=", max(0, -delta)).
			Update(ctx, db.Values{"units": db.Raw("units + ?", delta), "updated_at": now})
		if err != nil {
			return err
		}
		if changed == 0 {
			return ErrInsufficient
		}

		return db.Table("entitlement_entries").Insert(ctx, db.Values{
			"owner_type": owner.Type, "owner_id": owner.ID, "meter": meter,
			"operation": operation, "delta": delta, "created_at": now,
		})
	})
}

// Limits keep the unique keys within MySQL's index size in utf8mb4.
const (
	maxOwnerType = 64
	maxOwnerID   = 128
	maxMeter     = 64
	maxOperation = 191
)

func valid(owner Owner, meter, operation string) bool {
	return part(owner.Type, maxOwnerType) && part(owner.ID, maxOwnerID) &&
		part(meter, maxMeter) && part(operation, maxOperation)
}

func part(value string, limit int) bool {
	return value != "" && len(value) <= limit && strings.TrimSpace(value) == value
}

func balances(owner Owner, meter string) *db.Query {
	return db.Table("entitlement_balances").
		Where("owner_type", "=", owner.Type).
		Where("owner_id", "=", owner.ID).
		Where("meter", "=", meter)
}
