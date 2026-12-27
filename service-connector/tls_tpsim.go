//go:build tpsim

package main

// tpsim is an explicit test-only build mode for the local simulator.
func allowInsecureTestEndpoint() bool { return true }
