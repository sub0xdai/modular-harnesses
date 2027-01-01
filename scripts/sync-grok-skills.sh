#!/usr/bin/env bash

HOME_DIR="${HOME%/}"
HOME_PREFIX="${HOME_DIR}/"
MANIFEST="${HOME_DIR}/.pi/agent/skill-profiles.json"
GROK_CONFIG="${HOME_DIR}/.grok/config.toml"

tmp_cfg=''

cleanup() {
	if [[ -n "$tmp_cfg" ]]; then
		rm -f "$tmp_cfg"
	fi
}

die() {
	printf 'sync-grok-skills: %s\n' "$1" >&2
	exit 1
}

assert_home() {
	if [[ -z "$HOME_DIR" ]]; then
		die 'HOME is empty'
	fi
	if [[ "$HOME_DIR" != /* ]]; then
		die "HOME must be absolute: $HOME_DIR"
	fi
}

assert_file() {
	local path="$1"
	if [[ -z "$path" ]]; then
		die 'empty file path'
	fi
	if [[ ! -f "$path" ]]; then
		die "missing file: $path"
	fi
}

assert_abs_home_path() {
	local path="$1"
	if [[ "$path" != "${HOME_PREFIX}"* ]]; then
		die "path outside ${HOME_PREFIX}: $path"
	fi
	if [[ "$path" == *'~/'* ]]; then
		die "tilde path forbidden: $path"
	fi
	if [[ "$path" == *'$HOME'* ]]; then
		die "unexpanded HOME forbidden: $path"
	fi
}

validate_sources() {
	local src_pairs
	local key
	local raw_path
	local resolved
	src_pairs=$(jq -r \
		'.sources | to_entries[] | "\(.key)\t\(.value)"' \
		"$MANIFEST") || die 'failed to read sources'
	if [[ -z "$src_pairs" ]]; then
		die 'manifest has no sources'
	fi
	while IFS=$'\t' read -r key raw_path; do
		resolved="${raw_path/#\~\//$HOME_PREFIX}"
		resolved="${resolved/#\$HOME\//$HOME_PREFIX}"
		resolved=$(realpath -m "$resolved") || \
			die "realpath failed for $key"
		assert_abs_home_path "$resolved"
		if [[ ! -d "$resolved" ]]; then
			die "missing source dir for ${key}: $resolved"
		fi
	done <<< "$src_pairs"
}

build_skills_block() {
	local paths_lines
	local ignore_lines
	paths_lines=$(jq -r --arg home "$HOME_PREFIX" '
		def abs_path:
			(if startswith("~/") then $home + .[2:]
			elif startswith("$HOME/") then $home + .[6:]
			else . end) | rtrimstr("/");
		.sources
		| to_entries
		| map(select(.key != "agents"))
		| sort_by(.key)[]
		| "    \(.value | abs_path | tojson),"
	' "$MANIFEST") || die 'jq failed for skills paths'
	if [[ -z "$paths_lines" ]]; then
		die 'no non-agent skill sources found'
	fi
	if grep -qE '~/|\$HOME' <<< "$paths_lines"; then
		die 'unexpanded home path in skills paths'
	fi
	ignore_lines=$(jq -r --arg home "$HOME_PREFIX" '
		def abs_path:
			(if startswith("~/") then $home + .[2:]
			elif startswith("$HOME/") then $home + .[6:]
			else . end) | rtrimstr("/");
		.sources as $src |
		(
			[
				($home + ".claude"),
				($home + ".cursor")
			] + [
				.skills
				| to_entries
				| map(select(.value.role == "worker"))[]
				| ($src[.value.source] // error("unknown source")) as $dir
				| ($dir | abs_path) + "/" + .key
			]
		)
		| unique
		| sort[]
		| "    \(. | tojson),"
	' "$MANIFEST") || die 'jq failed for skills ignore'
	if grep -qE '~/|\$HOME' <<< "$ignore_lines"; then
		die 'unexpanded home path in skills ignore'
	fi
	printf '[skills]\npaths = [\n%s\n]\n' "$paths_lines"
	if [[ -n "$ignore_lines" ]]; then
		printf 'ignore = [\n%s\n]\n' "$ignore_lines"
	else
		printf 'ignore = []\n'
	fi
}

rewrite_config() {
	local src="$1"
	local block="$2"
	local dst="$3"
	local line
	local in_skills=0
	local replaced=0
	local prev_blank=0
	{
		while IFS= read -r line || [[ -n "$line" ]]; do
			if [[ "$line" =~ ^\[skills\][[:space:]]*$ ]]; then
				in_skills=1
				if (( replaced == 0 )); then
					printf '%s\n' "$block"
					replaced=1
				fi
				continue
			fi
			if (( in_skills == 1 )); then
				if [[ "$line" == '['* ]]; then
					in_skills=0
					printf '\n%s\n' "$line"
					prev_blank=0
				fi
				continue
			fi
			printf '%s\n' "$line"
			if [[ -z "$line" ]]; then
				prev_blank=1
			else
				prev_blank=0
			fi
		done < "$src"
		if (( replaced == 0 )); then
			if (( prev_blank == 0 )); then
				printf '\n'
			fi
			printf '%s\n' "$block"
		fi
	} > "$dst" || die "failed to write $dst"
}

validate_grok_config() {
	local path="$1"
	local skills_count
	if [[ ! -s "$path" ]]; then
		die "empty config: $path"
	fi
	skills_count=$(grep -cE '^\[skills\][[:space:]]*$' "$path") || true
	if (( skills_count != 1 )); then
		die "expected one [skills] section in $path"
	fi
	if ! grep -q '^paths = \[$' "$path"; then
		die "missing skills paths in $path"
	fi
}

sync_grok_config() {
	local cfg_dir="${GROK_CONFIG%/*}"
	local block
	block=$(build_skills_block) || die 'failed to build skills block'
	tmp_cfg=$(mktemp -p "$cfg_dir" --suffix=.toml) || \
		die 'mktemp failed for config.toml'
	rewrite_config "$GROK_CONFIG" "$block" "$tmp_cfg"
	validate_grok_config "$tmp_cfg"
	mv "$tmp_cfg" "$GROK_CONFIG" || die 'failed to update config.toml'
	tmp_cfg=''
	chmod 0600 "$GROK_CONFIG" || die 'chmod failed on config.toml'
	validate_grok_config "$GROK_CONFIG"
}

main() {
	trap cleanup EXIT
	assert_home
	if [[ ! -f "$GROK_CONFIG" ]]; then
		printf 'sync-grok-skills: %s missing; skipping\n' \
			"$GROK_CONFIG"
		exit 0
	fi
	assert_file "$MANIFEST"
	if ! command -v jq >/dev/null 2>&1; then
		die 'jq is required'
	fi
	validate_sources
	sync_grok_config
}

main "$@"
