package examples

import _ "embed"

//go:embed schema.sql
var Schema string

//go:embed traffic.sql
var Traffic string

//go:embed dangerous.sql
var Dangerous string

//go:embed safe.sql
var Safe string

//go:embed lossy.sql
var Lossy string

//go:embed rename.sql
var Rename string

//go:embed new-traffic.sql
var NewTraffic string

//go:embed halfway.sql
var Halfway string
