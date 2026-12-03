#!/usr/bin/env bash
set -euo pipefail

HOME_DIR="${HOME%/}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AGENTS_SKILLS_DIR="${HOME_DIR}/.agents/skills"
PI_SKILLS_DIR="${HOME_DIR}/.pi/agent/skills"
PI_GITIGNORE="${HOME_DIR}/.pi/.gitignore"
PI_MANIFEST="${HOME_DIR}/.pi/agent/skill-profiles.json"
PI_SYNC_SCRIPT="${HOME_DIR}/.pi/agent/scripts/sync-agy-skills.sh"
LOCAL_SYNC_SCRIPT="${SCRIPT_DIR}/sync-agy-skills.sh"

assert_dir() {
  local path="$1"
  if [[ ! -d "$path" ]]; then
    printf 'bootstrap: missing directory: %s\n' "$path" >&2
    exit 1
  fi
}

ensure_gitignore_entry() {
  local entry="$1"
  if [[ ! -f "$PI_GITIGNORE" ]]; then
    printf '%s\n' "$entry" > "$PI_GITIGNORE"
    return
  fi
  if ! grep -Fxq "$entry" "$PI_GITIGNORE"; then
    printf '%s\n' "$entry" >> "$PI_GITIGNORE"
  fi
}

link_third_party_skills() {
  if [[ ! -d "$AGENTS_SKILLS_DIR" ]]; then
    printf 'bootstrap: %s not found, skipping third-party symlinks\n' "$AGENTS_SKILLS_DIR"
    return
  fi

  local collisions=0
  local src
  for src in "$AGENTS_SKILLS_DIR"/*/; do
    [[ -d "$src" ]] || continue
    local target="${src%/}"
    local name
    name="$(basename "$target")"
    local dst="${PI_SKILLS_DIR}/${name}"

    if [[ -L "$dst" ]]; then
      local current
      current="$(readlink -f "$dst" || true)"
      local expected
      expected="$(readlink -f "$target")"
      if [[ "$current" == "$expected" ]]; then
        ensure_gitignore_entry "agent/skills/${name}"
        continue
      fi
      printf 'bootstrap: symlink collision for %s (points to %s)\n' "$name" "$current" >&2
      collisions=$((collisions + 1))
      continue
    fi

    if [[ -e "$dst" ]]; then
      printf 'bootstrap: collision for %s (existing non-symlink at %s)\n' "$name" "$dst" >&2
      collisions=$((collisions + 1))
      continue
    fi

    ln -s "$target" "$dst"
    ensure_gitignore_entry "agent/skills/${name}"
    printf 'bootstrap: linked %s -> %s\n' "$dst" "$target"
  done

  if (( collisions > 0 )); then
    printf 'bootstrap: %d collision(s) detected; resolve before continuing\n' "$collisions" >&2
    exit 1
  fi
}

main() {
  command -v jq >/dev/null 2>&1 || {
    printf 'bootstrap: jq is required\n' >&2
    exit 1
  }
  assert_dir "$PI_SKILLS_DIR"

  if [[ ! -f "$PI_MANIFEST" ]]; then
    printf 'bootstrap: missing %s (copy templates/skill-profiles.json first)\n' "$PI_MANIFEST" >&2
    exit 1
  fi

  link_third_party_skills

  if [[ -x "$PI_SYNC_SCRIPT" ]]; then
    "$PI_SYNC_SCRIPT"
  else
    assert_dir "$(dirname "$LOCAL_SYNC_SCRIPT")"
    bash "$LOCAL_SYNC_SCRIPT"
  fi

  printf 'bootstrap: sync complete\n'
}

main "$@"
