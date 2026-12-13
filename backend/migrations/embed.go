// Package migrations embeds the SQL migration files so the API binary is
// self-contained: deploying only the binary still bootstraps the schema.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
