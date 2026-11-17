package openapi

import _ "embed"

// Spec — спецификация API, её отдаёт сервер и по ней генерируются типы фронтенда
//
//go:embed openapi.yaml
var Spec []byte
