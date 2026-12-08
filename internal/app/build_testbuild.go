//go:build testbuild

package app

// testBuild tells a test build, made with -tags testbuild
// (scripts/build-test.ps1), apart from the app as it is released: it is
// "NotepadGo Test", whose name gives it settings, a session and a single
// instance of its own, apart from those of NotepadGo, and it never updates
// itself.
const testBuild = true

const buildSuffix = " Test"
