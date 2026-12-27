#requires -Version 7.4
param(
    [Parameter(Mandatory)]
    [ValidateSet('windows-x64', 'windows-arm64', 'macos-arm64', 'macos-universal', 'linux-x64', IgnoreCase = $false)]
    [string]$Target,
    [string]$Version = 'v' + (Get-Content -LiteralPath "$PSScriptRoot/../VERSION" -Raw).Trim()
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest

if ($Version -cnotmatch '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$') {
    throw 'Expected a stable version tag such as v1.2.3'
}

$platform = $Target.Replace('macos', 'darwin').Replace('x64', 'amd64')
$os, $arch = $platform.Split('-')
$cli = 'hardcore-cli'
switch ($os) {
    'windows' {
        $cli += '.exe'
        $suffix = '-setup.exe'
        $pattern = '*-setup-*.exe'
    }
    'darwin' {
        if (!$IsMacOS) { throw 'DMG packaging requires macOS.' }
        $suffix = '.dmg'
        $pattern = '*.dmg'
    }
    'linux' {
        if (!$IsLinux) { throw 'Package on Linux to preserve executable permissions in the AppImage.' }
        $suffix = '.AppImage'
        $pattern = '*.AppImage'
    }
}

Push-Location (Split-Path -Parent $PSScriptRoot)
$saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:MYGO_LDFLAGS
try {
    $stage = (New-Item -ItemType Directory -Path "tmp/package-$([guid]::NewGuid().ToString('N'))" -Force).FullName
    @{
        name = 'Hardcore'
        identifier = 'io.github.gbandszxc.hardcore'
        publisher = 'gbandszxc'
        license = 'MIT'
        main = '../../cmd/hardcore'
        icon = '../../internal/art/assets/logo.png'
        windows = @{ displayName = '硬核试炼' }
        macos = @{ formats = @('dmg') }
        linux = @{ formats = @('appimage') }
    } | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath "$stage/mygo.json" -Encoding utf8NoBOM

    $env:CGO_ENABLED = '0'
    $env:GOOS = $os
    $architectures = if ($arch -eq 'universal') { 'arm64', 'amd64' } else { $arch }
    foreach ($cpu in $architectures) {
        $env:GOARCH = $cpu
        go build -trimpath -ldflags '-s -w' -o "$stage/resources/$os-$cpu/$cli" ./cmd/hardcore-cli
    }
    $env:GOOS = $env:GOARCH = $null
    $env:MYGO_LDFLAGS = "-X bili-hardcore-gui/internal/update.version=$Version -X bili-hardcore-gui/internal/update.target=$Target"
    go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 build -platform "$os/$arch" -version $Version $stage

    $output = "$stage/dist/$platform"
    $packages = @(Get-ChildItem -LiteralPath $output -File -Filter $pattern)
    if ($packages.Count -ne 1) { throw "Expected one $pattern in $output" }
    if ($os -eq 'darwin') {
        $bundle = "$output/Hardcore.app"
        codesign --verify --deep --strict $bundle
        codesign --verify --strict "$bundle/Contents/Resources/$cli"
        $slices = if ($arch -eq 'universal') { 'arm64', 'x86_64' } else { 'arm64' }
        lipo "$bundle/Contents/MacOS/Hardcore" -verify_arch $slices
        lipo "$bundle/Contents/Resources/$cli" -verify_arch $slices
        hdiutil verify $packages[0].FullName
    } elseif ($os -eq 'linux') {
        Push-Location $stage
        try {
            & $packages[0].FullName --appimage-extract
            ./squashfs-root/AppRun --cli --help
        } finally {
            Pop-Location
        }
    }
    $dist = (New-Item -ItemType Directory -Path dist -Force).FullName
    Copy-Item -LiteralPath $packages[0].FullName -Destination "$dist/bili-hardcore-gui-$Version-$Target$suffix"
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:MYGO_LDFLAGS = $saved
    Pop-Location
}
