# Builds native\ratex, the library that draws formulas on Windows, into
# internal\latex\ratex, from where the app embeds it. Run it after changing
# native\ratex or its version of RaTeX, and commit the result: the release
# workflow builds the Windows app on Linux, without Rust.
#
#   .\scripts\build-ratex.ps1
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$crate = Join-Path $root 'native\ratex'
$cargoHome = if ($env:CARGO_HOME) { $env:CARGO_HOME } else { Join-Path $env:USERPROFILE '.cargo' }
$rustHome = (& rustc --print sysroot).Trim()
$old = $env:CARGO_ENCODED_RUSTFLAGS
try {
    # No Visual C++ runtime to install, and no paths of this computer inside.
    $env:CARGO_ENCODED_RUSTFLAGS = @(
        '-Ctarget-feature=+crt-static',
        "--remap-path-prefix=$cargoHome=cargo",
        "--remap-path-prefix=$rustHome=rust",
        "--remap-path-prefix=$crate=ratex",
        '-Clink-arg=/PDBALTPATH:%_PDB%',
        '-Clink-arg=/Brepro'
    ) -join [char]0x1f
    Push-Location $crate
    cargo build --release --locked --target x86_64-pc-windows-msvc
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
    $env:CARGO_ENCODED_RUSTFLAGS = $old
}
$dll = [System.IO.File]::ReadAllBytes((Join-Path $crate 'target\x86_64-pc-windows-msvc\release\notepad_ratex.dll'))
$out = Join-Path $root 'internal\latex\ratex'
New-Item -ItemType Directory -Force $out | Out-Null
$packed = [System.IO.File]::Create((Join-Path $out 'notepad_ratex.dll.gz'))
$gzip = New-Object System.IO.Compression.GZipStream $packed, ([System.IO.Compression.CompressionLevel]::Optimal)
$gzip.Write($dll, 0, $dll.Length)
$gzip.Dispose()
$sha = [System.BitConverter]::ToString([System.Security.Cryptography.SHA256]::Create().ComputeHash($dll)).Replace('-', '').ToLowerInvariant()
[System.IO.File]::WriteAllText((Join-Path $out 'notepad_ratex.dll.sha256'), $sha)
'{0:N1} MB, packed {1:N1} MB, sha256 {2}' -f ($dll.Length / 1MB), ((Get-Item (Join-Path $out 'notepad_ratex.dll.gz')).Length / 1MB), $sha
