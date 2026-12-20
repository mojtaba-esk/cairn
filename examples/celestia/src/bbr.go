package cmd

// Excerpt from celestia-app v11.0.1-mocha cmd/celestia-appd/cmd/bbr.go
// Source commit 474efba06c1b08899ed8b7153ca4e302c17b0ad5

// FlagForceNoBBR is the documented local bypass for the BBR start check.
const FlagForceNoBBR = "force-no-bbr"

// checkBBR refuses Linux start unless congestion control contains "bbr",
// unless --force-no-bbr is set.
