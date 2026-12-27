$ErrorActionPreference = 'Stop'
Push-Location $PSScriptRoot
try {
    New-Item -ItemType Directory -Force dist | Out-Null
    $png = [IO.File]::ReadAllBytes((Resolve-Path internal/art/assets/logo.png).Path)
    # ICONDIR and one ICONDIRENTRY referencing the embedded 128px PNG.
    [byte[]]$header = 0,0,1,0,1,0,128,128,0,0,1,0,32,0
    [IO.File]::WriteAllBytes((Join-Path $PSScriptRoot 'dist\app.ico'),
        ($header + [BitConverter]::GetBytes([int]$png.Length) + [BitConverter]::GetBytes([int]22) + $png))
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico dist/app.ico -o cmd/hardcore/icon_windows_amd64.syso
    if ($LASTEXITCODE) { throw 'Icon packaging failed' }
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go vet ./...
    if ($LASTEXITCODE) { throw 'Go vet failed' }
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o dist/Hardcore.exe ./cmd/hardcore
    if ($LASTEXITCODE) { throw 'Desktop build failed' }
    go build -trimpath -ldflags '-s -w' -o dist/hardcore-cli.exe ./cmd/hardcore-cli
    if ($LASTEXITCODE) { throw 'CLI build failed' }
} finally {
    Pop-Location
}
