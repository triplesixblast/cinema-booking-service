package seed

import _ "embed"

//go:embed seed.sql
var sql string

func SQL() string { return sql }
