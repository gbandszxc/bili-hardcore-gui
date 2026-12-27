#requires -Version 7.4
param(
    [Parameter(Mandatory)]
    [ValidateSet('windows-x64', 'windows-arm64', 'macos-arm64', 'macos-universal', 'linux-x64', IgnoreCase = $false)]
    [string]$Target,
    [string]$ExecutablesTo
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest

$config = Get-Content -LiteralPath "$PSScriptRoot/../mygo.json" -Raw | ConvertFrom-Json
$tag = "v$($config.version)"
if ($tag -cnotmatch '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\z') {
    throw 'Expected a stable version in mygo.json, such as 1.2.3'
}
if ($env:VERSION_TAG -and $tag -cne $env:VERSION_TAG) {
    throw 'Build version does not match the release tag'
}
if ($ExecutablesTo -and !$Target.StartsWith('windows-')) {
    throw 'ExecutablesTo requires a Windows target'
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
$generated = @()
try {
    $stage = (New-Item -ItemType Directory -Path "tmp/package-$([guid]::NewGuid().ToString('N'))" -Force).FullName
    $env:CGO_ENABLED = '0'
    $env:GOOS = $os
    $architectures = if ($arch -eq 'universal') { 'arm64', 'amd64' } else { $arch }
    foreach ($cpu in $architectures) {
        $env:GOARCH = $cpu
        $resource = Join-Path $PWD "resources/$os-$cpu/$cli"
        go build -trimpath -ldflags '-s -w' -o "$stage/$cpu/$cli" ./cmd/hardcore-cli
        New-Item -ItemType Directory -Force -Path "resources/$os-$cpu" | Out-Null
        [IO.File]::Move("$stage/$cpu/$cli", $resource)
        $generated += $resource
    }
    $env:GOOS = $env:GOARCH = $null
    $env:MYGO_LDFLAGS = "-X bili-hardcore-gui/internal/update.target=$Target"
    $flags = @()
    if ($ExecutablesTo) { $flags += '-skip-installer' }
    go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17 build -platform "$os/$arch" -o "$stage/dist" @flags

    $output = "$stage/dist/$platform"
    if ($ExecutablesTo) {
        foreach ($name in "$($config.name).exe", $cli) {
            Move-Item -LiteralPath "$output/$name" -Destination $ExecutablesTo
        }
        return
    }
    $packages = @(Get-ChildItem -LiteralPath $output -File -Filter $pattern)
    if ($packages.Count -ne 1) { throw "Expected one $pattern in $output" }
    if ($os -eq 'darwin') {
        $bundle = "$output/$($config.name).app"
        codesign --verify --deep --strict $bundle
        codesign --verify --strict "$bundle/Contents/Resources/$cli"
        $slices = if ($arch -eq 'universal') { 'arm64', 'x86_64' } else { 'arm64' }
        foreach ($slice in $slices) {
            lipo "$bundle/Contents/MacOS/$($config.name)" -verify_arch $slice
            lipo "$bundle/Contents/Resources/$cli" -verify_arch $slice
        }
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
    Copy-Item -LiteralPath $packages[0].FullName -Destination "$dist/bili-hardcore-gui-$tag-$Target$suffix"
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:MYGO_LDFLAGS = $saved
    Pop-Location
    foreach ($file in $generated) {
        Remove-Item -LiteralPath $file
    }
}
