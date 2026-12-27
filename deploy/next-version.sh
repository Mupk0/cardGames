#!/bin/bash
# Prints the version of the checked out commit of master, a merge of a pull request. The rules are in docs/DEPLOYMENT.md.
# Needs the whole history with tags, `gh` with access to pull requests and GITHUB_REPOSITORY.
set -euo pipefail

versions() { grep -E '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | sort -t . -k1,1n -k2,2n -k3,3n | tail -1; }

# Deployed again, or the head of dev was tagged by hand before the merge
for commit in HEAD 'HEAD^2'; do
	if git rev-parse -q --verify "$commit^{commit}" > /dev/null; then
		version=$(git tag --points-at "$commit" | versions || true)
		if [ -n "$version" ]; then
			echo "$version"
			exit 0
		fi
	fi
done

last=$(git tag --merged HEAD | versions || true)
if [ -z "$last" ]; then
	echo "There is no tag like 0.1.0 to count from" >&2
	exit 1
fi

# All merges after the last version: a deployment that failed has left no tag, but its changes are in this one
labels=
for commit in $(git rev-list --first-parent "$last..HEAD"); do
	found=$(gh api "repos/$GITHUB_REPOSITORY/commits/$commit/pulls" \
		--jq ".[] | select(.merge_commit_sha == \"$commit\") | .labels[].name")
	labels+=$found$'\n'
done

IFS=. read -r major minor patch <<< "$last"
if grep -qx major <<< "$labels"; then
	version=$((major + 1)).0.0
elif grep -qx minor <<< "$labels"; then
	version=$major.$((minor + 1)).0
else
	version=$major.$minor.$((patch + 1))
fi

if git rev-parse -q --verify "refs/tags/$version" > /dev/null; then
	echo "$version is already another commit: this one is older than the last release" >&2
	exit 1
fi
echo "$version"
