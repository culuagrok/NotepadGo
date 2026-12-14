# Builds NotepadGo Test into build-test\windows-amd64\NotepadGo.exe: the app
# with -tags testbuild, which keeps its settings, session and window places
# apart from those of the NotepadGo you use (or, chosen in its Help menu,
# runs on NotepadGo's), runs beside it, and never updates itself. Its icon,
# assets\icon-test.png, has a sky blue background to tell it apart.
#
# A NotepadGo Test that is running, from build-test or from a link to it
# such as D:\Program\NotepadGo-Test, quits first, keeping its tabs, and
# starts again from where it ran once the build is done (or has failed).
#
#   .\scripts\build-test.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$old = $env:GOFLAGS
$config = Join-Path $root 'mygo.json'
$original = [System.IO.File]::ReadAllBytes($config)
$built = [System.IO.Path]::GetFullPath((Join-Path $root 'build-test\windows-amd64\NotepadGo.exe'))

# testExe resolves the executable a process runs, through a junction to its
# folder, to tell the test build from NotepadGo itself.
function Resolve-TestExe([string]$path) {
    $dir = Split-Path -Parent $path
    $item = Get-Item -LiteralPath $dir -Force
    if ($item.LinkType -eq 'Junction' -or $item.LinkType -eq 'SymbolicLink') {
        $dir = @($item.Target)[0]
    }
    [System.IO.Path]::GetFullPath((Join-Path $dir (Split-Path -Leaf $path)))
}

$running = @(Get-Process NotepadGo -ErrorAction SilentlyContinue | Where-Object {
    $_.Path -and (Resolve-TestExe $_.Path) -ieq $built
})
$restart = $null
if ($running.Count -gt 0) {
    $restart = $running[0].Path
    Write-Host "Closing NotepadGo Test ($restart)..."
    # The running one takes --quit from a second instance and quits as from
    # the menu, saving its tabs; a build from before --quit only comes forward.
    $asker = Start-Process -FilePath $restart -ArgumentList '--quit' -PassThru
    $asker.WaitForExit(10000) | Out-Null
    foreach ($p in $running) {
        if (-not $p.WaitForExit(20000)) {
            throw "NotepadGo Test (process $($p.Id)) did not quit: close it, then run this again."
        }
    }
}

try {
    # mygo build takes the icon from mygo.json only: point it at the test
    # icon for this build, and put the file back as it was after.
    $text = [System.Text.Encoding]::UTF8.GetString($original)
    $test = $text.Replace('"icon": "assets/icon.png"', '"icon": "assets/icon-test.png"')
    if ($test -eq $text) { throw 'mygo.json has no "icon": "assets/icon.png" to replace' }
    [System.IO.File]::WriteAllText($config, $test, (New-Object System.Text.UTF8Encoding $false))
    $env:GOFLAGS = '-tags=testbuild'
    Push-Location $root
    go tool mygo build -o build-test -skip-installer
    $code = $LASTEXITCODE
} finally {
    Pop-Location
    $env:GOFLAGS = $old
    [System.IO.File]::WriteAllBytes($config, $original)
    if ($restart) {
        Write-Host "Starting NotepadGo Test again ($restart)."
        Start-Process -FilePath $restart -WorkingDirectory (Split-Path -Parent $restart)
    }
}
if ($code -ne 0) { exit $code }
