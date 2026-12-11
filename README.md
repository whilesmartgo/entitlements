# Entitlement ledger

Track allowances independently for each owner and meter. Run Ledger.Migrate with the application's SQL connection before accepting usage.

Grant adds a positive number of units. Consume subtracts units when the available balance covers the request. Supply a stable operation ID from the business event, such as a paid order ID or a wrap ID. Prefix IDs by event type when issuing grants and recording usage against the same meter.

Retries with the same owner, meter, operation ID, and signed quantity count once. A changed quantity returns ErrConflict. Insufficient funds return ErrInsufficient and leave the operation available for retry after a grant.

## Tests

Run `make test` with Docker Compose. Each run starts a fresh MySQL 8.4 database and executes this package’s Go tests.
