#!/usr/bin/env bash
# Pasang library sistem yang dibutuhkan Chromium Playwright TANPA akses root.
#
# Kenapa ada skrip ini?
#   `npx playwright install-deps chromium` memanggil apt-get dan butuh sudo.
#   Di WSL/Ubuntu tanpa sudo, kita bisa mengunduh paket .deb (apt-get download
#   tidak butuh root), mengekstraknya ke ~/.local/pw-deps, lalu menambahkan
#   foldernya ke LD_LIBRARY_PATH. playwright.config.ts membaca folder itu
#   otomatis.
#
# Pemakaian:
#   bash scripts/install-playwright-deps.sh
#
# Bila punya sudo, lebih baik:
#   sudo npx playwright install-deps chromium

set -euo pipefail

DEST="${HOME}/.local/pw-deps"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

# libnss3 menarik libnspr4; libasound2t64 nama paketnya di Ubuntu 24.04+.
PACKAGES=(
  libnss3
  libnspr4
  libasound2t64
)

echo "==> Mengunduh paket: ${PACKAGES[*]}"
cd "${WORK}"
apt-get download "${PACKAGES[@]}"

echo "==> Mengekstrak ke ${DEST}"
mkdir -p "${DEST}"
for deb in ./*.deb; do
  dpkg-deb -x "${deb}" "${DEST}"
done

echo "==> Verifikasi library Chromium"
CHROME="${HOME}/.cache/ms-playwright/chromium_headless_shell-1255/chrome-headless-shell-linux64/chrome-headless-shell"
if [ -x "${CHROME}" ]; then
  missing="$(LD_LIBRARY_PATH="${DEST}/usr/lib/x86_64-linux-gnu" ldd "${CHROME}" | grep 'not found' || true)"
  if [ -n "${missing}" ]; then
    echo "Masih ada library yang belum tersedia:" >&2
    echo "${missing}" >&2
    exit 1
  fi
  echo "    OK — semua library ditemukan."
else
  echo "    (lewati: browser belum diunduh, jalankan 'npx playwright install chromium')"
fi

echo
echo "Selesai. Jalankan test seperti biasa:"
echo "  cd frontend && npx playwright test --project=setup"
