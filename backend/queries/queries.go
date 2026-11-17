package queries

import _ "embed"

// Reports — текст запросов отчётов: его показывают рядом с данными
//
//go:embed reports.sql
var Reports string
