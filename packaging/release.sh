#!/bin/bash
set -euo pipefail

fail() {
    echo "$*" >&2
    exit 1
}

if [[ $# != 1 || ! -f $1 || ! -s $1 ]]; then
    echo '用法  ./packaging/release.sh tmp/release-notes.md' >&2
    exit 2
fi
notes=$(cat "$1")
[[ $notes =~ [^[:space:]] ]] || fail '请提供简短的中文更新说明。'
cd "$(dirname "$0")/.."
repo=gbandszxc/bili-hardcore-gui
[[ $(uname) == Darwin ]] || fail '请在 macOS 上发版。'
for tool in go jq gh makensis 7zz docker; do
    command -v "$tool" >/dev/null || fail "缺少 $tool"
done
key_file=${MYGO_UPDATE_KEY_FILE:-"$HOME/Library/Application Support/mygo/update-keys/mygo-update.key"}
[[ $key_file == /* ]] || key_file="$PWD/$key_file"
[[ -n ${MYGO_UPDATE_PRIVATE_KEY:-} || -r $key_file ]] || fail '找不到 MyGo 更新私钥。'
export -n MYGO_UPDATE_PRIVATE_KEY
[[ ! -L tmp && ! -L dist ]] || fail 'tmp 和 dist 必须位于仓库内。'
commit=$(git rev-parse HEAD)
changes=$(git status --porcelain)
[[ -z $changes ]] || fail '请先提交所有改动。'
tag=v$(jq -er .version mygo.json)
[[ $tag =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]] || fail 'mygo.json 版本号无效。'
case $(git remote get-url --push origin) in
    "https://github.com/$repo"|"https://github.com/$repo.git"|"git@github.com:$repo.git") ;;
    *) fail "origin 必须指向 $repo" ;;
esac

release_state() {
    gh api --paginate "repos/$repo/releases?per_page=100" --jq ".[] | select(.tag_name == \"$tag\") | .draft"
}

check_tag() {
    local remote
    remote=$(git ls-remote origin "refs/tags/$tag" "refs/tags/$tag^{}")
    if [[ -n $remote ]]; then
        [[ $(awk 'END {print $1}' <<<"$remote") == "$commit" ]] || fail "远端 $tag 指向其他提交。"
    fi
    if git show-ref --verify --quiet "refs/tags/$tag"; then
        [[ $(git rev-parse "$tag^{commit}") == "$commit" ]] || fail "本地 $tag 指向其他提交。"
    fi
}

draft=$(release_state)
[[ -z $draft || $draft == true ]] || fail "$tag 已发布。"
check_tag

mkdir -p tmp dist
stage=$(mktemp -d "$PWD/tmp/release.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
git archive "$commit" | tar -xf - -C "$stage"
(
    cd "$stage"
    export GOWORK=off
    ./dev.sh test
    ./dev.sh check
    VERSION_TAG="$tag" ./packaging/build.sh
    GOTMPDIR="$stage/tmp" go build -o "$stage/sign-release" ./cmd/sign-release
    MYGO_UPDATE_PRIVATE_KEY="${MYGO_UPDATE_PRIVATE_KEY:-$(cat "$key_file")}" \
        "$stage/sign-release" -dir dist -version "$tag"
)
assets=("$stage"/dist/*)
[[ ${#assets[@]} == 6 && -s $stage/dist/update.json ]] || fail '需要五个安装包和签名清单。'
cp "${assets[@]}" dist/
(
    cd "$stage/dist"
    shasum -a 256 * | LC_ALL=C sort > "$stage/expected"
)

check_tag
draft=$(release_state)
[[ -z $draft || $draft == true ]] || fail "$tag 已发布。"
if ! git show-ref --verify --quiet "refs/tags/$tag"; then
    git tag "$tag" "$commit"
fi
git push origin "refs/tags/$tag"
if [[ -z $draft ]]; then
    gh release create "$tag" -R "$repo" --verify-tag --draft --title "$tag" --notes "$notes"
fi
gh release upload "$tag" -R "$repo" "${assets[@]}" --clobber
gh release view "$tag" -R "$repo" --json isDraft,assets |
    jq -er 'select(.isDraft and (.assets | length == 6)) | .assets[] | select(.state=="uploaded") | (.digest | ltrimstr("sha256:")) + "  " + .name' |
    LC_ALL=C sort > "$stage/uploaded"
diff -u "$stage/expected" "$stage/uploaded" || fail '上传的文件或校验值不一致，已保留草稿。'
gh release edit "$tag" -R "$repo" --verify-tag --title "$tag" --notes "$notes" --draft=false
