#!/bin/sh
# Installs or updates warp-transport on OpenWrt 24.10 (opkg) or 25.12 (apk).
# Usage: wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh
# Remove: wget -qO- .../install.sh | sh -s -- remove
set -u

REPO="${WARP_TRANSPORT_REPO:-https://github.com/wolfram0108/WARP-transport}"
VERSION="0.2.7"
RELEASE_URL="${WARP_TRANSPORT_RELEASE_URL:-${REPO}/releases/download/v${VERSION}}"
SB_VERSION="1.13.18-extended-2.6.5"
MODE="${1:-install}"

say() { echo "warp-transport: $*"; }
die() { echo "warp-transport: ОШИБКА: $*" >&2; exit 1; }

ver_ge() {
  awk -v a="$1" -v b="$2" 'BEGIN {
    na=split(a,x,"."); nb=split(b,y,".");
    for (i=1; i<=3; i++) {
      if ((x[i]+0) > (y[i]+0)) exit 0;
      if ((x[i]+0) < (y[i]+0)) exit 1;
    }
    exit 0;
  }'
}

singbox_supported() {
  case "$1" in
    *-extended-*) ;;
    *) return 1 ;;
  esac
  base="${1%%-extended-*}"
  ext="${1#*-extended-}"
  ver_ge "$base" "1.13.14" && ver_ge "$ext" "2.5.2"
}

[ "$(id -u)" = "0" ] || die "запустите от root"
[ -f /etc/openwrt_release ] || die "поддерживается только OpenWrt"
. /etc/openwrt_release
REL="${DISTRIB_RELEASE:-}"
ARCH="${DISTRIB_ARCH:-}"
TGT="$(printf '%s' "${DISTRIB_TARGET:-}" | tr '/' '_')"
[ -n "$REL" ] && [ -n "$ARCH" ] && [ -n "$TGT" ] || die "не удалось определить версию/архитектуру OpenWrt"

case "$REL" in
  24.10*) PM=opkg; EXT=ipk ;;
  25.12*) PM=apk; EXT=apk ;;
  *) die "поддерживаются OpenWrt 24.10 и 25.12, обнаружено $REL" ;;
esac

case "$ARCH" in
  mipsel_24kc|x86_64|aarch64_cortex-a53) ;;
  *) die "для архитектуры $ARCH пакет warp-transport пока не собран" ;;
esac

if [ "$MODE" = "remove" ]; then
  [ -x /etc/init.d/warp-transport ] && /etc/init.d/warp-transport stop >/dev/null 2>&1 || true
  [ -x /etc/init.d/warp-transport ] && /etc/init.d/warp-transport disable >/dev/null 2>&1 || true
  if [ "$PM" = "opkg" ]; then
    opkg remove warp-transport >/dev/null 2>&1 || true
  else
    apk del warp-transport >/dev/null 2>&1 || true
  fi
  rm -rf /tmp/luci-modulecache /tmp/luci-indexcache*
  [ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
  say "удалён; данные /etc/warp-transport сохранены"
  exit 0
fi

fetch() {
  url="$1"; out="$2"
  attempt=1
  while [ "$attempt" -le 3 ]; do
    rm -f "$out"
    if command -v curl >/dev/null 2>&1; then
      curl -fsSL --connect-timeout 15 --max-time 180 -o "$out" "$url" && return 0
    elif command -v wget >/dev/null 2>&1; then
      wget -qO "$out" "$url" && return 0
    else
      return 1
    fi
    [ "$attempt" -lt 3 ] && sleep 2
    attempt=$((attempt + 1))
  done
  return 1
}

TMP="$(mktemp -d /tmp/wt-install.XXXXXX 2>/dev/null || echo /tmp/wt-install-$$)"
mkdir -p "$TMP"
trap 'rm -rf "$TMP"' EXIT INT TERM

say "OpenWrt $REL, $ARCH, $TGT — установка/обновление warp-transport $VERSION"

if [ "$PM" = "opkg" ]; then
  opkg update >/tmp/wt-opkg-update.log 2>&1 || true
  for p in curl ip-full ca-bundle firewall4 kmod-inet-diag kmod-tun kmod-nft-queue; do
    opkg list-installed 2>/dev/null | grep -q "^$p " || opkg install "$p" >/tmp/wt-opkg-dep.log 2>&1 || die "не удалось установить $p: $(tail -3 /tmp/wt-opkg-dep.log | tr '\n' ' ')"
  done
else
  apk update >/tmp/wt-apk-update.log 2>&1 || die "apk update: $(tail -3 /tmp/wt-apk-update.log | tr '\n' ' ')"
  apk add curl ip-full ca-bundle firewall4 kmod-inet-diag kmod-tun kmod-nft-queue >/tmp/wt-apk-dep.log 2>&1 || die "не удалось установить базовые зависимости: $(tail -3 /tmp/wt-apk-dep.log | tr '\n' ' ')"
fi

AWG_BASE="https://github.com/Slava-Shchipunov/awg-openwrt/releases/download/v$REL"
AWG_FILES=""
for p in kmod-amneziawg amneziawg-tools; do
  installed=0
  if [ "$PM" = "opkg" ]; then
    opkg list-installed 2>/dev/null | grep -q "^$p " && installed=1
  else
    apk info -e "$p" >/dev/null 2>&1 && installed=1
  fi
  if [ "$installed" = "1" ]; then
    say "$p уже установлен — пропускаем"
    continue
  fi
  fetch "$AWG_BASE/${p}_v${REL}_${ARCH}_${TGT}.${EXT}" "$TMP/${p}.${EXT}" || die "не удалось скачать $p для ${REL}/${ARCH}/${TGT}"
  AWG_FILES="$AWG_FILES $TMP/${p}.${EXT}"
done

SB_URL="https://github.com/shtorm-7/sing-box-extended/releases/download/v${SB_VERSION}/sing-box-extended_${SB_VERSION}_openwrt_${ARCH}.${EXT}"
SB_EXT=""
if [ -x /usr/bin/sing-box ]; then
  SB_VER="$(/usr/bin/sing-box version 2>/dev/null | sed -n '1s/^sing-box version //p')"
  singbox_supported "$SB_VER" || die "установленный /usr/bin/sing-box ${SB_VER:-unknown} не поддерживается; нужен sing-box-extended >= 1.13.14-extended-2.5.2; второй sing-box не устанавливается"
  say "используется установленный /usr/bin/sing-box $SB_VER"
else
  fetch "$SB_URL" "$TMP/sing-box-extended.${EXT}" || die "не удалось скачать sing-box-extended для ${ARCH}"
  SB_EXT="$TMP/sing-box-extended.${EXT}"
fi

OUR_URL="${WARP_TRANSPORT_URL:-${RELEASE_URL}/warp-transport_${VERSION}_${ARCH}.${EXT}}"
SUMS_URL="${WARP_TRANSPORT_SUMS_URL:-${RELEASE_URL}/SHA256SUMS}"
fetch "$OUR_URL" "$TMP/warp-transport.${EXT}" || die "не удалось скачать пакет warp-transport: $OUR_URL"
fetch "$SUMS_URL" "$TMP/SHA256SUMS" || die "не удалось скачать SHA256SUMS: $SUMS_URL"
EXPECTED="$(awk -v f="warp-transport_${VERSION}_${ARCH}.${EXT}" '$2==f {print $1; exit}' "$TMP/SHA256SUMS")"
ACTUAL="$(sha256sum "$TMP/warp-transport.${EXT}" | awk '{print $1}')"
[ -n "$EXPECTED" ] || die "в SHA256SUMS нет пакета warp-transport_${VERSION}_${ARCH}.${EXT}"
[ "$EXPECTED" = "$ACTUAL" ] || die "контрольная сумма warp-transport не совпадает"

if [ "$PM" = "opkg" ]; then
  if [ -n "$AWG_FILES$SB_EXT" ]; then
    opkg install $AWG_FILES $SB_EXT >/tmp/wt-opkg-runtime.log 2>&1 || die "зависимости: $(tail -5 /tmp/wt-opkg-runtime.log | tr '\n' ' ')"
  fi
  opkg install "$TMP/warp-transport.ipk" >/tmp/wt-opkg-install.log 2>&1 || die "установка: $(tail -5 /tmp/wt-opkg-install.log | tr '\n' ' ')"
else
  if [ -n "$AWG_FILES$SB_EXT" ]; then
    apk add --allow-untrusted $AWG_FILES $SB_EXT >/tmp/wt-apk-runtime.log 2>&1 || die "зависимости: $(tail -5 /tmp/wt-apk-runtime.log | tr '\n' ' ')"
  fi
  apk add --allow-untrusted "$TMP/warp-transport.apk" >/tmp/wt-apk-install.log 2>&1 || die "установка: $(tail -5 /tmp/wt-apk-install.log | tr '\n' ' ')"
fi

i=0
while [ "$i" -lt 15 ]; do
  /etc/init.d/warp-transport status >/dev/null 2>&1 && break
  sleep 1
  i=$((i + 1))
done
/etc/init.d/warp-transport status >/dev/null 2>&1 || die "служба warp-transport не запустилась, смотрите /var/log/warp-transport.log"
say "готово: служба работает; LuCI → Services → WARP-транспорт; порт 8090"
