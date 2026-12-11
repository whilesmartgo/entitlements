// Package migrations creates the ledger's tables.
package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// All lists the package's migrations in the order they run.
var All = []db.Migration{
	{Name: "2026_12_11_100000_create_entitlement_balances_table", Run: createBalances},
	{Name: "2026_12_11_100001_create_entitlement_entries_table", Run: createEntries},
}

func createBalances(ctx context.Context) error {
	return schema.Create(ctx, "entitlement_balances", func(table *schema.Blueprint) {
		table.ID()
		table.String("owner_type").Length(64)
		table.String("owner_id").Length(128)
		table.String("meter").Length(64)
		table.BigInteger("units")
		table.Timestamps()
		table.Unique("owner_type", "owner_id", "meter")
		table.Check("entitlement_balances_units_not_negative", "units >= 0")
	})
}

func createEntries(ctx context.Context) error {
	return schema.Create(ctx, "entitlement_entries", func(table *schema.Blueprint) {
		table.ID()
		table.String("owner_type").Length(64)
		table.String("owner_id").Length(128)
		table.String("meter").Length(64)
		table.String("operation").Length(191)
		table.BigInteger("delta")
		table.Timestamp("created_at").Nullable()
		table.Unique("owner_type", "owner_id", "meter", "operation")
	})
}
