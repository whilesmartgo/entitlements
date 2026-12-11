package entitlements

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Ledger struct{ DB *sql.DB }

var ErrInsufficient = errors.New("insufficient allowance")
var ErrConflict = errors.New("operation already recorded with different units")

func (l Ledger) Migrate(ctx context.Context) error {
	_, err := l.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS entitlement_balances (
 owner_id VARBINARY(255) NOT NULL, meter VARBINARY(255) NOT NULL, units BIGINT NOT NULL CHECK(units>=0), PRIMARY KEY(owner_id,meter)) ENGINE=InnoDB`)
	if err != nil {
		return err
	}
	_, err = l.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS entitlement_entries (
 owner_id VARBINARY(255) NOT NULL, meter VARBINARY(255) NOT NULL, operation_id VARBINARY(255) NOT NULL, delta BIGINT NOT NULL,
 PRIMARY KEY(owner_id,meter,operation_id)) ENGINE=InnoDB`)
	if err != nil {
		return err
	}
	return nil
}

func (l Ledger) Balance(ctx context.Context, owner, meter string) (int64, error) {
	var n int64
	err := l.DB.QueryRowContext(ctx, `SELECT units FROM entitlement_balances WHERE owner_id=? AND meter=?`, owner, meter).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

func (l Ledger) Grant(ctx context.Context, owner, meter, operation string, units int64) error {
	if units <= 0 {
		return errors.New("grant must be positive")
	}
	return l.apply(ctx, owner, meter, operation, units)
}

func (l Ledger) Consume(ctx context.Context, owner, meter, operation string, units int64) error {
	if units <= 0 {
		return errors.New("consumption must be positive")
	}
	return l.apply(ctx, owner, meter, operation, -units)
}

func (l Ledger) apply(ctx context.Context, owner, meter, operation string, delta int64) error {
	if strings.TrimSpace(owner) == "" || strings.TrimSpace(meter) == "" || strings.TrimSpace(operation) == "" {
		return errors.New("owner, meter and operation are required")
	}
	tx, err := l.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Lock the owner's balance before checking the event so concurrent retries see the committed entry.
	_, err = tx.ExecContext(ctx, `INSERT INTO entitlement_balances (owner_id,meter,units) VALUES (?,?,0)
 ON DUPLICATE KEY UPDATE units=entitlement_balances.units`, owner, meter)
	if err != nil {
		return err
	}
	var previous int64
	err = tx.QueryRowContext(ctx, "SELECT delta FROM entitlement_entries WHERE owner_id=? AND meter=? AND operation_id=? FOR UPDATE", owner, meter, operation).Scan(&previous)
	if err == nil {
		if previous != delta {
			return ErrConflict
		}
		return tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	result, err := tx.ExecContext(ctx, "UPDATE entitlement_balances SET units=units+? WHERE owner_id=? AND meter=? AND units>=?", delta, owner, meter, max(0, -delta))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrInsufficient
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO entitlement_entries (owner_id,meter,operation_id,delta) VALUES (?,?,?,?)", owner, meter, operation, delta)
	if err != nil {
		return err
	}
	return tx.Commit()
}
