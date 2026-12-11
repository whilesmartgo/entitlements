package entitlements_test

import (
	"os"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/whilesmartgo/entitlements"
)

var org = entitlements.Owner{Type: "organization", ID: "o1"}

func options() laravel.Options {
	return laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver, postgres.Driver, mysql.Driver},
		Packages: []laravel.Package{entitlements.New()},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Post("/deliveries/{id}", deliver)
			},
		},
	}
}

func databaseURL() string {
	if url := os.Getenv("TEST_DATABASE_URL"); url != "" {
		return url
	}

	return "sqlite::memory:"
}

func newApp(t testing.TB) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, options(), laraveltest.Env(map[string]string{"DATABASE_URL": databaseURL()}), laraveltest.RefreshDatabase)
}

func deliver(r *web.Request) *web.Response {
	if err := entitlements.From(r).Consume(r, org, "deliveries", "delivery:"+r.PathValue("id"), 1); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
