// Package migrations holds the package's database migrations.
package migrations

import "go.laravel.com/db"

// All are the package's migrations, which migrate runs with the application's, in name order.
var All = []db.Migration{
	{Name: "2026_12_15_000000_create_ai_usages_table", Run: createAiUsagesTable},
}
