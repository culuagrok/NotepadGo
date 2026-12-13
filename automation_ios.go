//go:build ios && e2e

package main

// Only the simulator smoke-test build exposes MyGo's local automation socket.
import _ "github.com/egoist/mygo/plugins/automation"
