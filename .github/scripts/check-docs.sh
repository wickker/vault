#!/usr/bin/env bash
set -euo pipefail

BASE="${1:-origin/main}"
cd "$(git rev-parse --show-toplevel)"

MB="$(git merge-base "$BASE" HEAD)"
CHANGED="$( { git diff --name-only "$MB"; git ls-files --others --exclude-standard; } | sort -u)"

FEATURES_RE='\.claude/skills/verify/features'
FEATURES_DIR='.claude/skills/verify/features'

missing=()
rule() {
  local trigger="$1" doc="$2" message="$3"
  if grep -Eq "$trigger" <<<"$CHANGED" && ! grep -Eq "$doc" <<<"$CHANGED"; then
    missing+=("$message")
  fi
}

rule "^openapi/openapi\.yaml$" "^$FEATURES_RE/" "API contract changed: update the feature files for the routes you changed ($FEATURES_DIR/)"
rule "^db/schemas/" "^$FEATURES_RE/" "Schema changed: update the feature files whose data or proof changes ($FEATURES_DIR/)"
rule "^middleware/auth\.go$" "^$FEATURES_RE/auth\.md$" "Auth changed: update $FEATURES_DIR/auth.md"
rule "^(services/categories\.go|db/queries/categories\.sql)$" "^$FEATURES_RE/categories\.md$" "Categories changed: update $FEATURES_DIR/categories.md"
rule "^(services/items\.go|db/queries/items\.sql)$" "^$FEATURES_RE/items\.md$" "Items changed: update $FEATURES_DIR/items.md"
rule "^(services/records\.go|db/queries/records\.sql|utils/encryptionutils\.go)$" "^$FEATURES_RE/records\.md$" "Records or encryption changed: update $FEATURES_DIR/records.md"
rule "^(services/keys\.go|db/queries/keys\.sql)$" "^$FEATURES_RE/keys\.md$" "Key bundle changed: update $FEATURES_DIR/keys.md"
rule "^config/config\.go$" "^CLAUDE\.md$" "Env config changed: update the Env section of CLAUDE.md"
rule "^config/config\.go$" "^README\.md$" "Env config changed: update the .env block in README.md"
rule "^(Makefile|sqlc\.yaml)$" "^(README|CLAUDE)\.md$" "Codegen commands changed: update README.md and CLAUDE.md"
rule "^\.claude/skills/verify/scripts/" "^\.claude/skills/verify/SKILL\.md$" "Verify scripts changed: update .claude/skills/verify/SKILL.md"

if [[ ${#missing[@]} -eq 0 ]]; then
  echo "docs check: ok"
  exit 0
fi

if grep -Eqi '^[[:space:]]*Docs:[[:space:]]*none,[[:space:]]*[^[:space:]]' <<<"${PR_BODY:-}"; then
  echo "docs check: skipped by 'Docs: none' in the PR description. Would have asked for:"
  printf '  - %s\n' "${missing[@]}"
  exit 0
fi

echo "docs check: FAILED. This change touches code that these docs describe:"
printf '  - %s\n' "${missing[@]}"
echo
echo "Update them in this PR. If none of them needs a change, add a line"
echo "'Docs: none, <reason>' to the PR description."
exit 1
