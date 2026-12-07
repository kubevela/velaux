#!/usr/bin/env bash
# Packages charts/velaux at a release tag into a checkout of kubevela/charts,
# merging it into the repository's index. Committing and pushing is the caller's.
#
#   hack/chart/publish.sh <tag> <charts-checkout> [--overwrite]
#
# The tag (v1.12.0, v1.12.0-alpha.1) is the chart's version without the v and
# its appVersion, so the chart installs the image built for that tag. A version
# already published is refused unless --overwrite is given.
set -euo pipefail

usage() { echo "usage: $0 <tag> <charts-checkout> [--overwrite]" >&2; exit 2; }
[ $# -ge 2 ] || usage
tag=$1
charts=$2
overwrite=false
[ "${3:-}" = "--overwrite" ] && overwrite=true

semver='^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'
if ! [[ $tag =~ $semver ]]; then
  echo "error: $tag is not a release tag such as v1.12.0 or v1.12.0-alpha.1" >&2
  exit 1
fi
version=${tag#v}
chart_dir=$(cd "$(dirname "$0")/../../charts/velaux" && pwd)
docs=$charts/docs
url=https://kubevela.github.io/charts

if [ ! -f "$docs/index.yaml" ]; then
  echo "error: $docs/index.yaml not found: $charts is not a checkout of kubevela/charts" >&2
  exit 1
fi
if [ -f "$docs/velaux-$version.tgz" ] && [ "$overwrite" != true ]; then
  echo "error: velaux-$version.tgz is already published; pass --overwrite to replace it" >&2
  exit 1
fi

helm lint "$chart_dir" --namespace vela-system --quiet >/dev/null

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
helm package "$chart_dir" --version "$version" --app-version "$tag" --destination "$work" >/dev/null
# Indexing only the new package and merging the published index keeps every
# other entry, and its created time, as it was.
helm repo index "$work" --url "$url" --merge "$docs/index.yaml"
cp "$work/velaux-$version.tgz" "$docs/"
cp "$work/index.yaml" "$docs/index.yaml"

echo "velaux $version (image $tag) packaged into $docs"
