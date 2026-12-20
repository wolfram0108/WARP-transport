#!/bin/sh
# Installs or updates warp-transport on OpenWrt 24.10 (opkg) or 25.12 (apk).
# Usage: wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh
# Remove: wget -qO- .../install.sh | sh -s -- remove
set -u
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy

REPO="${WARP_TRANSPORT_REPO:-https://github.com/wolfram0108/WARP-transport}"
VERSION="1.2"
RELEASE_URL="${WARP_TRANSPORT_RELEASE_URL:-${REPO}/releases/download/v${VERSION}}"
SB_REPO="${WARP_TRANSPORT_SINGBOX_REPO:-shtorm-7/sing-box-extended}"
AWG_REPO="${WARP_TRANSPORT_AWG_REPO:-Slava-Shchipunov/awg-openwrt}"
AWG_TOOLS_MIN="${WARP_TRANSPORT_AWG_TOOLS_MIN:-1.0.20250903}"
SB_VERSION="${WARP_TRANSPORT_SINGBOX_VERSION:-1.13.18-extended-2.6.5}"
SB_MIN_BASE="${WARP_TRANSPORT_SINGBOX_MIN_BASE:-1.13.14}"
SB_MIN_EXT="${WARP_TRANSPORT_SINGBOX_MIN_EXT:-2.5.2}"
SB_MIN="${SB_MIN_BASE}-extended-${SB_MIN_EXT}"
PANEL_PORT="${WARP_TRANSPORT_PANEL_PORT:-8090}"
NET_TIMEOUT="${WARP_TRANSPORT_NET_TIMEOUT:-120}"
MODE="${1:-install}"

say() { echo "warp-transport: $*"; }
die() { echo "warp-transport: ОШИБКА: $*" >&2; exit 1; }
step() { printf '\n==> %s\n' "$*"; }
wait_msg() { printf '  [ .. ] %s\n' "$*"; }
ok_msg() { printf '  [ OK ] %s\n' "$*"; }
fail_msg() { printf '  [FAIL] %s\n' "$*"; }
skip_msg() { printf '  [SKIP] %s\n' "$*"; }

preflight_dependencies() {
  _manifest="$1"
  _failed=0
  : > "$TMP/control-plane.conf"
  while IFS='|' read -r dep_type dep_name dep_target dep_timeout dep_attempts; do
    case "$dep_type" in ''|'#'*) continue ;; esac
    case "$dep_type" in
      https)
        [ -n "$dep_attempts" ] || dep_attempts=1
        if [ "$dep_name" = "cloudflare_control" ]; then
          for _cp_url in $dep_target; do
            printf '%s\n' "$_cp_url" >> "$TMP/control-plane.conf"
          done
        fi
        _dep_ok=0
        for _target in $dep_target; do
          wait_msg "preflight: $dep_name — $_target"
          _code=""
          _attempt=1
          while [ "$_attempt" -le "$dep_attempts" ]; do
            _code="$(curl -sS --http1.1 --noproxy '*' --connect-timeout "$dep_timeout" --max-time "$dep_timeout" -o /dev/null -w '%{http_code}' "$_target" 2>/dev/null || true)"
            [ -n "$_code" ] && [ "$_code" != 000 ] && break
            _attempt=$((_attempt + 1))
          done
          if [ -n "$_code" ] && [ "$_code" != 000 ]; then
            ok_msg "preflight: $dep_name — $_target доступен (HTTP $_code)"
            _dep_ok=1
            break
          else
            wait_msg "preflight: $dep_name — $_target недоступен, пробуем следующий"
          fi
        done
        if [ "$_dep_ok" = 1 ]; then
          ok_msg "preflight: $dep_name — доступен"
        else
          fail_msg "preflight: $dep_name — недоступен на всех адресах"
          _failed=1
        fi
        ;;
      *)
        fail_msg "preflight: $dep_name — неизвестный тип $dep_type"
        _failed=1
        ;;
    esac
  done < "$_manifest"
  if [ "$_failed" != 0 ]; then
    rm -f /tmp/wt-opkg-update.log /tmp/wt-opkg-dep.log /tmp/wt-apk-update.log /tmp/wt-apk-dep.log
    die "не все внешние зависимости доступны; установка остановлена"
  fi
}

refresh_pm_lists() {
  if [ "$PM" = opkg ]; then
    wait_msg "обновление списков opkg"
    if run_bounded "$NET_TIMEOUT" opkg update >/tmp/wt-opkg-update.log 2>&1; then
      ok_msg "списки opkg обновлены"
      return 0
    fi
    fail_msg "списки opkg не обновлены"
    return 1
  else
    wait_msg "обновление списков apk"
    if run_bounded "$NET_TIMEOUT" apk update >/tmp/wt-apk-update.log 2>&1; then
      ok_msg "списки apk обновлены"
      return 0
    fi
    fail_msg "списки apk не обновлены"
    return 1
  fi
}

install_packages() {
  if [ "$PM" = opkg ]; then
    for p in "$@"; do
      if opkg list-installed 2>/dev/null | grep -q "^$p "; then
        ok_msg "$p уже установлен"
        continue
      fi
      wait_msg "установка $p"
      attempt=1
      while [ "$attempt" -le 3 ]; do
        if run_bounded "$NET_TIMEOUT" opkg install "$p" >>/tmp/wt-opkg-dep.log 2>&1; then
          ok_msg "$p установлен"
          break
        fi
        fail_msg "установка $p: попытка $attempt/3 не удалась"
        [ "$attempt" -eq 3 ] && die "не удалось установить $p: $(tail -3 /tmp/wt-opkg-dep.log | tr '\n' ' ')"
        refresh_pm_lists || true
        attempt=$((attempt + 1))
      done
    done
  else
    missing=""
    for p in "$@"; do
      if apk info -e "$p" >/dev/null 2>&1; then
        ok_msg "$p уже установлен"
      else
        missing="$missing $p"
      fi
    done
    [ -n "$missing" ] || return 0
    wait_msg "установка пакетов:$missing"
    attempt=1
    while [ "$attempt" -le 3 ]; do
      if run_bounded "$NET_TIMEOUT" apk add $missing >>/tmp/wt-apk-dep.log 2>&1; then
        ok_msg "установлены:$missing"
        return 0
      fi
      fail_msg "установка пакетов: попытка $attempt/3 не удалась"
      [ "$attempt" -eq 3 ] && die "не удалось установить базовые зависимости: $(tail -3 /tmp/wt-apk-dep.log | tr '\n' ' ')"
      refresh_pm_lists || true
      attempt=$((attempt + 1))
    done
  fi
}

run_bounded() {
  _limit="$1"; shift
  if command -v setsid >/dev/null 2>&1; then
    setsid "$@" &
  else
    "$@" &
  fi
  _pid=$!
  (
    sleep "$_limit"
    kill -TERM -"$_pid" 2>/dev/null || kill -TERM "$_pid" 2>/dev/null || true
    sleep 1
    kill -KILL -"$_pid" 2>/dev/null || kill -KILL "$_pid" 2>/dev/null || true
  ) >/dev/null 2>&1 &
  _wd=$!
  wait "$_pid"
  _rc=$?
  kill "$_wd" 2>/dev/null || true
  wait "$_wd" 2>/dev/null || true
  return $_rc
}

verify_github_asset() {
  _repo="$1"; _tag="$2"; _asset="$3"; _file="$4"
  _digest="$(curl -fsSL --connect-timeout 15 --max-time 30 \
    "https://api.github.com/repos/${_repo}/releases/tags/${_tag}" 2>/dev/null | tr -d ' \n\r\t' | awk -v want="$_asset" '
      {
        key = "\"name\":\"" want "\""
        i = index($0, key)
        if (i == 0) next
        rest = substr($0, i + length(key))
        nextName = index(rest, "\"name\":")
        if (nextName > 0) rest = substr(rest, 1, nextName - 1)
        prefix = "\"digest\":\"sha256:"
        d = index(rest, prefix)
        if (d == 0) next
        rest = substr(rest, d + length(prefix))
        q = index(rest, "\"")
        if (q > 0) print substr(rest, 1, q - 1)
      }')"
  [ -n "$_digest" ] || die "не получена контрольная сумма $_asset с GitHub"
  _actual="$(sha256sum "$_file" | awk '{print $1}')"
  [ "$_digest" = "$_actual" ] || die "контрольная сумма $_asset не совпадает"
}

ensure_panel_firewall() {
  if [ ! -f /etc/config/firewall ] || ! command -v uci >/dev/null 2>&1; then
    skip_msg "firewall: uci/firewall недоступен"
    return 0
  fi
  zones="$(uci -q show firewall | sed -n 's/^firewall\.\([^=]*\)=zone$/\1/p')"
  changed=0
  for z in $zones; do
    name="$(uci -q get firewall.$z.name)"
    [ -n "$name" ] || name="$z"
    case "$(uci -q get firewall.$z.input)" in REJECT|DROP) ;; *) continue ;; esac
    already=0
    expose=0
    rules="$(uci -q show firewall | sed -n 's/^firewall\.\([^=]*\)=rule$/\1/p')"
    for r in $rules; do
      [ "$(uci -q get firewall.$r.enabled)" = "0" ] && continue
      [ "$(uci -q get firewall.$r.target)" = "ACCEPT" ] || continue
      [ "$(uci -q get firewall.$r.src)" = "$name" ] || continue
      proto="$(uci -q get firewall.$r.proto)"
      ports="$(uci -q get firewall.$r.dest_port)"
      proto_ok=0
      [ -z "$proto" ] && proto_ok=1
      for pr in $proto; do
        case "$pr" in tcp|all) proto_ok=1 ;; esac
      done
      [ "$proto_ok" = 1 ] || continue
      for p in $ports; do
        [ "$p" = "$PANEL_PORT" ] && already=1
        case "$p" in 80|443) expose=1 ;; esac
      done
    done
    [ "$already" = 1 ] && continue
    [ "$expose" = 1 ] || continue
    sec="allow_${z}_warp"
    uci set firewall.$sec=rule
    uci set firewall.$sec.name="Allow-${name}-WARP"
    uci set firewall.$sec.src="$name"
    uci set firewall.$sec.proto=tcp
    uci set firewall.$sec.dest_port="$PANEL_PORT"
    uci set firewall.$sec.target=ACCEPT
    changed=1
  done
  if [ "$changed" = 1 ]; then
    uci commit firewall
    if /etc/init.d/firewall reload >/dev/null 2>&1; then
      ok_msg "firewall: добавлено правило для порта ${PANEL_PORT}"
    else
      fail_msg "firewall: правило добавлено, но reload не удался"
    fi
  else
    ok_msg "firewall: изменений не требуется"
  fi
}

remove_panel_firewall() {
  if [ ! -f /etc/config/firewall ] || ! command -v uci >/dev/null 2>&1; then
    return 0
  fi
  _removed=0
  _rules="$(uci -q show firewall | sed -n 's/^firewall\.\([^=]*\)=rule$/\1/p')"
  for _r in $_rules; do
    case "$_r" in allow_*_warp) ;; *) continue ;; esac
    case "$(uci -q get firewall.$_r.name)" in Allow-*-WARP) ;; *) continue ;; esac
    uci -q delete "firewall.$_r" && _removed=1
  done
  if [ "$_removed" = 1 ]; then
    uci commit firewall
    /etc/init.d/firewall reload >/dev/null 2>&1 || true
  fi
  return 0
}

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

awg_tools_version_ok() {
  _v="${1%%-*}"
  ver_ge "$_v" "$AWG_TOOLS_MIN"
}

awg_kmod_version_ok() {
  _v="${1%%-*}"
  case "$_v" in
    *.*.*.*) return 0 ;;
    *) return 1 ;;
  esac
}

awg_version_ok() {
  case "$1" in
    amneziawg-tools) awg_tools_version_ok "$2" ;;
    kmod-amneziawg) awg_kmod_version_ok "$2" ;;
    *) return 1 ;;
  esac
}

pkg_installed_version() {
  _name="$1"
  if [ "$PM" = "opkg" ]; then
    opkg list-installed 2>/dev/null | awk -v n="$_name" '$1==n {print $3; exit}'
  else
    apk info -e -v "$_name" 2>/dev/null | head -n1 | sed -n "s/^${_name}-//p"
  fi
}

pkg_field() {
  _file="$1"
  _field="$2"
  case "$_file" in
    *.ipk)
      _d="$(mktemp -d "$TMP/pkgmeta.XXXXXX")" || return 1
      _out=""
      if tar -xzf "$_file" -C "$_d" ./control.tar.gz 2>/dev/null || tar -xzf "$_file" -C "$_d" control.tar.gz 2>/dev/null; then
        if [ -f "$_d/control.tar.gz" ]; then
          if tar -xzf "$_d/control.tar.gz" -C "$_d" ./control 2>/dev/null || tar -xzf "$_d/control.tar.gz" -C "$_d" control 2>/dev/null; then
            if [ -f "$_d/control" ]; then
              _out="$(awk -v k="$_field" 'index($0,k":")==1 {v=substr($0,length(k)+3); print v; exit}' "$_d/control")"
            fi
          fi
        fi
      fi
      rm -rf "$_d"
      printf '%s\n' "$_out"
      ;;
    *.apk)
      if command -v apk >/dev/null 2>&1; then
        apk adbdump "$_file" 2>/dev/null | awk -v k="$_field" '
          { line=$0; sub(/^[ \t]+/,"",line); name=line; sub(/:.*/,"",name); if (name==k || tolower(name)==tolower(k)) { sub(/^[^:]*:[ \t]*/,"",line); print line; exit } }'
      fi
      ;;
  esac
}

add_sideload_dir() {
  [ -n "$1" ] || return 0
  case "$SIDELOAD_DIRS" in
    *"|$1|"*) return 0 ;;
  esac
  SIDELOAD_DIRS="${SIDELOAD_DIRS}|$1|"
}

init_sideload_dirs() {
  SIDELOAD_DIRS=""
  add_sideload_dir "${WARP_TRANSPORT_SIDELOAD_DIR:-}"
  case "$0" in
    *.sh|*/*)
      if [ -f "$0" ]; then
        add_sideload_dir "$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
      fi
      ;;
  esac
  _cwd="$(pwd)"
  add_sideload_dir "$_cwd"
  add_sideload_dir "$_cwd/packages"
}

verify_sideload_checksum() {
  _src="$1"
  _sums="$(dirname "$_src")/SHA256SUMS"
  _base="$(basename "$_src")"
  _want="$(sha256sum "$_src" | awk '{print $1}')"
  if [ -f "$_sums" ]; then
    _exp="$(awk -v f="$_base" '$2==f {print $1; exit}' "$_sums")"
    if [ -n "$_exp" ]; then
      [ "$_exp" = "$_want" ] || die "SHA-256 локального пакета $_base не совпадает с $_sums"
      ok_msg "SHA-256 $_base подтверждена по локальному SHA256SUMS"
      return 0
    fi
  fi
  skip_msg "SHA256SUMS рядом с $_base не найден — используется локальный файл"
}

sideload_pick_awg() {
  _name="$1"
  _dest="$2"
  _oldifs=$IFS
  IFS='|'
  for _d in $SIDELOAD_DIRS; do
    IFS=$_oldifs
    for _f in "$_d"/${_name}_*.${EXT} "$_d"/${_name}.${EXT}; do
      [ -f "$_f" ] || continue
      _ver="$(pkg_field "$_f" Version)"
      [ -n "$_ver" ] || continue
      awg_version_ok "$_name" "$_ver" || continue
      _arch="$(pkg_field "$_f" Architecture)"
      [ -n "$_arch" ] || _arch="$(pkg_field "$_f" arch)"
      if [ -n "$_arch" ] && [ "$_arch" != "$ARCH" ] && [ "$_arch" != "all" ]; then
        continue
      fi
      if [ "$_name" = "kmod-amneziawg" ] && [ "$PM" = "opkg" ]; then
        _deps="$(pkg_field "$_f" Depends)"
        _kv="$(pkg_installed_version kernel)"
        case "$_deps" in
          *"kernel (=$_kv)"*) ;;
          *) skip_msg "локальный $_f не подходит к ядру $_kv"; continue ;;
        esac
      fi
      cp -f "$_f" "$_dest" || die "не удалось взять локальный пакет $_f"
      verify_sideload_checksum "$_f"
      SIDELOAD_SOURCE="$_f"
      SIDELOAD_VERSION="$_ver"
      IFS=$_oldifs
      return 0
    done
  done
  IFS=$_oldifs
  return 1
}

sideload_pick_warp() {
  _dest="$1"
  _oldifs=$IFS
  IFS='|'
  for _d in $SIDELOAD_DIRS; do
    IFS=$_oldifs
    for _f in "$_d"/warp-transport_${VERSION}_*.${EXT}; do
      [ -f "$_f" ] || continue
      _ver="$(pkg_field "$_f" Version)"
      [ "$_ver" = "$VERSION" ] || continue
      _arch="$(pkg_field "$_f" Architecture)"
      [ -n "$_arch" ] || _arch="$(pkg_field "$_f" arch)"
      if [ -n "$_arch" ] && [ "$_arch" != "$ARCH" ] && [ "$_arch" != "all" ]; then
        continue
      fi
      cp -f "$_f" "$_dest" || die "не удалось взять локальный пакет $_f"
      verify_sideload_checksum "$_f"
      SIDELOAD_SOURCE="$_f"
      IFS=$_oldifs
      return 0
    done
  done
  IFS=$_oldifs
  return 1
}

awg_check_requirements() {
  step "Совместимость AmneziaWG"
  AWG_BASE="https://github.com/${AWG_REPO}/releases/download/v$REL"
  AWG_INSTALL_FILES=""
  AWG_NEW="kmod-amneziawg amneziawg-tools"
  for p in kmod-amneziawg amneziawg-tools; do
    _iv="$(pkg_installed_version "$p")"
    if [ -n "$_iv" ] && awg_version_ok "$p" "$_iv"; then
      ok_msg "$p уже установлен: $_iv"
      continue
    fi
    _dest="$TMP/${p}.${EXT}"
    if sideload_pick_awg "$p" "$_dest"; then
      ok_msg "$p из локальной подложки: $SIDELOAD_VERSION ($SIDELOAD_SOURCE)"
      AWG_INSTALL_FILES="$AWG_INSTALL_FILES $_dest"
      continue
    fi
    _asset="${p}_v${REL}_${ARCH}_${TGT}.${EXT}"
    wait_msg "загрузка $p из репозитория для проверки версии"
    if fetch "$AWG_BASE/$_asset" "$_dest"; then ok_msg "$p загружен"; else fail_msg "$p не загружен"; die "не удалось скачать $p из ${AWG_REPO} для ${REL}/${ARCH}/${TGT}"; fi
    wait_msg "проверка SHA-256 $p"
    if verify_github_asset "$AWG_REPO" "v${REL}" "$_asset" "$_dest"; then ok_msg "SHA-256 $p подтверждена"; fi
    _ver="$(pkg_field "$_dest" Version)"
    if [ -z "$_ver" ] || ! awg_version_ok "$p" "$_ver"; then
      fail_msg "$p: версия ${_ver:-не определена} не поддерживает I1"
      die "в репозитории ${AWG_REPO} для OpenWrt ${REL}/${ARCH}/${TGT} нет требуемой версии $p; установка остановлена до изменения системы"
    fi
    ok_msg "$p из репозитория: версия $_ver"
    AWG_INSTALL_FILES="$AWG_INSTALL_FILES $_dest"
  done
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
    skip_msg "проверка места в /tmp и памяти недоступна"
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
    skip_msg "проверка места в /tmp: размер пакета sing-box неизвестен"
  fi
  wait_msg "загрузка sing-box-extended $SB_VERSION"
  if fetch "$SB_URL" "$TMP/sing-box-extended.${EXT}"; then ok_msg "sing-box-extended загружен"; else fail_msg "sing-box-extended не загружен"; die "не удалось скачать sing-box-extended ${SB_VERSION} для ${ARCH}"; fi
  SB_EXT="$TMP/sing-box-extended.${EXT}"
  wait_msg "проверка SHA-256 sing-box-extended"
  if verify_github_asset "$SB_REPO" "v${SB_VERSION}" "sing-box-extended_${SB_VERSION}_openwrt_${ARCH}.${EXT}" "$SB_EXT"; then ok_msg "SHA-256 sing-box-extended подтверждена"; fi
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
  PANEL_REMOVE_SINGBOX=0
  [ -f /etc/warp-transport/installer-singbox-package ] && PANEL_REMOVE_SINGBOX=1
  PANEL_REMOVE_AWG=""
  [ -f /etc/warp-transport/installer-awg-packages ] && PANEL_REMOVE_AWG="$(cat /etc/warp-transport/installer-awg-packages)"
  # AmneziaWG is a required runtime dependency; remove both current and pre-existing packages when podkop is absent.
  PANEL_REMOVE_AWG="$PANEL_REMOVE_AWG kmod-amneziawg amneziawg-tools"
  PODKOP_PRESENT=0
  if [ "$PM" = opkg ]; then
    opkg list-installed 2>/dev/null | grep -q '^podkop ' && PODKOP_PRESENT=1
  else
    apk info -e podkop >/dev/null 2>&1 && PODKOP_PRESENT=1
  fi
  step "Удаление warp-transport"
  wait_msg "остановка и отключение службы"
  if [ -x /etc/init.d/warp-transport ]; then
    /etc/init.d/warp-transport stop >/dev/null 2>&1 || true
    /etc/init.d/warp-transport disable >/dev/null 2>&1 || true
    ok_msg "служба остановлена и отключена"
  else
    skip_msg "служба warp-transport не установлена"
  fi
  AWG_REMOVE_IFACES=""
  _awg_rm="$(command -v awg 2>/dev/null || command -v amneziawg 2>/dev/null || true)"
  [ -n "$_awg_rm" ] && AWG_REMOVE_IFACES="$("$_awg_rm" show interfaces 2>/dev/null || true)"
  wait_msg "удаление пакета warp-transport"
  if [ "$PM" = "opkg" ]; then
    if opkg list-installed 2>/dev/null | grep -q '^warp-transport '; then
      if run_bounded "$NET_TIMEOUT" opkg remove warp-transport >/tmp/wt-remove.log 2>&1; then
        ok_msg "пакет warp-transport удалён"
      else
        fail_msg "пакет warp-transport не удалён"
        die "не удалось удалить пакет warp-transport"
      fi
    else
      skip_msg "пакет warp-transport не установлен"
    fi
  else
    if apk info -e warp-transport >/dev/null 2>&1; then
      if run_bounded "$NET_TIMEOUT" apk del warp-transport >/tmp/wt-remove.log 2>&1; then
        ok_msg "пакет warp-transport удалён"
      else
        fail_msg "пакет warp-transport не удалён"
        die "не удалось удалить пакет warp-transport"
      fi
    else
      skip_msg "пакет warp-transport не установлен"
    fi
  fi
  step "Зависимости"
  if [ "$PODKOP_PRESENT" = 1 ]; then
    skip_msg "sing-box-extended и AmneziaWG используются podkop — оставлены"
  else
    if [ "$PANEL_REMOVE_SINGBOX" = 1 ]; then
      wait_msg "удаление sing-box-extended"
      if [ "$PM" = opkg ]; then
        if opkg list-installed 2>/dev/null | grep -q '^sing-box-extended '; then
          if run_bounded "$NET_TIMEOUT" opkg remove sing-box-extended >/tmp/wt-remove.log 2>&1; then ok_msg "sing-box-extended удалён"; else fail_msg "sing-box-extended не удалён"; fi
        else
          skip_msg "sing-box-extended не установлен"
        fi
      else
        if apk info -e sing-box-extended >/dev/null 2>&1; then
          if run_bounded "$NET_TIMEOUT" apk del sing-box-extended >/tmp/wt-remove.log 2>&1; then ok_msg "sing-box-extended удалён"; else fail_msg "sing-box-extended не удалён"; fi
        else
          skip_msg "sing-box-extended не установлен"
        fi
      fi
    else
      skip_msg "sing-box-extended не устанавливался установщиком или существовал до него — оставлен"
    fi
    for _p in $(printf '%s\n' $PANEL_REMOVE_AWG | sort -u); do
      [ -n "$_p" ] || continue
      wait_msg "удаление $_p"
      if [ "$PM" = opkg ]; then
        if opkg list-installed 2>/dev/null | grep -q "^$_p "; then
          if run_bounded "$NET_TIMEOUT" opkg remove "$_p" >/tmp/wt-remove.log 2>&1; then ok_msg "$_p удалён"; else fail_msg "$_p не удалён"; fi
        else
          skip_msg "$_p не установлен"
        fi
      else
        if apk info -e "$_p" >/dev/null 2>&1; then
          if run_bounded "$NET_TIMEOUT" apk del "$_p" >/tmp/wt-remove.log 2>&1; then ok_msg "$_p удалён"; else fail_msg "$_p не удалён"; fi
        else
          skip_msg "$_p не установлен"
        fi
      fi
    done
    if [ -z "$AWG_REMOVE_IFACES" ] && lsmod 2>/dev/null | grep -q '^amneziawg '; then
      wait_msg "выгрузка модуля amneziawg"
      if modprobe -r amneziawg >/dev/null 2>&1 || rmmod amneziawg >/dev/null 2>&1; then
        ok_msg "модуль amneziawg выгружен"
      else
        fail_msg "модуль amneziawg не выгружен"
      fi
    fi
  fi
  step "Очистка"
  wait_msg "удаление данных, профилей и журналов"
  rm -rf /etc/warp-transport /var/run/warp-transport /usr/share/warp-transport
  rm -f /var/log/warp-transport.log /var/log/warp-transport.log.* /var/log/warp-transport-availability.log /var/log/warp-transport-availability.log.*
  rm -f /tmp/wt-opkg-*.log /tmp/wt-apk-*.log /tmp/wt-singbox-*.log /tmp/wt-podkop-*.log /tmp/wt-install*.log /tmp/wt-preflight.log /tmp/wt-remove.log
  if [ ! -e /etc/warp-transport ]; then
    ok_msg "данные, профили и журналы удалены"
  else
    fail_msg "каталог /etc/warp-transport не удалён"
    die "не удалось удалить /etc/warp-transport"
  fi
  wait_msg "удаление правила firewall"
  remove_panel_firewall
  ok_msg "правила firewall очищены"
  rm -rf /tmp/luci-modulecache /tmp/luci-indexcache*
  [ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
  step "Готово"
  ok_msg "warp-transport удалён полностью"
  exit 0
fi

fetch() {
  url="$1"; out="$2"
  rm -f "$out"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 180 -o "$out" "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -t 3 -T 180 -O "$out" "$url"
  else
    return 1
  fi
}

TMP="$(mktemp -d /tmp/wt-install.XXXXXX 2>/dev/null || echo /tmp/wt-install-$$)"
mkdir -p "$TMP"
init_sideload_dirs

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

# Poll only this external procd service; bounded wait is failure detection.
wait_singbox_running() {
  _attempt=0
  while [ "$_attempt" -lt 20 ]; do
    singbox_process_running && return 0
    sleep 1
    _attempt=$((_attempt + 1))
  done
  singbox_process_running
}

restore_singbox_services() {
  [ "$SERVICES_PENDING" = 1 ] || return 0
  if [ "$PODKOP_WAS_RUNNING" = 1 ]; then
    if [ "$SB_CONFIG_OK" != 1 ]; then
      fail_msg "podkop не перезапущен: конфигурация sing-box не прошла проверку"
      return 1
    fi
    wait_msg "перезапуск podkop на обновлённом sing-box"
    if [ -x /etc/init.d/podkop ]; then
      /etc/init.d/podkop restart >/tmp/wt-podkop-restart.log 2>&1 || true
    else
      /usr/bin/podkop restart >/tmp/wt-podkop-restart.log 2>&1 || true
    fi
    if ! wait_singbox_running; then
      fail_msg "podkop не поднял sing-box после обновления"
      return 1
    fi
    ok_msg "podkop работает на обновлённом sing-box"
  elif [ "$SINGBOX_SERVICE_WAS_RUNNING" = 1 ]; then
    if [ -x /etc/init.d/sing-box ] && ! /etc/init.d/sing-box running >/dev/null 2>&1; then
      wait_msg "перезапуск службы sing-box"
      if ! /etc/init.d/sing-box start >/tmp/wt-singbox-restart.log 2>&1; then
        fail_msg "служба sing-box не перезапустилась"
        return 1
      fi
      ok_msg "служба sing-box перезапущена"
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

step "Окружение"
say "OpenWrt $REL, $ARCH, $TGT; пакетный менеджер $PM; версия $VERSION"

step "Подготовка менеджера пакетов"
attempt=1
while ! refresh_pm_lists; do
  [ "$attempt" -eq 3 ] && die "не удалось обновить списки пакетов"
  attempt=$((attempt + 1))
done

step "Базовые инструменты проверки"
install_packages curl ca-bundle

step "Проверка внешних зависимостей"
PREFLIGHT_URL="${WARP_TRANSPORT_PREFLIGHT_URL:-${RELEASE_URL}/preflight.conf}"
wait_msg "загрузка манифеста preflight.conf"
if fetch "$PREFLIGHT_URL" "$TMP/preflight.conf"; then
  ok_msg "манифест preflight.conf получен"
else
  fail_msg "манифест preflight.conf не получен"
  die "не удалось получить preflight.conf"
fi
preflight_dependencies "$TMP/preflight.conf"
awg_check_requirements

step "Системные зависимости"
install_packages ip-full firewall4 kmod-inet-diag kmod-tun kmod-nft-queue

step "AmneziaWG"
if [ -n "$AWG_INSTALL_FILES" ]; then
  AWG_READY=0
  attempt=1
  while [ "$attempt" -le 3 ]; do
    wait_msg "установка пакетов AmneziaWG (попытка $attempt/3)"
    if [ "$PM" = opkg ]; then
      if run_bounded "$NET_TIMEOUT" opkg install $AWG_INSTALL_FILES >>/tmp/wt-opkg-awg.log 2>&1; then
        AWG_READY=1
        break
      fi
      fail_msg "установка пакетов AmneziaWG: попытка $attempt/3 не удалась"
      refresh_pm_lists || true
    else
      if run_bounded "$NET_TIMEOUT" apk add --allow-untrusted $AWG_INSTALL_FILES >>/tmp/wt-apk-awg.log 2>&1; then
        AWG_READY=1
        break
      fi
      fail_msg "установка пакетов AmneziaWG: попытка $attempt/3 не удалась"
      refresh_pm_lists || true
    fi
    attempt=$((attempt + 1))
  done
  if [ "$AWG_READY" != 1 ]; then
    if [ "$PM" = opkg ]; then
      die "не удалось установить AmneziaWG: $(tail -5 /tmp/wt-opkg-awg.log | tr '\n' ' ')"
    else
      die "не удалось установить AmneziaWG: $(tail -5 /tmp/wt-apk-awg.log | tr '\n' ' ')"
    fi
  fi
  ok_msg "пакеты AmneziaWG установлены"
else
  ok_msg "используются установленные пакеты AmneziaWG"
fi
if [ -n "$AWG_NEW" ]; then
  mkdir -p /etc/warp-transport
  { [ -f /etc/warp-transport/installer-awg-packages ] && cat /etc/warp-transport/installer-awg-packages; printf '%s\n' $AWG_NEW; } | sort -u > /etc/warp-transport/installer-awg-packages
fi

if [ "$PM" = opkg ]; then
  AWG_DEPS="$(opkg info kmod-amneziawg 2>/dev/null | sed -n 's/^Depends: //p' | tr ' ' '\n' | tr -d ',' | grep '^kmod-' | sort -u | tr '\n' ' ')"
  [ -n "$AWG_DEPS" ] || die "не удалось определить зависимости kmod-amneziawg"
  wait_msg "проверка зависимостей kmod-amneziawg"
  install_packages $AWG_DEPS
else
  install_packages kmod-crypto-lib-curve25519
fi
if command -v modprobe >/dev/null 2>&1; then
  wait_msg "загрузка модуля amneziawg"
  if modprobe amneziawg >/dev/null 2>&1; then
    ok_msg "модуль amneziawg загружен"
  else
    fail_msg "модуль amneziawg не загрузился"
    die "модуль ядра amneziawg не загрузился; проверьте kmod-amneziawg под текущее ядро"
  fi
fi

step "sing-box-extended"
SB_URL="https://github.com/${SB_REPO}/releases/download/v${SB_VERSION}/sing-box-extended_${SB_VERSION}_openwrt_${ARCH}.${EXT}"
SB_EXT=""
UPGRADE_SINGBOX=0
SINGBOX_PREEXISTING=0
if [ -x /usr/bin/sing-box ]; then
  SINGBOX_PREEXISTING=1
  SB_VER="$(singbox_version)"
  if singbox_supported "$SB_VER"; then
    ok_msg "sing-box $SB_VER уже установлен"
  else
    fail_msg "установленный /usr/bin/sing-box ${SB_VER:-unknown} не поддерживается; нужен >= $SB_MIN"
    case "${WARP_TRANSPORT_UPGRADE_SINGBOX:-}" in
      1)
        UPGRADE_SINGBOX=1
        ok_msg "обновление sing-box разрешено WARP_TRANSPORT_UPGRADE_SINGBOX"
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
    wait_msg "сохранение настроек и init-скрипта sing-box"
  fi
  wait_msg "установка sing-box-extended"
  if [ "$PM" = "opkg" ]; then
    if [ "$UPGRADE_SINGBOX" = 1 ] && ! singbox_package_owns_binary; then
      if run_bounded "$NET_TIMEOUT" opkg install --force-overwrite "$SB_EXT" >"$SB_LOG" 2>&1; then
        SB_INSTALLED=1
      fi
    else
      if run_bounded "$NET_TIMEOUT" opkg install "$SB_EXT" >"$SB_LOG" 2>&1; then
        SB_INSTALLED=1
      fi
    fi
  else
    if run_bounded "$NET_TIMEOUT" apk add --allow-untrusted "$SB_EXT" >"$SB_LOG" 2>&1; then
      SB_INSTALLED=1
    fi
  fi
  if [ "$SB_INSTALLED" != 1 ] && [ "$PM" = "apk" ] && singbox_pkg_installed sing-box && grep -q 'world\[sing-box><' "$SB_LOG"; then
    wait_msg "apk: снятие закрепления sing-box и повтор установки"
    run_bounded "$NET_TIMEOUT" apk del sing-box >>"$SB_LOG" 2>&1 || true
    if run_bounded "$NET_TIMEOUT" apk add --allow-untrusted "$SB_EXT" >>"$SB_LOG" 2>&1; then
      SB_INSTALLED=1
    fi
  fi
  NEW_SB_VER="$(singbox_version)"
  if ! singbox_supported "$NEW_SB_VER"; then
    if [ "$UPGRADE_SINGBOX" = 1 ]; then
      restore_singbox_files
    fi
    fail_msg "sing-box-extended не установлен (текущая версия: ${NEW_SB_VER:-unknown})"
    die "не удалось обновить /usr/bin/sing-box до sing-box-extended $SB_VERSION (установлено: ${NEW_SB_VER:-unknown}); подробности: $SB_LOG"
  fi
  if [ "$UPGRADE_SINGBOX" = 1 ]; then
    restore_singbox_files
    if [ -f "$PODKOP_CONFIG_PATH" ]; then
      if ! /usr/bin/sing-box check -c "$PODKOP_CONFIG_PATH" >/tmp/wt-singbox-check.log 2>&1; then
        SB_CONFIG_OK=0
        fail_msg "конфигурация $PODKOP_CONFIG_PATH не прошла проверку новым sing-box"
      fi
    fi
    SERVICES_PENDING=1
  fi
  if [ "$SB_INSTALLED" = 1 ]; then
    if [ "$SINGBOX_PREEXISTING" = 0 ]; then
      mkdir -p /etc/warp-transport
      printf 'sing-box-extended\n' > /etc/warp-transport/installer-singbox-package
    fi
    ok_msg "sing-box-extended $NEW_SB_VER установлен"
  else
    fail_msg "$PM сообщил об ошибке, но версия /usr/bin/sing-box: $NEW_SB_VER"
  fi
fi

OUR_URL="${WARP_TRANSPORT_URL:-${RELEASE_URL}/warp-transport_${VERSION}_${ARCH}.${EXT}}"
SUMS_URL="${WARP_TRANSPORT_SUMS_URL:-${RELEASE_URL}/SHA256SUMS}"
step "Пакет warp-transport $VERSION"
if sideload_pick_warp "$TMP/warp-transport.${EXT}"; then
  ok_msg "пакет warp-transport взят из локальной подложки: $SIDELOAD_SOURCE"
else
  wait_msg "загрузка пакета warp-transport"
  if fetch "$OUR_URL" "$TMP/warp-transport.${EXT}"; then ok_msg "пакет warp-transport загружен"; else fail_msg "пакет warp-transport не загружен"; die "не удалось скачать пакет warp-transport: $OUR_URL"; fi
  wait_msg "загрузка SHA256SUMS"
  if fetch "$SUMS_URL" "$TMP/SHA256SUMS"; then ok_msg "SHA256SUMS загружен"; else fail_msg "SHA256SUMS не загружен"; die "не удалось скачать SHA256SUMS: $SUMS_URL"; fi
  EXPECTED="$(awk -v f="warp-transport_${VERSION}_${ARCH}.${EXT}" '$2==f {print $1; exit}' "$TMP/SHA256SUMS")"
  ACTUAL="$(sha256sum "$TMP/warp-transport.${EXT}" | awk '{print $1}')"
  [ -n "$EXPECTED" ] || die "в SHA256SUMS нет пакета warp-transport_${VERSION}_${ARCH}.${EXT}"
  if [ "$EXPECTED" = "$ACTUAL" ]; then ok_msg "SHA-256 warp-transport подтверждена"; else fail_msg "SHA-256 warp-transport не совпадает"; die "контрольная сумма warp-transport не совпадает"; fi
fi

if [ "$PM" = "opkg" ]; then
  wait_msg "установка пакета warp-transport"
  if run_bounded "$NET_TIMEOUT" opkg install "$TMP/warp-transport.ipk" >/tmp/wt-opkg-install.log 2>&1; then ok_msg "пакет warp-transport установлен"; else fail_msg "пакет warp-transport не установлен"; die "установка: $(tail -5 /tmp/wt-opkg-install.log | tr '\n' ' ')"; fi
else
  wait_msg "установка пакета warp-transport"
  if run_bounded "$NET_TIMEOUT" apk add --allow-untrusted "$TMP/warp-transport.apk" >/tmp/wt-apk-install.log 2>&1; then ok_msg "пакет warp-transport установлен"; else fail_msg "пакет warp-transport не установлен"; die "установка: $(tail -5 /tmp/wt-apk-install.log | tr '\n' ' ')"; fi
fi

if [ -s "$TMP/control-plane.conf" ]; then
  mkdir -p /etc/warp-transport
  cp "$TMP/control-plane.conf" /etc/warp-transport/control-plane.conf
  chmod 0644 /etc/warp-transport/control-plane.conf
fi

step "Запуск службы"
wait_msg "ожидание готовности WARP-профилей"
if ! curl -fsS --connect-timeout 2 --max-time 75 --retry 15 --retry-connrefused --retry-delay 1 \
    "http://127.0.0.1:${PANEL_PORT}/api/v1/provisioning/wait" >/dev/null 2>&1; then
  fail_msg "WARP-профили не готовы"
  die "WARP-профили не зарегистрированы; прямой официальный Cloudflare API недоступен с роутера, подробности в /var/log/warp-transport.log"
fi
ok_msg "WARP-профили готовы"
if /etc/init.d/warp-transport status >/dev/null 2>&1; then ok_msg "служба warp-transport запущена"; else fail_msg "служба warp-transport не запущена"; die "служба warp-transport не запустилась, смотрите /var/log/warp-transport.log"; fi

step "Проверка WARP"
wait_msg "ожидание handshake WARP"
_handshake=0
_attempt=0
while [ "$_attempt" -lt 45 ]; do
  _awg="$(command -v awg 2>/dev/null || command -v amneziawg 2>/dev/null || true)"
  if [ -n "$_awg" ]; then
    for _if in $("$_awg" show interfaces 2>/dev/null); do
      _hs_epoch="$("$_awg" show "$_if" latest-handshakes 2>/dev/null | awk 'NR==1 {print $NF}')"
      case "$_hs_epoch" in ''|*[!0-9]*) _hs_epoch=0 ;; esac
      _hs_age=$(( $(date +%s) - _hs_epoch ))
      if [ "$_hs_epoch" -gt 0 ] && [ "$_hs_age" -ge 0 ] && [ "$_hs_age" -le 180 ]; then
        _handshake=1
      fi
      [ "$_handshake" = 1 ] && break
    done
    [ "$_handshake" = 1 ] && break
  fi
  _attempt=$((_attempt + 1))
  sleep 1
done
if [ "$_handshake" = 1 ]; then
  ok_msg "WARP handshake установлен"
else
  fail_msg "WARP handshake не установлен"
  die "WARP не установил handshake; проверьте warp.json и параметры AmneziaWG, подробности в /var/log/warp-transport.log"
fi

step "Firewall"
wait_msg "проверка правила для порта ${PANEL_PORT}"
ensure_panel_firewall

if [ "$SERVICES_PENDING" = 1 ] && [ "$SERVICES_DONE" != 1 ]; then
  step "Восстановление служб sing-box/podkop"
  if restore_singbox_services; then
    SERVICES_DONE=1
  else
    SERVICES_DONE=1
    die "не удалось восстановить работу podkop/sing-box после обновления; смотрите логи в /tmp"
  fi
fi

step "Готово"
ok_msg "warp-transport $VERSION; LuCI → Services → WARP-транспорт; http://<роутер>:${PANEL_PORT}/"
