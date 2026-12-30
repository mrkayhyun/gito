#!/usr/bin/env bash
# Prints the quarterly public-metrics record for issue #56 as Markdown.
#
#   docs/plan/metrics.sh 2026-10-01 > /tmp/q.md
#
# The argument is the first day of the period. Issues opened on or after it by
# someone other than the repository owner are listed with the time to their
# first comment from another person. The script only reads public data with
# `gh api` (GET requests) and posts nothing; paste the output into issue #56
# yourself. GITO_REPO overrides the repository (default mrkayhyun/gito).
set -euo pipefail

repo="${GITO_REPO:-mrkayhyun/gito}"
since="${1:-}"
if [[ ! "$since" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]; then
	echo "usage: $0 YYYY-MM-DD" >&2
	exit 2
fi
if [[ ! "$repo" =~ ^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$ ]]; then
	echo "invalid GITO_REPO: $repo" >&2
	exit 2
fi
owner="${repo%%/*}"
today="$(date -u +%F)"

read -r stars forks < <(gh api "repos/$repo" --jq '"\(.stargazers_count) \(.forks_count)"')

echo "## $today 기록 ($since 이후)"
echo
echo "| 항목 | 값 |"
echo "| --- | --- |"
echo "| 스타 | $stars |"
echo "| 포크 | $forks |"
total=0
while IFS=$'\t' read -r tag count; do
	[[ -z "$tag" ]] && continue
	echo "| $tag 다운로드 | $count |"
	total=$((total + count))
done < <(gh api "repos/$repo/releases" --paginate \
	--jq '.[] | "\(.tag_name)\t\([.assets[].download_count] | add // 0)"')
echo "| 릴리스 다운로드 합계 | $total |"
echo

issues="$(gh api "repos/$repo/issues?state=all&since=${since}T00:00:00Z&per_page=100" --paginate \
	--jq ".[] | select(.pull_request | not) | select(.created_at >= \"$since\") | select(.user.login != \"$owner\") | \"\(.number)\t\(.user.login)\t\(.created_at)\"")"

echo "### 이슈 첫 응답"
echo
if [[ -z "$issues" ]]; then
	echo "이 기간에 오너가 아닌 사람이 연 이슈가 없습니다."
	exit 0
fi
echo "| 이슈 | 연 날 | 첫 응답까지 |"
echo "| --- | --- | --- |"
while IFS=$'\t' read -r number author created; do
	if [[ ! "$number" =~ ^[0-9]+$ || ! "$author" =~ ^[A-Za-z0-9-]+(\[bot\])?$ || ! "$created" =~ ^[0-9T:Z-]+$ ]]; then
		echo "unexpected issue row: $number $author $created" >&2
		exit 1
	fi
	hours="$(gh api "repos/$repo/issues/$number/comments?per_page=100" \
		--jq "[.[] | select(.user.login != \"$author\")][0] | if . == null then \"\" else (((.created_at | fromdateiso8601) - (\"$created\" | fromdateiso8601)) / 3600 | floor | tostring) end")"
	if [[ -z "$hours" ]]; then
		hours="응답 없음"
	else
		hours="${hours}시간"
	fi
	echo "| #$number | ${created%%T*} | $hours |"
done <<<"$issues"
