#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="$(tr -d '[:space:]' < "$ROOT_DIR/VERSION")"

if [[ ! "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
  echo "Erro: versão inválida em VERSION: '$VERSION'" >&2
  exit 1
fi

DEB_VERSION="${VERSION/-/\~}"

ARCH="$(dpkg --print-architecture)"
BIN_PATH="$ROOT_DIR/build/bin/gitprot"
ICON_SRC="$ROOT_DIR/build/appicon.png"
DESKTOP_SRC="$ROOT_DIR/build/linux/gitprot.desktop"
OUT_DIR="$ROOT_DIR/build/dist"
PKG_NAME="gitprot"
STAGE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/gitprot-deb-XXXXXX")"

cleanup() {
  rm -rf "$STAGE_DIR"
}
trap cleanup EXIT

for req in "$BIN_PATH" "$ICON_SRC" "$DESKTOP_SRC"; do
  if [[ ! -f "$req" ]]; then
    echo "Erro: arquivo obrigatório não encontrado: $req" >&2
    exit 1
  fi
done

if ! command -v dpkg-deb >/dev/null 2>&1; then
  echo "Erro: dpkg-deb não encontrado no PATH." >&2
  exit 1
fi

PKG_ROOT="$STAGE_DIR/${PKG_NAME}_${VERSION}_${ARCH}"

install -d -m 0755 \
  "$PKG_ROOT/DEBIAN" \
  "$PKG_ROOT/usr/bin" \
  "$PKG_ROOT/usr/share/applications"

install -m 0755 "$BIN_PATH" "$PKG_ROOT/usr/bin/gitprot"
install -m 0644 "$DESKTOP_SRC" "$PKG_ROOT/usr/share/applications/gitprot.desktop"

if python3 -c "from PIL import Image" >/dev/null 2>&1; then
  install -d -m 0755 "$PKG_ROOT/usr/share/icons/hicolor/512x512/apps"
  python3 -c '
import sys
from PIL import Image
src, dst = sys.argv[1], sys.argv[2]
im = Image.open(src).convert("RGBA")
im = im.resize((512, 512), Image.Resampling.LANCZOS)
im.save(dst, format="PNG")
' "$ICON_SRC" "$PKG_ROOT/usr/share/icons/hicolor/512x512/apps/gitprot.png"
  chmod 0644 "$PKG_ROOT/usr/share/icons/hicolor/512x512/apps/gitprot.png"
else
  install -d -m 0755 "$PKG_ROOT/usr/share/icons/hicolor/1024x1024/apps"
  install -m 0644 "$ICON_SRC" "$PKG_ROOT/usr/share/icons/hicolor/1024x1024/apps/gitprot.png"
fi

INSTALLED_SIZE="$(du -sk "$PKG_ROOT/usr" | awk '{print $1}')"

cat > "$PKG_ROOT/DEBIAN/control" <<EOF
Package: ${PKG_NAME}
Version: ${DEB_VERSION}
Section: devel
Priority: optional
Architecture: ${ARCH}
Installed-Size: ${INSTALLED_SIZE}
Maintainer: Tiago Parente
Depends: libwebkit2gtk-4.1-0, libgtk-3-0t64 | libgtk-3-0, libsecret-1-0, git, openssh-client
Recommends: gnome-keyring
Description: Workspace desktop local-first para Git/GitHub e cofre SSH
 Organize múltiplos repositórios Git/GitHub por sistema, consulte issues
 offline, mantenha documentação Markdown com busca FTS5 e proteja chaves
 SSH/deploy em um banco criptografado com SQLCipher.
EOF

cat > "$PKG_ROOT/DEBIAN/postinst" <<'EOF'
#!/bin/sh
set -e
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi
exit 0
EOF
chmod 0755 "$PKG_ROOT/DEBIAN/postinst"

cat > "$PKG_ROOT/DEBIAN/postrm" <<'EOF'
#!/bin/sh
set -e
if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database -q /usr/share/applications || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -q -t -f /usr/share/icons/hicolor || true
fi
exit 0
EOF
chmod 0755 "$PKG_ROOT/DEBIAN/postrm"

mkdir -p "$OUT_DIR"
DEB_FILE="$OUT_DIR/${PKG_NAME}_${VERSION}_${ARCH}.deb"
dpkg-deb --root-owner-group --build "$PKG_ROOT" "$DEB_FILE"

(cd "$OUT_DIR" && sha256sum "$(basename "$DEB_FILE")" > SHA256SUMS.txt)

echo "Pacote gerado com sucesso:"
echo "  $DEB_FILE"
echo "  $OUT_DIR/SHA256SUMS.txt"
