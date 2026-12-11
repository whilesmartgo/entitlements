// Package entitlements keeps a ledger of what each owner may use: credits
// granted by purchases or plans and consumed by usage, counted per meter.
package entitlements

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/web"

	"github.com/whilesmartgo/entitlements/migrations"
)

// Ledger is the package. Install it with laravel.Options.Packages.
type Ledger struct{}

// New returns the package.
func New() *Ledger {
	return &Ledger{}
}

// Register installs the package in an application.
func (l *Ledger) Register(app *laravel.Registrar) error {
	app.Services(l)
	app.Migrations(migrations.All...)
	app.Errors(web.Errors{Render: func(_ *web.Request, err error) *web.Response { return Problem(err) }})

	return nil
}

// From returns the Ledger that ctx's application installed.
func From(ctx context.Context) *Ledger {
	return laravel.ServicesOf[*Ledger](ctx)
}
