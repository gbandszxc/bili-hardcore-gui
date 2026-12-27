#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

invalid() {
    echo '命令或参数无效，请运行 ./dev.sh -h。' >&2
    exit 2
}

case ${1-help} in
    cli)
        shift
        [[ -x dist/hardcore-cli ]] || { echo '缺少 dist/hardcore-cli，请先运行 ./dev.sh build。' >&2; exit 1; }
        exec ./dist/hardcore-cli "$@"
        ;;
    -h|--help|help)
        (( $# <= 1 )) || invalid
        cat <<'HELP'
用法  ./dev.sh <command>
      ./dev.sh -h | --help

  build           测试、静态分析并构建本机 GUI 和 CLI 到 dist
  test            运行离线测试，不复用测试结果
  check           检查 Go 格式并运行 go vet
  fmt             格式化 Go 源码
  run             从源码启动桌面应用
  replay          从源码启动本地模拟答题页
  preview-update  在调试版本中离线预览更新流程
  cli [args...]   将参数传给上次构建的 dist/hardcore-cli

示例  ./dev.sh build
      ./dev.sh cli --help
      ./dev.sh cli replay --dry-run --limit 10
HELP
        exit 0
        ;;
    build|test|check|fmt|run|replay|preview-update) (( $# == 1 )) || invalid ;;
    *) invalid ;;
esac

mkdir -p tmp
export GOTMPDIR="$PWD/tmp"
case $1 in
    test) exec go test -count=1 ./cmd/... ./internal/... ;;
    fmt) exec go fmt . ./cmd/... ./internal/... ;;
    run) exec go run ./cmd/hardcore ;;
    replay) exec go run ./cmd/hardcore --replay ;;
    preview-update) exec go run -tags debug ./cmd/hardcore --preview-update ;;
    check)
        goroot=$(go env GOROOT)
        files=$("$goroot/bin/gofmt" -l config.go cmd internal)
        if [[ -n $files ]]; then
            printf '%s\n' "$files" '格式检查失败，请运行 ./dev.sh fmt。' >&2
            exit 1
        fi
        exec go vet ./cmd/... ./internal/...
        ;;
    build)
        [[ ! -L dist && ! -L tmp ]] || { echo 'dist 和 tmp 必须位于仓库内。' >&2; exit 1; }
        mkdir -p dist
        go test ./cmd/... ./internal/...
        go vet ./cmd/... ./internal/...
        stage=$(mktemp -d "$GOTMPDIR/build.XXXXXXXX")
        trap 'rm -rf "$stage"' EXIT
        export CGO_ENABLED=0
        go build -trimpath -ldflags '-s -w' -o "$stage/Hardcore" ./cmd/hardcore
        go build -trimpath -ldflags '-s -w' -o "$stage/hardcore-cli" ./cmd/hardcore-cli
        for name in Hardcore hardcore-cli; do
            [[ ! -d dist/$name ]] || { echo "dist/$name 是目录" >&2; exit 1; }
        done
        if [[ -f dist/Hardcore ]]; then
            ln dist/Hardcore "$stage/previous"
        fi
        mv "$stage/Hardcore" dist/Hardcore
        if ! mv "$stage/hardcore-cli" dist/hardcore-cli; then
            if [[ -f $stage/previous ]]; then
                mv "$stage/previous" dist/Hardcore
            else
                rm dist/Hardcore
            fi
            exit 1
        fi
        echo '已构建 dist/Hardcore 和 dist/hardcore-cli。'
        ;;
esac
