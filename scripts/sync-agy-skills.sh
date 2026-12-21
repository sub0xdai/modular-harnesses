#!/usr/bin/env bash
set -euo pipefail

HOME_DIR="${HOME%/}"
HOME_PREFIX="${HOME_DIR}/"
MANIFEST="${HOME_DIR}/.pi/agent/skill-profiles.json"
OUTPUT="${HOME_DIR}/.gemini/config/skills.json"
TMP_FILE=""

assert_file() {
  local path="$1"
  if [[ ! -f "$path" ]]; then
    printf 'sync-agy-skills: missing file: %s\n' "$path" >&2
    exit 1
  fi
}

assert_abs_home_path() {
  local path="$1"
  if [[ "$path" != "${HOME_PREFIX}"* ]]; then
    printf 'sync-agy-skills: path outside %s: %s\n' "$HOME_PREFIX" "$path" >&2
    exit 1
  fi
  if [[ "$path" == *"~/"* ]]; then
    printf 'sync-agy-skills: tilde path forbidden: %s\n' "$path" >&2
    exit 1
  fi
}

resolve_source_path() {
  local raw="$1"
  raw="${raw/#\$HOME/$HOME_DIR}"
  raw="${raw/#\~\//$HOME_PREFIX}"
  realpath -m "$raw"
}

main() {
  assert_file "$MANIFEST"
  command -v jq >/dev/null 2>&1 || {
    printf 'sync-agy-skills: jq is required\n' >&2
    exit 1
  }

  TMP_FILE="$(mktemp -p /tmp --suffix=.json)"
  trap 'rm -f "$TMP_FILE"' EXIT

  local src_pairs
  src_pairs="$(jq -r '.sources | to_entries[] | "\(.key)\t\(.value)"' "$MANIFEST")"
  while IFS=$'\t' read -r k p; do
    local resolved
    resolved="$(resolve_source_path "$p")"
    assert_abs_home_path "$resolved"
    if [[ ! -d "$resolved" ]]; then
      printf 'sync-agy-skills: missing source dir for %s: %s\n' "$k" "$resolved" >&2
      exit 1
    fi
  done <<< "$src_pairs"

  jq --arg home "$HOME_DIR" --arg home_prefix "$HOME_PREFIX" '
    def abs_path:
      if startswith("$HOME/") then $home + .[5:]
      elif startswith("~/") then $home_prefix + .[2:]
      else . end;
    .sources as $sources |
    .skills as $skills |
    {
      entries: [
        ($sources | to_entries[]) as $src |
        (
          $skills
          | to_entries
          | map(
              select(
                .value.source == $src.key and
                (.value.role == "orchestrator" or .value.role == "both")
              )
              | .key
            )
          | sort
        ) as $selected |
        select(($selected | length) > 0) |
        {
          path: ($src.value | abs_path),
          include_only: $selected
        }
      ]
    }
  ' "$MANIFEST" > "$TMP_FILE"

  if grep -qE '~/|\$HOME' "$TMP_FILE"; then
    printf 'sync-agy-skills: output contains unresolved path\n' >&2
    exit 1
  fi

  jq -e '.entries | length > 0' "$TMP_FILE" >/dev/null

  mkdir -p "$(dirname "$OUTPUT")"
  mv "$TMP_FILE" "$OUTPUT"
  chmod 0644 "$OUTPUT"

  jq -e '.entries | length > 0' "$OUTPUT" >/dev/null
  if grep -qE '~/|\$HOME' "$OUTPUT"; then
    printf 'sync-agy-skills: post-write check found unresolved path\n' >&2
    exit 1
  fi

  local walk_bin="${HOME_DIR}/.gemini/config/plugins/n0x-harness/bin/walk-test"
  if [[ -x "$walk_bin" ]]; then
    "$walk_bin"
  fi
}

main "$@"
