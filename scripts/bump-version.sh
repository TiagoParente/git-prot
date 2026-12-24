#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "Uso: $0 <nova-versao>  (ex.: $0 0.2.0)" >&2
  exit 1
fi

NEW_VERSION="${1#v}"

if [[ ! "$NEW_VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Erro: versão inválida '$1'. Use semver (ex.: 0.2.0 ou 0.2.0-beta.1)." >&2
  exit 1
fi

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OLD_VERSION="$(tr -d '[:space:]' < "$ROOT_DIR/VERSION")"

echo "Atualizando versão: $OLD_VERSION -> $NEW_VERSION"

# 1. Fonte única da verdade
printf '%s\n' "$NEW_VERSION" > "$ROOT_DIR/VERSION"

# 2. wails.json (info.productVersion)
node -e '
const fs = require("fs");
const [file, ver] = process.argv.slice(1);
const data = JSON.parse(fs.readFileSync(file, "utf8"));
data.info = data.info || {};
data.info.productVersion = ver;
fs.writeFileSync(file, JSON.stringify(data, null, 2) + "\n");
' "$ROOT_DIR/wails.json" "$NEW_VERSION"

# 3. frontend/package.json e frontend/package-lock.json
(cd "$ROOT_DIR/frontend" && npm version "$NEW_VERSION" --no-git-tag-version --allow-same-version >/dev/null)

# 4. README.md (badge, nota da release e exemplo do .deb)
node -e '
const fs = require("fs");
const [file, oldVer, newVer] = process.argv.slice(1);
const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
let text = fs.readFileSync(file, "utf8");
text = text.replace(new RegExp(`badge/version-${esc(oldVer)}-`, "g"), `badge/version-${newVer}-`);
text = text.replace(new RegExp(`\\(\`v${esc(oldVer)}\`\\)`, "g"), `(\`v${newVer}\`)`);
text = text.replace(new RegExp(`gitprot_${esc(oldVer)}_`, "g"), `gitprot_${newVer}_`);
fs.writeFileSync(file, text);
' "$ROOT_DIR/README.md" "$OLD_VERSION" "$NEW_VERSION"

echo "Concluído! Arquivos atualizados para $NEW_VERSION."
