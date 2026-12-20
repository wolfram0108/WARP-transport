#!/bin/sh
# Installs or updates warp-transport on OpenWrt 24.10 (opkg) or 25.12 (apk).
# Usage: wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh
# Remove: wget -qO- .../install.sh | sh -s -- remove
set -u

REPO="${WARP_TRANSPORT_REPO:-https://github.com/wolfram0108/WARP-transport}"
VERSION="1.1"
RELEASE_URL="${WARP_TRANSPORT_RELEASE_URL:-${REPO}/releases/download/v${VERSION}}"
SB_VERSION="1.13.18-extended-2.6.5"
SB_MIN_BASE="1.13.14"
SB_MIN_EXT="2.5.2"
SB_MIN="${SB_MIN_BASE}-extended-${SB_MIN_EXT}"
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
  ver_ge "$base" "$SB_MIN_BASE" && ver_ge "$ext" "$SB_MIN_EXT"
}

singbox_version() {
  [ -x /usr/bin/sing-box ] || return 0
  /usr/bin/sing-box version 2>/dev/null | sed -n '1s/^sing-box version //p'
}

singbox_pkg_installed() {
  if [ "$PM" = "opkg" ]; then
    opkg list-installed 2>/dev/null | grep -q "^$1 "
  else
    apk info -e "$1" >/dev/null 2>&1
  fi
}

singbox_package_owns_binary() {
  if [ "$PM" = "opkg" ]; then
    for f in /usr/lib/opkg/info/*.list; do
      [ -f "$f" ] || continue
      grep -qx '/usr/bin/sing-box' "$f" && return 0
    done
    return 1
  fi
  singbox_pkg_installed sing-box && return 0
  singbox_pkg_installed sing-box-extended
}

singbox_process_running() {
  ps w 2>/dev/null | grep -q "[s]ing-box run -c $PODKOP_CONFIG_PATH"
}

singbox_pkg_size() {
  curl -fsSLI --connect-timeout 15 --max-time 30 "$SB_URL" 2>/dev/null | awk '
    { line = tolower($0) }
    line ~ /^content-length:/ {
      v = $2; gsub("\r", "", v)
      if (v ~ /^[0-9]+$/) n = v
    }
    END { print n + 0 }'
}

check_tmp_capacity() {
  need_kb="$1"
  avail_kb="$(df -Pk /tmp 2>/dev/null | awk 'NR == 2 { print $4 }')"
  mem_kb="$(awk '/^MemAvailable:/ { print $2 }' /proc/meminfo 2>/dev/null)"
  if [ -z "$avail_kb" ] || [ -z "$mem_kb" ]; then
    say "не удалось проверить свободное место в /tmp и память — продолжаю"
    return 0
  fi
  if [ "$avail_kb" -lt "$need_kb" ] || [ "$mem_kb" -lt "$need_kb" ]; then
    die "недостаточно места в /tmp или памяти для пакета sing-box (${need_kb} КБ): /tmp свободно ${avail_kb} КБ, MemAvailable ${mem_kb} КБ"
  fi
}

download_singbox() {
  if [ "$SB_SIZE_KB" -eq 0 ]; then
    SB_SIZE_BYTES="$(singbox_pkg_size)"
    case "$SB_SIZE_BYTES" in ''|*[!0-9]*) SB_SIZE_BYTES=0 ;; esac
    SB_SIZE_KB=$(( (SB_SIZE_BYTES + 1023) / 1024 ))
  fi
  if [ "$SB_SIZE_KB" -gt 0 ]; then
    check_tmp_capacity "$SB_SIZE_KB"
  else
    say "не удалось узнать размер пакета sing-box — проверка свободного места в /tmp пропущена"
  fi
  fetch "$SB_URL" "$TMP/sing-box-extended.${EXT}" || die "не удалось скачать sing-box-extended ${SB_VERSION} для ${ARCH}"
  SB_EXT="$TMP/sing-box-extended.${EXT}"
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

PODKOP_CONFIG_PATH=""
if command -v uci >/dev/null 2>&1; then
  PODKOP_CONFIG_PATH="$(uci -q get podkop.settings.config_path 2>/dev/null || true)"
fi
[ -n "$PODKOP_CONFIG_PATH" ] || PODKOP_CONFIG_PATH="/etc/sing-box/config.json"
PODKOP_WAS_RUNNING=0
SINGBOX_SERVICE_WAS_RUNNING=0
SB_CONFIG_OK=1
SB_SIZE_KB=0
PRESERVE_DIR=""
PRESERVE_LIST=""
SERVICES_PENDING=0
SERVICES_DONE=0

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

preserve_singbox_files() {
  PRESERVE_DIR="$TMP/singbox-preserve"
  mkdir -p "$PRESERVE_DIR"
  PRESERVE_LIST="/etc/init.d/sing-box /etc/config/sing-box /etc/sing-box/config.json /lib/upgrade/keep.d/sing-box"
  if [ "$PODKOP_CONFIG_PATH" != "/etc/sing-box/config.json" ]; then
    PRESERVE_LIST="$PRESERVE_LIST $PODKOP_CONFIG_PATH"
  fi
  for f in $PRESERVE_LIST; do
    [ -e "$f" ] || continue
    name="$(printf '%s' "$f" | tr '/' '_')"
    cp -p "$f" "$PRESERVE_DIR/$name" || die "не удалось сохранить $f"
  done
}

restore_singbox_files() {
  [ -n "$PRESERVE_DIR" ] || return 0
  for f in $PRESERVE_LIST; do
    name="$(printf '%s' "$f" | tr '/' '_')"
    [ -f "$PRESERVE_DIR/$name" ] || continue
    mkdir -p "${f%/*}"
    cp -p "$PRESERVE_DIR/$name" "$f" 2>/dev/null || true
  done
}

restore_singbox_services() {
  [ "$SERVICES_PENDING" = 1 ] || return 0
  if [ "$PODKOP_WAS_RUNNING" = 1 ]; then
    if [ "$SB_CONFIG_OK" != 1 ]; then
      say "podkop не перезапущен: конфигурация sing-box не прошла проверку (/tmp/wt-singbox-check.log)"
      return 1
    fi
    say "перезапускаю podkop на обновлённом sing-box"
    if [ -x /etc/init.d/podkop ]; then
      /etc/init.d/podkop restart >/tmp/wt-podkop-restart.log 2>&1 || true
    else
      /usr/bin/podkop restart >/tmp/wt-podkop-restart.log 2>&1 || true
    fi
    i=0
    while [ "$i" -lt 20 ]; do
      singbox_process_running && break
      sleep 1
      i=$((i + 1))
    done
    if ! singbox_process_running; then
      say "ОШИБКА: podkop не поднял sing-box после обновления; смотрите /tmp/wt-podkop-restart.log"
      return 1
    fi
    say "podkop снова работает на обновлённом sing-box"
  elif [ "$SINGBOX_SERVICE_WAS_RUNNING" = 1 ]; then
    if [ -x /etc/init.d/sing-box ] && ! /etc/init.d/sing-box running >/dev/null 2>&1; then
      say "перезапускаю sing-box после обновления"
      if ! /etc/init.d/sing-box start >/tmp/wt-singbox-restart.log 2>&1; then
        say "ОШИБКА: не удалось перезапустить sing-box: $(tail -3 /tmp/wt-singbox-restart.log | tr '\n' ' ')"
        return 1
      fi
    fi
  fi
  return 0
}

cleanup() {
  if [ "${SERVICES_PENDING:-0}" = 1 ] && [ "${SERVICES_DONE:-0}" != 1 ]; then
    restore_singbox_services || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT INT TERM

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
UPGRADE_SINGBOX=0
if [ -x /usr/bin/sing-box ]; then
  SB_VER="$(singbox_version)"
  if singbox_supported "$SB_VER"; then
    say "используется установленный /usr/bin/sing-box $SB_VER"
  else
    say "установленный /usr/bin/sing-box ${SB_VER:-unknown} не поддерживается; нужен sing-box-extended >= $SB_MIN"
    case "${WARP_TRANSPORT_UPGRADE_SINGBOX:-}" in
      1)
        UPGRADE_SINGBOX=1
        say "обновление sing-box разрешено переменной WARP_TRANSPORT_UPGRADE_SINGBOX"
        ;;
      *)
        if ( : </dev/tty ) 2>/dev/null && ( : >/dev/tty ) 2>/dev/null; then
          printf 'warp-transport: заменить /usr/bin/sing-box на sing-box-extended %s? podkop и другие службы, использующие этот файл, будут перезапущены с сохранением их настроек. [y/N] ' "$SB_VERSION" >/dev/tty
          REPLY=""
          read -r REPLY < /dev/tty 2>/dev/null || REPLY=""
          case "$REPLY" in
            [yY]|[yY][eE][sS]) UPGRADE_SINGBOX=1 ;;
          esac
        fi
        ;;
    esac
    if [ "$UPGRADE_SINGBOX" != 1 ]; then
      die "установка остановлена: /usr/bin/sing-box не обновлён; для неинтерактивного обновления задайте WARP_TRANSPORT_UPGRADE_SINGBOX=1"
    fi
    download_singbox
  fi
else
  download_singbox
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
  if [ -n "$AWG_FILES" ]; then
    opkg install $AWG_FILES >/tmp/wt-opkg-awg.log 2>&1 || die "не удалось установить AmneziaWG: $(tail -5 /tmp/wt-opkg-awg.log | tr '\n' ' ')"
  fi
else
  if [ -n "$AWG_FILES" ]; then
    apk add --allow-untrusted $AWG_FILES >/tmp/wt-apk-awg.log 2>&1 || die "не удалось установить AmneziaWG: $(tail -5 /tmp/wt-apk-awg.log | tr '\n' ' ')"
  fi
fi

if [ -n "$SB_EXT" ]; then
  SB_LOG="/tmp/wt-${PM}-singbox.log"
  SB_INSTALLED=0
  if [ "$UPGRADE_SINGBOX" = 1 ]; then
    preserve_singbox_files
    if [ -x /etc/init.d/sing-box ] && /etc/init.d/sing-box running >/dev/null 2>&1; then
      SINGBOX_SERVICE_WAS_RUNNING=1
    fi
    if [ -x /etc/init.d/podkop ] && [ -x /usr/bin/podkop ] && { singbox_process_running || /etc/init.d/podkop status >/dev/null 2>&1; }; then
      PODKOP_WAS_RUNNING=1
    fi
    say "настройки и init-скрипт sing-box сохраняются; копия бинаря не создаётся"
  fi
  if [ "$PM" = "opkg" ]; then
    if [ "$UPGRADE_SINGBOX" = 1 ] && ! singbox_package_owns_binary; then
      if opkg install --force-overwrite "$SB_EXT" >"$SB_LOG" 2>&1; then
        SB_INSTALLED=1
      fi
    else
      if opkg install "$SB_EXT" >"$SB_LOG" 2>&1; then
        SB_INSTALLED=1
      fi
    fi
  else
    if apk add --allow-untrusted "$SB_EXT" >"$SB_LOG" 2>&1; then
      SB_INSTALLED=1
    fi
  fi
  if [ "$SB_INSTALLED" != 1 ] && [ "$PM" = "apk" ] && singbox_pkg_installed sing-box && grep -q 'world\[sing-box><' "$SB_LOG"; then
    say "apk: снимаю закрепление пакета sing-box и повторяю установку"
    apk del sing-box >>"$SB_LOG" 2>&1 || true
    if apk add --allow-untrusted "$SB_EXT" >>"$SB_LOG" 2>&1; then
      SB_INSTALLED=1
    fi
  fi
  NEW_SB_VER="$(singbox_version)"
  if ! singbox_supported "$NEW_SB_VER"; then
    if [ "$UPGRADE_SINGBOX" = 1 ]; then
      restore_singbox_files
    fi
    die "не удалось обновить /usr/bin/sing-box до sing-box-extended $SB_VERSION (установлено: ${NEW_SB_VER:-unknown}); подробности: $SB_LOG"
  fi
  if [ "$UPGRADE_SINGBOX" = 1 ]; then
    restore_singbox_files
    if [ -f "$PODKOP_CONFIG_PATH" ]; then
      if ! /usr/bin/sing-box check -c "$PODKOP_CONFIG_PATH" >/tmp/wt-singbox-check.log 2>&1; then
        SB_CONFIG_OK=0
        say "предупреждение: конфигурация $PODKOP_CONFIG_PATH не прошла проверку новым sing-box; подробности: /tmp/wt-singbox-check.log"
      fi
    fi
    SERVICES_PENDING=1
  fi
  if [ "$SB_INSTALLED" = 1 ]; then
    say "установлен /usr/bin/sing-box $NEW_SB_VER"
  else
    say "внимание: $PM сообщил об ошибке, но /usr/bin/sing-box обновлён до $NEW_SB_VER; подробности: $SB_LOG"
  fi
fi

if [ "$PM" = "opkg" ]; then
  opkg install "$TMP/warp-transport.ipk" >/tmp/wt-opkg-install.log 2>&1 || die "установка: $(tail -5 /tmp/wt-opkg-install.log | tr '\n' ' ')"
else
  apk add --allow-untrusted "$TMP/warp-transport.apk" >/tmp/wt-apk-install.log 2>&1 || die "установка: $(tail -5 /tmp/wt-apk-install.log | tr '\n' ' ')"
fi

i=0
while [ "$i" -lt 15 ]; do
  /etc/init.d/warp-transport status >/dev/null 2>&1 && break
  sleep 1
  i=$((i + 1))
done
/etc/init.d/warp-transport status >/dev/null 2>&1 || die "служба warp-transport не запустилась, смотрите /var/log/warp-transport.log"

if [ "$SERVICES_PENDING" = 1 ] && [ "$SERVICES_DONE" != 1 ]; then
  if restore_singbox_services; then
    SERVICES_DONE=1
  else
    SERVICES_DONE=1
    die "не удалось восстановить работу podkop/sing-box после обновления; смотрите логи в /tmp"
  fi
fi

say "готово: служба работает; LuCI → Services → WARP-транспорт; порт 8090"
