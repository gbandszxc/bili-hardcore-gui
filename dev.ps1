$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Show-DevHelp {
    @"
Usage: .\dev.ps1 <command>
       .\dev.ps1 -h | --help

  build           Test, vet and package both Windows executables in dist
  test            Run offline Go tests without cached results
  check           Check Go formatting and run go vet
  fmt             Format Go sources in place
  run             Launch the desktop app from source
  replay          Launch the local replay page from source
  preview-update  Preview update states offline in a debug build
  cli [args...]   Run dist\hardcore-cli.exe with the supplied arguments

Examples:
  .\dev.ps1 build
  .\dev.ps1 cli --help
  .\dev.ps1 cli replay --dry-run --limit 10

Run build after source changes to update the packaged CLI and GUI.
"@
}

if (!$args.Count -or ($args.Count -eq 1 -and $args[0] -in '-h', '--help', 'help')) {
    Show-DevHelp
    exit 0
}
$command = $args[0]
if ($command -notin 'build', 'test', 'check', 'fmt', 'run', 'replay', 'preview-update', 'cli' -or
    ($command -ne 'cli' -and $args.Count -gt 1)) {
    [Console]::Error.WriteLine('Invalid command or arguments. Run .\dev.ps1 -h.')
    exit 2
}

Push-Location -LiteralPath $PSScriptRoot
try {
    if ($command -eq 'cli') {
        $cli = Join-Path $PSScriptRoot 'dist\hardcore-cli.exe'
        if (!(Test-Path -LiteralPath $cli -PathType Leaf)) {
            throw 'Missing dist\hardcore-cli.exe. Run .\dev.ps1 build first.'
        }
        $cliArgs = @($args | Select-Object -Skip 1)
        & $cli @cliArgs
        exit $LASTEXITCODE
    }
    if ($command -eq 'build') {
        & (Join-Path $PSScriptRoot 'build.ps1')
        exit 0
    }

    $oldTemp = $env:GOTMPDIR
    try {
        $env:GOTMPDIR = (New-Item -ItemType Directory -Force -Path 'tmp').FullName
        switch ($command) {
            'test'   { go test -count=1 ./cmd/... ./internal/... }
            'fmt'    { go fmt . ./cmd/... ./internal/... }
            'run'    { go run ./cmd/hardcore }
            'replay' { go run ./cmd/hardcore --replay }
            'preview-update' { go run -tags debug ./cmd/hardcore --preview-update }
            'check'  {
                $goRoot = go env GOROOT
                if ($LASTEXITCODE) { exit $LASTEXITCODE }
                $unformatted = & (Join-Path $goRoot 'bin\gofmt.exe') -l config.go cmd internal
                if ($LASTEXITCODE) { exit $LASTEXITCODE }
                if ($unformatted) {
                    $unformatted | Write-Host
                    throw 'Formatting check failed. Run .\dev.ps1 fmt.'
                }
                go vet ./cmd/... ./internal/...
            }
        }
        exit $LASTEXITCODE
    } finally {
        $env:GOTMPDIR = $oldTemp
    }
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
} finally {
    Pop-Location
}
