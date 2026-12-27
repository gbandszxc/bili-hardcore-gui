$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest

function Publish-Executables {
    $saved = @()
    $installed = @()
    $names = 'Hardcore.exe', 'hardcore-cli.exe'
    try {
        foreach ($name in $names) {
            $target = Join-Path $dist $name
            if (Test-Path -LiteralPath $target -PathType Leaf) {
                [IO.File]::Move($target, (Join-Path $stage "previous-$name"))
                $saved += $name
            }
        }
        foreach ($name in $names) {
            [IO.File]::Move((Join-Path $stage $name), (Join-Path $dist $name))
            $installed += $name
        }
    } catch {
        foreach ($name in $installed) {
            [IO.File]::Move((Join-Path $dist $name), (Join-Path $stage $name))
        }
        foreach ($name in $saved) {
            [IO.File]::Move((Join-Path $stage "previous-$name"), (Join-Path $dist $name))
        }
        throw
    }
    foreach ($name in $saved) {
        $backup = Join-Path $stage "previous-$name"
        Remove-Item -LiteralPath $backup -ErrorAction SilentlyContinue
        if (Test-Path -LiteralPath $backup) { Write-Host "Previous executable retained in $backup" }
    }
    Write-Host "Built Hardcore.exe and hardcore-cli.exe in $dist"
}

$oldTemp = $env:GOTMPDIR
Push-Location -LiteralPath $PSScriptRoot
try {
    foreach ($name in 'dist', 'tmp') {
        $dir = New-Item -ItemType Directory -Force -Path $name
        if ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint) {
            throw "Expected a directory inside the repository: $name"
        }
    }
    $dist = Join-Path $PSScriptRoot 'dist'
    $stage = (New-Item -ItemType Directory -Path "tmp\build-$([guid]::NewGuid().ToString('N'))").FullName
    $env:GOTMPDIR = $stage

    $png = [IO.File]::ReadAllBytes((Resolve-Path internal/art/assets/logo.png).Path)
    [byte[]]$header = 0,0,1,0,1,0,128,128,0,0,1,0,32,0
    $icon = Join-Path $stage 'app.ico'
    [IO.File]::WriteAllBytes($icon,
        ($header + [BitConverter]::GetBytes([int]$png.Length) + [BitConverter]::GetBytes([int]22) + $png))
    go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico $icon -o cmd/hardcore/icon_windows_amd64.syso
    if ($LASTEXITCODE) { throw 'Icon packaging failed' }
    Remove-Item -LiteralPath $icon
    go test ./cmd/... ./internal/...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go vet ./cmd/... ./internal/...
    if ($LASTEXITCODE) { throw 'Go vet failed' }
    go build -trimpath -ldflags '-s -w -H=windowsgui' -o (Join-Path $stage 'Hardcore.exe') ./cmd/hardcore
    if ($LASTEXITCODE) { throw 'Desktop build failed' }
    go build -trimpath -ldflags '-s -w' -o (Join-Path $stage 'hardcore-cli.exe') ./cmd/hardcore-cli
    if ($LASTEXITCODE) { throw 'CLI build failed' }
    Publish-Executables
    if (!(Get-ChildItem -LiteralPath $stage -Force)) { Remove-Item -LiteralPath $stage }
} finally {
    $env:GOTMPDIR = $oldTemp
    Pop-Location
}
