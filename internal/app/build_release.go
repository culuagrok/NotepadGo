//go:build !testbuild

package app

// testBuild tells a test build, made with -tags testbuild
// (scripts/build-test.ps1), apart from the app as it is released.
const testBuild = false

// buildSuffix follows Name in what the app is called: in a test build,
// " Test".
const buildSuffix = ""
