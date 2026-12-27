#requires -Version 7.4
param(
    [Parameter(Mandatory)]
    [ValidateSet('Tag', 'Publish')]
    [string]$Stage
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest

$version = (Get-Content -LiteralPath "$PSScriptRoot/../VERSION" -Raw).Trim()
if ($version -cnotmatch '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$') {
    throw 'VERSION must contain a stable version such as 1.2.3'
}
$tag = "v$version"
if ((git rev-parse HEAD) -cne $env:GITHUB_SHA) {
    throw 'The checkout does not match the selected commit'
}
$draft = gh api --paginate "repos/$env:GITHUB_REPOSITORY/releases?per_page=100" --jq ".[] | select(.tag_name == `"$tag`") | .draft"
if ($draft -eq 'false') {
    throw "$tag is already published. Update VERSION before releasing again."
}

if (git tag --list $tag) {
    if ((git rev-parse --verify "refs/tags/$tag^{commit}") -cne $env:GITHUB_SHA) {
        throw "$tag points to a different commit. Refusing to move it."
    }
} elseif ($Stage -eq 'Tag' -and !$draft) {
    git tag $tag $env:GITHUB_SHA
    git push origin "refs/tags/$tag"
} else {
    throw "Missing tag $tag"
}

if ($Stage -eq 'Tag') {
    "version=$tag" >> $env:GITHUB_OUTPUT
    return
}

if ($env:VERSION_TAG -cne $tag) { throw 'Build version does not match VERSION' }
$assets = @(Get-ChildItem -LiteralPath dist -File)
if ($assets.Count -ne 6 -or $assets.Name -cnotcontains 'update.json') {
    throw 'Expected five installers and update.json'
}
if ($draft -ne 'true') {
    gh release create $tag --verify-tag --draft --generate-notes
}
$files = $assets.FullName
gh release upload $tag @files --clobber
gh release edit $tag --draft=false
