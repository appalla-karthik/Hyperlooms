#!/usr/bin/env bash
# Called only by the successful push-to-main job. Never publish to GoDaddy here.
set -euo pipefail
ref=refs/heads/deploy/godaddy
source_sha=$(git rev-parse HEAD)
refs=$(git ls-remote origin refs/heads/main "$ref")
if [[ "$(awk '$2=="refs/heads/main" {print $1}' <<<"$refs")" != "$source_sha" ]]; then
  echo "A newer main commit exists. Skipping this build."
  exit 0
fi

# Construct a tree without checking out a different branch or staging repository files.
tmp=$(mktemp -d "${RUNNER_TEMP:?}/godaddy.XXXXXXXX")
unzip -q dist/hyperlooms-godaddy.zip -d "$tmp/site"
test -f "$tmp/site/package.json"
test -f "$tmp/site/src/app/page.tsx"
export GIT_INDEX_FILE="$tmp/index"
git --work-tree="$tmp/site" add --force --all
tree=$(git write-tree)
[[ "$(git ls-tree --name-only "$tree")" == $'ensure-build.mjs\nnext.config.mjs\npackage.json\npostcss.config.mjs\npublic\nsrc\ntsconfig.json' ]] || {
  echo "Unexpected deployment root. Refusing to push."
  exit 1
}

parent=()
previous=$(awk -v ref="$ref" '$2==ref {print $1}' <<<"$refs")
if [[ -n "$previous" ]]; then
  git fetch --no-tags --depth=1 origin "$ref"
  [[ "$(git rev-parse FETCH_HEAD)" == "$previous" ]] || exit 1
  if [[ ! "$(git log -1 --format=%s "$previous")" =~ ^Package\ GoDaddy\ website\ from\ [a-f0-9]{40}$ ]]; then
    echo "Unexpected edits on deploy/godaddy. Review the branch before continuing."
    exit 1
  fi
  if [[ "$(git rev-parse "$previous^{tree}")" == "$tree" ]]; then
    echo "Website unchanged. No deployment commit needed."
    exit 0
  fi
  parent=(-p "$previous")
fi

commit=$(git -c user.name='github-actions[bot]' \
  -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
  commit-tree "$tree" "${parent[@]}" -m "Package GoDaddy website from $source_sha")
git push origin "$commit:$ref"
