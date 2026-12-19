module github.com/MontFerret/ferret/v2/docs/maintainers/architecture/own-x2c/experiments

go 1.26.0

// Pinned to the engineering baseline e11ab2346763e0e873b0bea35af2b45122571aee,
// whose pkg/runtime and pkg/sdk are identical to released alpha.64. The driver
// in cmd/ownx2c retargets this requirement to a patched export; see README.md.
require github.com/MontFerret/ferret/v2 v2.0.0-alpha.64.0.20261204184527-e11ab2346763

require (
	github.com/MontFerret/api v1.0.0-alpha.22 // indirect
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/gobwas/glob v1.1.0 // indirect
	github.com/goccy/go-json v0.12.0 // indirect
	github.com/mattn/go-colorable v0.1.16 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/rs/zerolog v1.35.1 // indirect
	github.com/vmihailenco/msgpack/v5 v5.4.1 // indirect
	github.com/vmihailenco/tagparser/v2 v2.0.0 // indirect
	github.com/ziflex/go-options v1.7.0 // indirect
	golang.org/x/exp v0.0.0-20261014143641-f0251eb4aa3e // indirect
	golang.org/x/sys v0.49.0 // indirect
)
