package main

import (
	"embed"
	"io/fs"
	"os"

	// Belgrade time (schedules, report periods) needs no zoneinfo on the host.
	_ "time/tzdata"

	"sitnis/cmd"
	"sitnis/pkg/container"
)

// version is set at build time by `sienna build`
// (-ldflags "-X main.version=v1.2.3").
var version = "dev"

// apiDocs is the generated API spec (task swagger), served at /swagger/.
//
//go:embed docs/api/swagger.json
var apiDocs embed.FS

// upgrades are the per-release schema upgrade scripts, which
// `sitnis migrate` applies.
//
//go:embed docs/upgrade/*.sql
var upgrades embed.FS

// The general API information below is read by swag (task swagger) to
// generate docs/api/swagger.{json,yaml}.
//
//	@title						Sitniš API
//	@version					1.0
//	@description				Expense tracking API for receipts and manual expenses.
//	@description				Amounts are integers in minor units of the expense's currency (para for RSD); quantities are integers in thousandths.
//	@description				Errors are RFC 9457 problem details (application/problem+json) with a machine-readable "code".
//	@BasePath					/
//	@accept						json
//	@produce					json
//	@securityDefinitions.apikey	BearerAuth
//	@in							header
//	@name						Authorization
//	@description				Session token from register, login or refresh, as "Bearer <token>". Tokens last 15 minutes; refresh them with POST /api/v1/auth/refresh.
func main() {
	docs, err := fs.Sub(apiDocs, "docs/api")
	if err != nil {
		panic(err)
	}

	migrations, err := fs.Sub(upgrades, "docs/upgrade")
	if err != nil {
		panic(err)
	}

	os.Exit(cmd.Run(os.Args[1:], version, container.Resources{APIDocs: docs, Migrations: migrations}))
}
