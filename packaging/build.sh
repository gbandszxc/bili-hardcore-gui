#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname) == Darwin ]] || { echo '请在 macOS 上打包。' >&2; exit 1; }
version=$(jq -er .version mygo.json)
tag=v$version
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ && $tag == "${VERSION_TAG:-$tag}" ]] ||
    { echo 'mygo.json 的版本号无效或与标签不匹配。' >&2; exit 1; }

dist=$PWD/dist
[[ ! -L tmp && ! -L dist ]] || exit 1
mkdir -p tmp dist
stage=$(mktemp -d "$PWD/tmp/package.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
export GOTMPDIR="$stage" CGO_ENABLED=0
unset GOOS GOARCH
mkdir "$stage/src" "$stage/assets"
cp -R cmd internal config.go go.mod go.sum mygo.json "$stage/src/"
cd "$stage/src"
GOBIN="$stage" go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17

build_cli() {
    local os=$1 arch=$2 cli=hardcore-cli
    if [[ $os == windows ]]; then cli+=.exe; fi
    GOOS=$os GOARCH=$arch go build -trimpath -ldflags '-s -w' -o "resources/$os-$arch/$cli" ./cmd/hardcore-cli
}

package() {
    local target=$1 platform=$2 suffix=$3 pattern=$4
    local output="$stage/out/${platform/\//-}"
    local asset="$stage/assets/bili-hardcore-gui-$tag-$target$suffix"
    local attempt
    for attempt in 1 2 3; do
        if MYGO_LDFLAGS="-X bili-hardcore-gui/internal/update.target=$target" \
            "$stage/mygo" build -platform "$platform" -o "$stage/out" 2>&1 | tee "$stage/build.log"; then
            break
        fi
        [[ $attempt != 3 && $target == macos-* ]] && grep -Eq '资源忙|Resource busy' "$stage/build.log" || return 1
        sleep 3
    done
    local packages=("$output"/$pattern)
    [[ ${#packages[@]} == 1 && -s ${packages[0]} ]] || { echo "$target 安装包缺失或重复" >&2; exit 1; }
    cp "${packages[0]}" "$asset"
    case $target in
        macos-*)
            local app="$output/Hardcore.app"
            local slices=(arm64)
            if [[ $target == macos-universal ]]; then slices+=(x86_64); fi
            codesign --verify --deep --strict "$app"
            codesign --verify --strict "$app/Contents/Resources/hardcore-cli"
            local slice
            for slice in "${slices[@]}"; do
                lipo "$app/Contents/MacOS/Hardcore" -verify_arch "$slice"
                lipo "$app/Contents/Resources/hardcore-cli" -verify_arch "$slice"
            done
            hdiutil verify "$asset"
            ;;
        linux-*)
            7zz x -o"$stage/appdir" "$asset" >/dev/null
            docker run --rm --network none --platform linux/amd64 -v "$stage/appdir:/app:ro" \
                debian:bookworm-slim /app/AppRun --cli --help
            ;;
        windows-*)
            7zz x -o"$stage/$target" "$asset" Hardcore.exe hardcore-cli.exe >/dev/null
            for exe in Hardcore.exe hardcore-cli.exe; do
                cmp "$stage/$target/$exe" "$output/$exe"
            done
            ;;
    esac
}

build_cli linux amd64
package linux-x64 linux/amd64 .AppImage '*.AppImage'
build_cli windows amd64
package windows-x64 windows/amd64 -setup.exe '*-setup-*.exe'
build_cli windows arm64
package windows-arm64 windows/arm64 -setup.exe '*-setup-*.exe'
build_cli darwin arm64
package macos-arm64 darwin/arm64 .dmg '*.dmg'
build_cli darwin amd64
package macos-universal darwin/universal .dmg '*.dmg'
mv "$stage/assets/"* "$dist/"
