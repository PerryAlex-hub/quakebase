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

//go:embed double/schema.sql
var DoubleSchema string

//go:embed double/pay.sql
var DoublePay string

//go:embed double/safe-pay.sql
var DoubleSafePay string

//go:embed owners/schema.sql
var OwnersSchema string

//go:embed owners/ana-leaves.sql
var OwnersAna string

//go:embed owners/ben-leaves.sql
var OwnersBen string

//go:embed owners/safe-ana-leaves.sql
var OwnersSafeAna string

//go:embed owners/safe-ben-leaves.sql
var OwnersSafeBen string
