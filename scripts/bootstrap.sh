#!/usr/bin/env bash

HOME_DIR="${HOME%/}"
PI_SKILLS_DIR="${HOME_DIR}/.pi/agent/skills"
PI_MANIFEST="${HOME_DIR}/.pi/agent/skill-profiles.json"
PI_SYNC_SCRIPT="${HOME_DIR}/.pi/agent/scripts/sync-agy-skills.sh"
PLUGIN_DST="${HOME_DIR}/.gemini/config/plugins/n0x-harness"
GROK_DIR="${HOME_DIR}/.grok"

tmp_json=''

cleanup() {
	if [[ -n "$tmp_json" ]]; then
		rm -f "$tmp_json"
	fi
}

die() {
	printf 'bootstrap: %s\n' "$1" >&2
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

assert_dir() {
	local path="$1"
	if [[ ! -d "$path" ]]; then
		die "missing directory: $path"
	fi
}

assert_file() {
	local path="$1"
	if [[ ! -f "$path" ]]; then
		die "missing file: $path"
	fi
}

resolve_repo_dir() {
	local script_path="${BASH_SOURCE[0]}"
	local script_dir="${script_path%/*}"
	if [[ "$script_dir" == "$script_path" ]]; then
		script_dir='.'
	fi
	realpath -m "${script_dir}/.."
}

render_json_template() {
	local tmpl="$1"
	local out="$2"
	local out_dir="${out%/*}"
	local base="${out##*/}"
	mkdir -p "$out_dir" || die "mkdir failed for $out_dir"
	tmp_json=$(mktemp -p "$out_dir" --suffix=.json) || \
		die "mktemp failed for $base"
	jq --arg home "$HOME_DIR" '
		walk(if type == "string" then gsub("\\$HOME"; $home) else . end)
	' "$tmpl" > "$tmp_json" || die "jq failed for $base"
	if grep -qE '~/|\$HOME' "$tmp_json"; then
		die "unexpanded home path in $tmp_json"
	fi
	mv "$tmp_json" "$out" || die "failed to write $base"
	tmp_json=''
	chmod 0644 "$out" || die "chmod failed on $base"
}

install_plugin() {
	local repo_dir="$1"
	local plugin_src="${repo_dir}/plugins/n0x-harness"
	local tmpl="${PLUGIN_DST}/mcp_config.json.template"
	local cfg="${PLUGIN_DST}/mcp_config.json"
	if [[ -d "$PLUGIN_DST" || ! -d "$plugin_src" ]]; then
		return 0
	fi
	mkdir -p "${PLUGIN_DST%/*}" || die 'mkdir failed for plugins dir'
	cp -R "$plugin_src" "$PLUGIN_DST" || die 'failed to copy plugin'
	if [[ -f "$tmpl" && ! -f "$cfg" ]]; then
		render_json_template "$tmpl" "$cfg"
	fi
	if [[ -f "${PLUGIN_DST}/scripts/notify.sh" ]]; then
		chmod +x "${PLUGIN_DST}/scripts/notify.sh" || \
			die 'chmod failed on notify.sh'
	fi
	printf 'bootstrap: installed plugin to %s\n' "$PLUGIN_DST"
}

build_plugin_bins() {
	local guard_cmd="${PLUGIN_DST}/cmd/state-guard"
	local walk_cmd="${PLUGIN_DST}/cmd/walk-test"
	local guard_bin="${PLUGIN_DST}/bin/state-guard"
	local walk_bin="${PLUGIN_DST}/bin/walk-test"
	if ! command -v go >/dev/null 2>&1; then
		return 0
	fi
	if [[ ! -d "$guard_cmd" ]]; then
		return 0
	fi
	mkdir -p "${PLUGIN_DST}/bin" || die 'mkdir failed for plugin bin'
	if [[ ! -x "$guard_bin" ]]; then
		(
			cd "$PLUGIN_DST" || exit 1
			go build -o ./bin/state-guard ./cmd/state-guard
		) || die 'go build state-guard failed'
	fi
	if [[ -d "$walk_cmd" && ! -x "$walk_bin" ]]; then
		(
			cd "$PLUGIN_DST" || exit 1
			go build -o ./bin/walk-test ./cmd/walk-test
		) || die 'go build walk-test failed'
	fi
}

install_grok_adapter() {
	local repo_dir="$1"
	local grok_tmpl="${repo_dir}/templates/grok"
	local rule_src="${grok_tmpl}/00-orchestrator.md"
	local hook_src="${grok_tmpl}/state-guard.json"
	local rule_dst="${GROK_DIR}/rules/00-orchestrator.md"
	local hook_dst="${GROK_DIR}/hooks/state-guard.json"
	if [[ ! -d "$GROK_DIR" || ! -d "$grok_tmpl" ]]; then
		return 0
	fi
	if [[ -f "$rule_src" && ! -f "$rule_dst" ]]; then
		mkdir -p "${rule_dst%/*}" || die 'mkdir failed for grok rules'
		cp "$rule_src" "$rule_dst" || \
			die 'failed to copy 00-orchestrator.md'
		chmod 0644 "$rule_dst" || \
			die 'chmod failed on 00-orchestrator.md'
		printf 'bootstrap: installed grok rule to %s\n' "$rule_dst"
	fi
	if [[ -f "$hook_src" && ! -f "$hook_dst" ]]; then
		render_json_template "$hook_src" "$hook_dst"
		printf 'bootstrap: installed grok hooks to %s\n' "$hook_dst"
	fi
}

run_sync() {
	local repo_dir="$1"
	local local_sync="${repo_dir}/scripts/sync-agy-skills.sh"
	if [[ -x "$PI_SYNC_SCRIPT" ]]; then
		"$PI_SYNC_SCRIPT" || die 'sync-agy-skills.sh failed'
		return 0
	fi
	assert_file "$local_sync"
	bash "$local_sync" || die 'local sync-agy-skills.sh failed'
}

main() {
	local repo_dir
	trap cleanup EXIT
	assert_home
	if ! command -v jq >/dev/null 2>&1; then
		die 'jq is required'
	fi
	assert_dir "$PI_SKILLS_DIR"
	assert_file "$PI_MANIFEST"
	repo_dir=$(resolve_repo_dir) || die 'failed to resolve repo dir'
	install_plugin "$repo_dir"
	build_plugin_bins
	install_grok_adapter "$repo_dir"
	run_sync "$repo_dir"
	printf 'bootstrap: complete\n'
}

main "$@"
