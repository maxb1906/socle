package report

import _ "embed"

// JSONSchema est le schéma JSON du rapport (draft 2020-12).
//
//go:embed schema/report-v1.schema.json
var JSONSchema []byte
