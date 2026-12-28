#!/usr/bin/env bash
# Publishes the npm packages scripts/npm made, in the given order. Run by the
# npm workflow (.github/workflows/npm.yml) only.
#
# Usage: bash scripts/npm-publish.sh FOLDER LIST
#   LIST  file with one package file name per line, graphvein last
#
# A version npm already has is skipped, so a run that failed can be repeated.
# A pre-release gets the tag "next", so that npm install never picks it by
# itself: a version such as 1.2.3-rc.1, or any version when NPM_PRERELEASE is
# "true". A version older than the one npm installs now gets a tag of its own
# line (v0.4-latest), so that it does not take the newer one's place.
set -euo pipefail
if [ $# -ne 2 ]; then
  echo 'usage: bash scripts/npm-publish.sh FOLDER LIST' >&2
  exit 2
fi
# npm takes "folder/file.tgz" for a repository on GitHub; "./" makes it a file.
case $1 in
  /* | ./* | ../*) folder=$1 ;;
  *) folder=./$1 ;;
esac
list=$2
wait_seconds=${NPM_PUBLISH_WAIT:-10}

field() { tar -xOzf "$1" package/package.json | node -p "JSON.parse(require('fs').readFileSync(0, 'utf8')).$2"; }
published() { [ "$(npm view "$1@$2" version 2>/dev/null)" = "$2" ]; }

# Everything is read before anything is published.
specs=()
while IFS= read -r file; do
  [ -n "$file" ] || continue
  specs+=("$(field "$folder/$file" name)|$(field "$folder/$file" version)|$file")
done < "$list"
if [ ${#specs[@]} -eq 0 ] || [ "${specs[${#specs[@]}-1]%%|*}" != graphvein ]; then
  echo 'npm-publish: graphvein is not the last package of the list' >&2
  exit 1
fi

# The version npm install brings today. Without an answer nothing is published:
# the names exist before the first release, so npm always has one.
if ! newest=$(npm view graphvein dist-tags.latest) || [ -z "$newest" ]; then
  echo 'npm-publish: npm does not say which version of graphvein is the latest' >&2
  exit 1
fi
# tag_of VERSION
tag_of() {
  node -e '
    const [version, newest, prerelease] = process.argv.slice(1);
    const parts = (v) => {
      const found = /^(\d+)\.(\d+)\.(\d+)(-.+)?$/.exec(v);
      if (!found) throw new Error(`${v} is not a version`);
      return found;
    };
    const a = parts(version), b = parts(newest);
    const difference = a[1] - b[1] || a[2] - b[2] || a[3] - b[3];
    if (a[4] || prerelease === "true") console.log("next");
    else console.log(difference < 0 ? `v${a[1]}.${a[2]}-latest` : "latest");
  ' "$1" "$newest" "${NPM_PRERELEASE:-false}"
}

for spec in "${specs[@]}"; do
  IFS='|' read -r name version file <<EOF
$spec
EOF
  if [ "$name" = graphvein ]; then
    for other in "${specs[@]}"; do
      IFS='|' read -r other_name other_version _ <<EOF
$other
EOF
      [ "$other_name" = graphvein ] && continue
      tries=0
      until published "$other_name" "$other_version"; do
        tries=$((tries + 1))
        if [ "$tries" -ge 30 ]; then
          echo "npm-publish: npm does not show $other_name@$other_version yet; run this again later" >&2
          exit 1
        fi
        sleep "$wait_seconds"
      done
    done
  fi
  if published "$name" "$version"; then
    echo "$name@$version is published already"
    continue
  fi
  tag=$(tag_of "$version")
  npm publish "$folder/$file" --access public --tag "$tag" --provenance
done
