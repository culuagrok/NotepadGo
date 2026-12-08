# Builds NotepadGo Test into build-test\windows-amd64\NotepadGo.exe: the app
# with -tags testbuild, which keeps its settings, session and window places
# apart from those of the NotepadGo you use, runs beside it, and never
# updates itself.
#
#   .\scripts\build-test.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$old = $env:GOFLAGS
try {
    $env:GOFLAGS = '-tags=testbuild'
    Push-Location $root
    go tool mygo build -o build-test -skip-installer
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
    $env:GOFLAGS = $old
}
