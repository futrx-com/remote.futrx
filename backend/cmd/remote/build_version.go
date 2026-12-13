package main

// buildVersion is the release this binary was built as. The release and QA
// builds stamp it with
//
//	-ldflags "-X main.buildVersion=<release>"
//
// and it stays "dev" for ad-hoc `go build` and `go run`. main hands it to the
// wiring as CurrentVersion; nothing else reads it.
var buildVersion = "dev"
