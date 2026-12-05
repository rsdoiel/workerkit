#!/bin/bash
# Release script for workerkit on GitHub, using gh. Written for workerkit, from
# a start made by CMTools, and kept by hand.
#
# Usage: release.bash [--dry-run]
#
# Run "make release" first. This drafts a release of HEAD holding the archives
# in dist/ and their checksums. It commits, tags and pushes nothing, and stops
# unless HEAD is committed and pushed. Publishing the draft, which makes the
# tag, is left to you.
set -euo pipefail

DRY_RUN=0
case "${1:-}" in
"") ;;
-n | --dry-run) DRY_RUN=1 ;;
*)
    echo "usage: release.bash [--dry-run]" >&2
    exit 2
    ;;
esac

cd "$(dirname "$0")"
PACKAGE=workerkit
VERSION="$(jq -r '.version // empty' codemeta.json)"
if ! [[ "${VERSION}" =~ ^[0-9][0-9a-zA-Z._-]*$ ]]; then
    echo "release.bash: unexpected version '${VERSION}' in codemeta.json" >&2
    exit 1
fi
TAG="v${VERSION}"

NOTES="$(mktemp)"
trap 'rm -f "${NOTES}"' EXIT
jq -r '.releaseNotes // empty' codemeta.json >"${NOTES}"
if ! [ -s "${NOTES}" ]; then
    echo "release.bash: codemeta.json has no releaseNotes" >&2
    exit 1
fi

if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
    echo "release.bash: tracked files have uncommitted changes" >&2
    exit 1
fi
HEAD_COMMIT="$(git rev-parse HEAD)"
BRANCH="$(git rev-parse --abbrev-ref HEAD)"
REMOTE="$(git ls-remote origin "refs/heads/${BRANCH}" | cut -f1)"
if [ "${REMOTE}" != "${HEAD_COMMIT}" ]; then
    echo "release.bash: HEAD is not the tip of origin/${BRANCH}; push, or pull first" >&2
    exit 1
fi

shopt -s nullglob
ARCHIVES=(dist/"${PACKAGE}-${TAG}"-*.zip)
if [ "${#ARCHIVES[@]}" -eq 0 ]; then
    echo "release.bash: no archives of ${TAG} in dist/; run make release" >&2
    exit 1
fi
CHECKSUMS="dist/${PACKAGE}-${TAG}-checksums.txt"
if command -v sha256sum >/dev/null 2>&1; then
    (cd dist && sha256sum "${PACKAGE}-${TAG}"-*.zip) >"${CHECKSUMS}"
else
    (cd dist && shasum -a 256 "${PACKAGE}-${TAG}"-*.zip) >"${CHECKSUMS}"
fi

echo "draft release ${TAG} of ${HEAD_COMMIT}, with notes:"
cat "${NOTES}"
echo "and files:"
printf '  %s\n' "${CHECKSUMS}" "${ARCHIVES[@]}"
if [ "${DRY_RUN}" = "1" ]; then
    echo "dry run: nothing was sent"
    exit 0
fi

YES_NO=""
read -r -p "Create the draft release on GitHub with gh? (y/N) " YES_NO || true
if [ "${YES_NO}" != "y" ]; then
    echo "nothing was sent"
    exit 0
fi
if ! gh release create "${TAG}" --draft --target "${HEAD_COMMIT}" \
    --notes-file "${NOTES}" "${CHECKSUMS}" "${ARCHIVES[@]}"; then
    echo "release.bash: gh failed. If it left a draft, delete it, or add the files" >&2
    echo "  with: gh release upload ${TAG} ${CHECKSUMS} dist/*.zip --clobber" >&2
    exit 1
fi
echo "drafted ${TAG}; check it on GitHub and publish it there"
