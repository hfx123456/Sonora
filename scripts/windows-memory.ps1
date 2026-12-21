# Dot-source in the build process only. Never write to the installed toolchain.
function Enable-SonoraWindowsMemoryBuild {
    $cfg = go env -json GOOS GOROOT GOFIPS140 GOFLAGS GOVERSION | ConvertFrom-Json
    if ($LASTEXITCODE -ne 0) { throw 'go env failed' }
    if ($cfg.GOOS -ne 'windows' -or $cfg.GOFIPS140 -ne 'off') { return }
    if ($cfg.GOFLAGS -match '-overlay[= ]') {
        throw 'An existing Go overlay must be merged before enabling this build.'
    }
    $source = Join-Path $cfg.GOROOT 'src/crypto/internal/fips140/drbg/entropy_fips140.go'
    # Go 1.27 keeps 32 MiB in the PE image even when FIPS mode is off.
    # Limit the workaround to the reviewed source. Drop it once Go allocates on demand.
    if ($cfg.GOVERSION -notmatch '^go1\.27\.' -or !(Test-Path -LiteralPath $source) -or
        (Get-FileHash -LiteralPath $source).Hash -ne 'BD3C834A29E31C93E56D81DA54D4A874561814A86550DE1456C8D6D40A9C5FDA') {
        Write-Warning 'Unrecognized Go source. Building with the stock toolchain.'
        return
    }
    $dir = New-Item -ItemType Directory -Force -Path (Join-Path $PSScriptRoot '../build/winmem')
    $file = Join-Path $dir.FullName 'entropy_fips140.go.txt'
    $overlay = Join-Path $dir.FullName 'overlay.json'
    $code = [IO.File]::ReadAllText($source)
    # Keep one shared buffer and the original seed and retry logic.
    $code = $code.Replace('import entropy', "import `"sync`"`nimport entropy")
    $code = $code.Replace('var memory entropy.ScratchBuffer', 'var memory = sync.OnceValue(func() *entropy.ScratchBuffer { return new(entropy.ScratchBuffer) })')
    $code = $code.Replace('entropy.Seed(&memory)', 'entropy.Seed(memory())')
    [IO.File]::WriteAllText($file, $code)
    [IO.File]::WriteAllText($overlay, (@{Replace = @{$source = $file}} | ConvertTo-Json))
    $env:GOFLAGS = ($cfg.GOFLAGS + ' "-overlay=' + $overlay + '"').Trim()
}
Enable-SonoraWindowsMemoryBuild
