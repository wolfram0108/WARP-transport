#!/bin/sh
# Installs or updates warp-transport on OpenWrt 24.10 (opkg) or 25.12 (apk).
# Usage: wget -qO- https://raw.githubusercontent.com/wolfram0108/WARP-transport/master/install.sh | sh
# Remove: wget -qO- .../install.sh | sh -s -- remove
set -u
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy

GH_URL="${WARP_TRANSPORT_GITHUB_URL:-https://github.com}"
GH_API_URL="${WARP_TRANSPORT_GITHUB_API_URL:-https://api.github.com}"
REPO="${WARP_TRANSPORT_REPO:-${GH_URL}/wolfram0108/WARP-transport}"
VERSION="1.4"
RELEASE_URL="${WARP_TRANSPORT_RELEASE_URL:-${REPO}/releases/download/v${VERSION}}"
SB_REPO="${WARP_TRANSPORT_SINGBOX_REPO:-}"
if [ -n "${WARP_TRANSPORT_AWG_REPOS:-}" ]; then
  AWG_REPOS="$WARP_TRANSPORT_AWG_REPOS"
elif [ -n "${WARP_TRANSPORT_AWG_REPO:-}" ]; then
  AWG_REPOS="$WARP_TRANSPORT_AWG_REPO"
else
  AWG_REPOS=""
fi
AWG_TOOLS_MIN="${WARP_TRANSPORT_AWG_TOOLS_MIN:-}"
SB_VERSION="${WARP_TRANSPORT_SINGBOX_VERSION:-}"
SB_MIN_BASE="${WARP_TRANSPORT_SINGBOX_MIN_BASE:-}"
SB_MIN_EXT="${WARP_TRANSPORT_SINGBOX_MIN_EXT:-}"
SB_MIN=""
ALLOWED_ARCH=""
PANEL_PORT=""
NET_TIMEOUT="${WARP_TRANSPORT_NET_TIMEOUT:-120}"
MODE="${1:-install}"
WT_ETC="/etc/warp-transport"
WT_RUN="/var/run/warp-transport"
WT_LOG="/var/log/warp-transport.log"
WT_AVAIL_LOG="/var/log/warp-transport-availability.log"
WT_SHARE="/usr/share/warp-transport"
INSTALL_FAILED=0
INSTALL_DONE=0

say() { echo "warp-transport: $*"; }
die() { INSTALL_FAILED=1; echo "warp-transport: ОШИБКА: $*" >&2; exit 1; }
step() { printf '\n==> %s\n' "$*"; }
wait_msg() { printf '  [ .. ] %s\n' "$*"; }
ok_msg() { printf '  [ OK ] %s\n' "$*"; }
fail_msg() { printf '  [FAIL] %s\n' "$*"; }
skip_msg() { printf '  [SKIP] %s\n' "$*"; }

preflight_dependencies() {
  _manifest="$1"
  _failed=0
  : > "$TMP/control-plane.conf"
  : > "$TMP/minver.conf"
  : > "$TMP/sources.conf"
  while IFS='|' read -r dep_type dep_name dep_target dep_timeout dep_attempts dep_scope || [ -n "${dep_type:-}" ]; do
    case "$dep_type" in ''|'#'*) continue ;; esac
    case "$dep_type" in
      https)
        [ -n "$dep_attempts" ] || dep_attempts=1
        if [ "${dep_scope:-}" = "control-plane" ]; then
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
      minver)
        printf '%s|%s\n' "$dep_name" "$dep_target" >> "$TMP/minver.conf"
        ok_msg "preflight: $dep_name — минимальная версия $dep_target"
        ;;
      arch)
        ALLOWED_ARCH="$ALLOWED_ARCH $dep_name"
        ok_msg "preflight: архитектура $dep_name разрешена"
        ;;
      source)
        printf '%s|%s\n' "$dep_name" "$dep_target" >> "$TMP/sources.conf"
        ok_msg "preflight: источник $dep_name = $dep_target"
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

manifest_value() {
  awk -F'|' -v k="$2" '$1==k {print $2; exit}' "$1"
}

read_panel_port() {
  _p=""
  if [ -f ${WT_ETC}/ui.json ]; then
    _p="$(sed -n 's/.*"port"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' ${WT_ETC}/ui.json | head -n 1)"
  fi
  if [ -z "$_p" ] && [ -f ${WT_ETC}/config ]; then
    _p="$(sed -n 's/^PANEL_PORT=//p' ${WT_ETC}/config | head -n 1)"
  fi
  printf '%s' "$_p"
}

check_required_tools() {
  _missing=""
  for _tool in awk sed tr sort head tail sha256sum tar gzip mktemp df date ps modprobe lsmod rmmod; do
    if command -v "$_tool" >/dev/null 2>&1; then
      ok_msg "инструмент $_tool доступен"
    else
      fail_msg "инструмент $_tool не найден"
      _missing="$_missing $_tool"
    fi
  done
  if [ "$PM" = "apk" ]; then
    if apk adbdump --help 2>&1 | grep -qi 'usage.*adbdump'; then
      ok_msg "apk adbdump доступен"
    else
      fail_msg "apk adbdump не найден"
      _missing="$_missing adbdump"
    fi
  fi
  [ -n "$_missing" ] || return 0
  die "не найдены обязательные инструменты:$_missing"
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

pkg_installed() {
  if [ "$PM" = opkg ]; then
    opkg list-installed 2>/dev/null | grep -q "^$1 "
  else
    apk info -e "$1" >/dev/null 2>&1
  fi
}

pkg_add() {
  _log="$1"; shift
  if [ "$PM" = opkg ]; then
    run_bounded "$NET_TIMEOUT" opkg install "$@" >>"$_log" 2>&1
  else
    run_bounded "$NET_TIMEOUT" apk add "$@" >>"$_log" 2>&1
  fi
}

pkg_del() {
  if [ "$PM" = opkg ]; then
    run_bounded "$NET_TIMEOUT" opkg remove "$1" >/tmp/wt-remove.log 2>&1
  else
    run_bounded "$NET_TIMEOUT" apk del "$1" >/tmp/wt-remove.log 2>&1
  fi
}

pkg_install_file() {
  if [ "$PM" = opkg ]; then
    run_bounded "$NET_TIMEOUT" opkg install --force-reinstall "$1" >/tmp/wt-opkg-install.log 2>&1
  else
    _apk_reinstall=""
    if apk add --help 2>&1 | grep -q -- '--force-reinstall'; then _apk_reinstall="--force-reinstall"; fi
    run_bounded "$NET_TIMEOUT" apk add --allow-untrusted $_apk_reinstall "$1" >/tmp/wt-apk-install.log 2>&1
  fi
}

pkg_install_singbox() {
  _file="$1"; _log="$2"; _force="$3"
  if [ "$PM" = opkg ]; then
    if [ "$_force" = 1 ]; then
      run_bounded "$NET_TIMEOUT" opkg install --force-overwrite "$_file" >"$_log" 2>&1
    else
      run_bounded "$NET_TIMEOUT" opkg install "$_file" >"$_log" 2>&1
    fi
  else
    run_bounded "$NET_TIMEOUT" apk add --allow-untrusted "$_file" >"$_log" 2>&1
  fi
}

install_packages() {
  _missing=""
  for p in "$@"; do
    if pkg_installed "$p"; then
      ok_msg "$p уже установлен"
    else
      _missing="$_missing $p"
    fi
  done
  [ -n "$_missing" ] || return 0
  _log="/tmp/wt-${PM}-dep.log"
  for p in $_missing; do
    wait_msg "установка $p"
    attempt=1
    while [ "$attempt" -le 3 ]; do
      if pkg_add "$_log" "$p"; then ok_msg "$p установлен"; break; fi
      fail_msg "установка $p: попытка $attempt/3 не удалась"
      [ "$attempt" -eq 3 ] && die "не удалось установить $p: $(tail -3 "$_log" | tr '\n' ' ')"
      refresh_pm_lists || true
      attempt=$((attempt + 1))
    done
  done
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

github_page_digest() {
  local _pg_repo="$1" _pg_tag="$2" _pg_asset="$3" _pg_html _pg_url
  _pg_html="$TMP/gh-assets-$(printf '%s_%s' "$_pg_repo" "$_pg_tag" | tr '/.:' '___').html"
  if [ ! -s "$_pg_html" ]; then
    _pg_url="${GH_URL}/${_pg_repo}/releases/expanded_assets/${_pg_tag}"
    rm -f "$_pg_html"
    if command -v curl >/dev/null 2>&1; then
      curl -fsSL --connect-timeout 15 --max-time 30 -o "$_pg_html" "$_pg_url" 2>/dev/null || { rm -f "$_pg_html"; return 1; }
    elif command -v wget >/dev/null 2>&1; then
      wget -q -T 30 -O "$_pg_html" "$_pg_url" || { rm -f "$_pg_html"; return 1; }
    else
      return 1
    fi
  fi
  tr '\n' ' ' < "$_pg_html" | awk -v want="$_pg_asset" '{
    n = split($0, parts, "<li ")
    for (i = 1; i <= n; i++) {
      if (index(parts[i], "/" want "\"") > 0 && match(parts[i], /sha256:[0-9a-f]+/)) {
        print substr(parts[i], RSTART + 7, RLENGTH - 7)
        exit
      }
    }
  }'
}

# Uses the release page digest when the unauthenticated API is unavailable or rate-limited.
github_asset_digest() {
  local _gh_repo="$1" _gh_tag="$2" _gh_asset="$3" _digest
  _digest="$(curl -fsSL --connect-timeout 15 --max-time 30 \
    "${GH_API_URL}/repos/${_gh_repo}/releases/tags/${_gh_tag}" 2>/dev/null | tr -d ' \n\r\t' | awk -v want="$_gh_asset" '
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
  if [ -z "$_digest" ]; then
    _digest="$(github_page_digest "$_gh_repo" "$_gh_tag" "$_gh_asset")"
  fi
  printf '%s\n' "$_digest"
}

verify_github_asset() {
  local _repo="$1" _tag="$2" _asset="$3" _file="$4" _digest _actual
  _digest="$(github_asset_digest "$_repo" "$_tag" "$_asset")"
  [ -n "$_digest" ] || die "не получена контрольная сумма $_asset (ни GitHub API, ни страница релиза не ответили)"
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

# Resolves the current release tag of the sing-box-extended repository.
singbox_latest_version() {
  local _repo="$1" _json _tag
  _json="$TMP/gh-latest-$(printf '%s' "$_repo" | tr '/.:' '___').json"
  rm -f "$_json"
  _tag=""
  if command -v curl >/dev/null 2>&1; then
    if curl -fsSL --connect-timeout 15 --max-time 30 -o "$_json" "${GH_API_URL}/repos/${_repo}/releases/latest" 2>/dev/null; then
      _tag="$(tr -d ' \n\r\t' < "$_json" | sed -n 's/.*"tag_name":"\([^"]*\)".*/\1/p' | head -n 1)"
    fi
    if [ -z "$_tag" ]; then
      _tag="$(curl -fsSLI --connect-timeout 15 --max-time 30 -o /dev/null -w '%{url_effective}' "${GH_URL}/${_repo}/releases/latest" 2>/dev/null | sed 's#.*/tag/##')"
    fi
  elif command -v wget >/dev/null 2>&1; then
    if wget -q -T 30 -O "$_json" "${GH_API_URL}/repos/${_repo}/releases/latest"; then
      _tag="$(tr -d ' \n\r\t' < "$_json" | sed -n 's/.*"tag_name":"\([^"]*\)".*/\1/p' | head -n 1)"
    fi
  fi
  rm -f "$_json"
  [ -n "$_tag" ] || return 1
  printf '%s\n' "${_tag#v}"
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

find_local_manifest() {
  _oldifs=$IFS
  IFS='|'
  for _d in $SIDELOAD_DIRS; do
    IFS=$_oldifs
    if [ -f "$_d/preflight.conf" ]; then
      cp -f "$_d/preflight.conf" "$TMP/preflight.conf"
      PREFLIGHT_LOCAL="$_d/preflight.conf"
      IFS=$_oldifs
      return 0
    fi
  done
  IFS=$_oldifs
  return 1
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

sideload_pick() {
  _dest="$1"; _pattern="$2"; _validator="$3"
  _oldifs=$IFS
  IFS='|'
  for _d in $SIDELOAD_DIRS; do
    IFS=$_oldifs
    for _f in "$_d"/$_pattern; do
      [ -f "$_f" ] || continue
      "$_validator" "$_f" || continue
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

sideload_validate_awg() {
  _f="$1"
  _pkg="$(pkg_field "$_f" Package)"
  [ -n "$_pkg" ] || _pkg="$(pkg_field "$_f" name)"
  [ "$_pkg" = "$SIDELOAD_NAME" ] || return 1
  _ver="$(pkg_field "$_f" Version)"
  [ -n "$_ver" ] || return 1
  awg_version_ok "$SIDELOAD_NAME" "$_ver" || return 1
  _arch="$(pkg_field "$_f" Architecture)"
  [ -n "$_arch" ] || _arch="$(pkg_field "$_f" arch)"
  if [ -n "$_arch" ] && [ "$_arch" != "$ARCH" ] && [ "$_arch" != "all" ]; then return 1; fi
  if [ "$SIDELOAD_NAME" = "kmod-amneziawg" ] && [ "$PM" = "opkg" ]; then
    _deps="$(pkg_field "$_f" Depends)"
    _kv="$(pkg_installed_version kernel)"
    case "$_deps" in
      *"kernel (=$_kv)"*) ;;
      *) skip_msg "локальный $_f не подходит к ядру $_kv"; return 1 ;;
    esac
  fi
  SIDELOAD_VERSION="$_ver"
  return 0
}

sideload_validate_warp() {
  _f="$1"
  _ver="$(pkg_field "$_f" Version)"
  case "$_ver" in
    "$VERSION"|"$VERSION"-r*) ;;
    *) return 1 ;;
  esac
  _arch="$(pkg_field "$_f" Architecture)"
  [ -n "$_arch" ] || _arch="$(pkg_field "$_f" arch)"
  if [ -n "$_arch" ] && [ "$_arch" != "$ARCH" ] && [ "$_arch" != "all" ]; then return 1; fi
  return 0
}

sideload_validate_singbox() {
  _f="$1"
  _base="$(basename "$_f")"
  _ver="${_base#sing-box-extended_}"
  _ver="${_ver%_openwrt_${ARCH}.${EXT}}"
  if ! singbox_supported "$_ver"; then
    skip_msg "локальный $_base не поддерживается (нужен >= $SB_MIN)"
    return 1
  fi
  SB_VERSION="$_ver"
  return 0
}

awg_checksum_ok() {
  local _repo="$1" _asset="$2" _file="$3" _sums="$4" _want _actual _digest
  if [ -n "$_sums" ] && [ -f "$_sums" ]; then
    _want="$(awk -v f="$_asset" '$2==f {print $1; exit}' "$_sums")"
    if [ -n "$_want" ]; then
      _actual="$(sha256sum "$_file" | awk '{print $1}')"
      if [ "$_want" != "$_actual" ]; then
        fail_msg "SHA-256 $_asset не совпадает с sha256sums релиза ${_repo}"
        die "контрольная сумма $_asset не совпадает с sha256sums релиза ${_repo}"
      fi
      ok_msg "SHA-256 $_asset подтверждена по sha256sums релиза"
      return 0
    fi
  fi
  _digest="$(github_asset_digest "$_repo" "v${REL}" "$_asset")"
  if [ -z "$_digest" ]; then
    fail_msg "контрольная сумма $_asset недоступна: в релизе ${_repo} нет sha256sums, GitHub API не ответил"
    return 1
  fi
  _actual="$(sha256sum "$_file" | awk '{print $1}')"
  if [ "$_digest" != "$_actual" ]; then
    fail_msg "SHA-256 $_asset не совпадает с GitHub API"
    die "контрольная сумма $_asset не совпадает"
  fi
  ok_msg "SHA-256 $_asset подтверждена по GitHub API"
  return 0
}

awg_check_requirements() {
  step "Совместимость AmneziaWG"
  AWG_INSTALL_FILES=""
  AWG_NEW="kmod-amneziawg amneziawg-tools"
  local _need="" _p _iv _dest _repo _base _sums _sums_file _sums_asset _files _ok _asset _ver
  for _p in kmod-amneziawg amneziawg-tools; do
    _iv="$(pkg_installed_version "$_p")"
    if [ -n "$_iv" ] && awg_version_ok "$_p" "$_iv"; then
      ok_msg "$_p уже установлен: $_iv"
      continue
    fi
    _dest="$TMP/${_p}.${EXT}"
    SIDELOAD_NAME="$_p"
    SIDELOAD_VERSION=""
    if sideload_pick "$_dest" "${_p}*.${EXT}" sideload_validate_awg; then
      ok_msg "$_p из локальной подложки: $SIDELOAD_VERSION ($SIDELOAD_SOURCE)"
      AWG_INSTALL_FILES="$AWG_INSTALL_FILES $_dest"
      continue
    fi
    _need="$_need $_p"
  done
  [ -n "$_need" ] || return 0

  _sums_asset="sha256sums_v${REL}_${ARCH}_${TGT}.txt"
  for _repo in $AWG_REPOS; do
    _base="${GH_URL}/${_repo}/releases/download/v${REL}"
    _sums=""
    _sums_file="$TMP/awg-sums-$(printf '%s' "$_repo" | tr '/' '_').txt"
    if fetch "$_base/$_sums_asset" "$_sums_file" 2>/dev/null; then
      _sums="$_sums_file"
      ok_msg "sha256sums релиза ${_repo} получен"
    else
      rm -f "$_sums_file"
      skip_msg "в релизе ${_repo} нет ${_sums_asset} — проверка через GitHub API"
    fi
    _files=""
    _ok=1
    for _p in $_need; do
      _dest="$TMP/${_p}.${EXT}"
      _asset="${_p}_v${REL}_${ARCH}_${TGT}.${EXT}"
      wait_msg "загрузка $_p из ${_repo}"
      if ! fetch "$_base/$_asset" "$_dest"; then
        fail_msg "$_p не загружен из ${_repo}"
        _ok=0
        break
      fi
      ok_msg "$_p загружен из ${_repo}"
      wait_msg "проверка SHA-256 $_p"
      if ! awg_checksum_ok "$_repo" "$_asset" "$_dest" "$_sums"; then
        _ok=0
        break
      fi
      _ver="$(pkg_field "$_dest" Version)"
      if [ -z "$_ver" ] || ! awg_version_ok "$_p" "$_ver"; then
        fail_msg "$_p: версия ${_ver:-не определена} в ${_repo} не поддерживает I1"
        _ok=0
        break
      fi
      ok_msg "$_p из ${_repo}: версия $_ver"
      _files="$_files $_dest"
    done
    if [ "$_ok" = 1 ]; then
      AWG_INSTALL_FILES="$AWG_INSTALL_FILES $_files"
      AWG_SOURCE="$_repo"
      ok_msg "AmneziaWG взят из ${_repo}"
      return 0
    fi
    for _p in $_need; do rm -f "$TMP/${_p}.${EXT}"; done
    fail_msg "источник ${_repo} не подошёл, пробуем следующий"
  done
  fail_msg "для OpenWrt ${REL}/${ARCH}/${TGT} нет совместимых kmod-amneziawg и amneziawg-tools"
  die "ни один из источников (${AWG_REPOS}) не дал требуемую версию AmneziaWG для ${REL}/${ARCH}/${TGT}; установка остановлена до изменения системы"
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
  if sideload_pick "$TMP/sing-box-extended.${EXT}" "sing-box-extended_*_openwrt_${ARCH}.${EXT}" sideload_validate_singbox; then
    ok_msg "sing-box-extended из локальной подложки: $SIDELOAD_SOURCE (версия $SB_VERSION)"
    SB_EXT="$TMP/sing-box-extended.${EXT}"
    return 0
  fi
  if [ -z "$SB_VERSION" ]; then
    SB_VERSION="$(singbox_latest_version "$SB_REPO")" || die "не удалось определить актуальную версию sing-box-extended в ${SB_REPO}"
    ok_msg "актуальная версия sing-box-extended: $SB_VERSION"
  fi
  SB_URL="${GH_URL}/${SB_REPO}/releases/download/v${SB_VERSION}/sing-box-extended_${SB_VERSION}_openwrt_${ARCH}.${EXT}"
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
WT_ETC_PREEXISTED=0
[ -e ${WT_ETC} ] && WT_ETC_PREEXISTED=1

if [ "$MODE" = "remove" ]; then
  PANEL_REMOVE_SINGBOX=0
  [ -f ${WT_ETC}/installer-singbox-package ] && PANEL_REMOVE_SINGBOX=1
  PANEL_REMOVE_AWG=""
  AWG_WAS_INSTALLED=0
  if [ -f ${WT_ETC}/installer-awg-packages ]; then
    PANEL_REMOVE_AWG="$(cat ${WT_ETC}/installer-awg-packages)"
    AWG_WAS_INSTALLED=1
  fi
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
  if pkg_installed warp-transport; then
    if pkg_del warp-transport; then
      ok_msg "пакет warp-transport удалён"
    else
      fail_msg "пакет warp-transport не удалён"
      die "не удалось удалить пакет warp-transport"
    fi
  else
    skip_msg "пакет warp-transport не установлен"
  fi
  step "Зависимости"
  if [ "$PODKOP_PRESENT" = 1 ]; then
    skip_msg "sing-box-extended и AmneziaWG используются podkop — оставлены"
  else
    if [ "$PANEL_REMOVE_SINGBOX" = 1 ]; then
      wait_msg "удаление sing-box-extended"
      if pkg_installed sing-box-extended; then
        if pkg_del sing-box-extended; then ok_msg "sing-box-extended удалён"; else fail_msg "sing-box-extended не удалён"; fi
      else
        skip_msg "sing-box-extended не установлен"
      fi
    else
      skip_msg "sing-box-extended не устанавливался установщиком или существовал до него — оставлен"
    fi
    for _p in $(printf '%s\n' $PANEL_REMOVE_AWG | sort -u); do
      [ -n "$_p" ] || continue
      wait_msg "удаление $_p"
      if pkg_installed "$_p"; then
        if pkg_del "$_p"; then ok_msg "$_p удалён"; else fail_msg "$_p не удалён"; fi
      else
        skip_msg "$_p не установлен"
      fi
    done
    if [ "$AWG_WAS_INSTALLED" = 1 ] && [ -z "$AWG_REMOVE_IFACES" ] && lsmod 2>/dev/null | grep -q '^amneziawg '; then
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
  rm -rf ${WT_ETC} ${WT_RUN} ${WT_SHARE}
  rm -f ${WT_LOG} ${WT_LOG}.* ${WT_AVAIL_LOG} ${WT_AVAIL_LOG}.*
  rm -f /tmp/wt-opkg-*.log /tmp/wt-apk-*.log /tmp/wt-singbox-*.log /tmp/wt-podkop-*.log /tmp/wt-install*.log /tmp/wt-preflight.log /tmp/wt-remove.log
  if [ ! -e ${WT_ETC} ]; then
    ok_msg "данные, профили и журналы удалены"
  else
    fail_msg "каталог ${WT_ETC} не удалён"
    die "не удалось удалить ${WT_ETC}"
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

GH_DIRECT_BLOCKED=0

github_release_asset_id() {
  local _json="$1" _asset="$2"
  tr -d ' \n\r\t' < "$_json" | awk -v want="$_asset" '{
    key = "\"name\":\"" want "\""
    i = index($0, key)
    if (i == 0) next
    pre = substr($0, 1, i - 1)
    id = ""
    while (match(pre, /"id":[0-9]+/)) {
      id = substr(pre, RSTART + 5, RLENGTH - 5)
      pre = substr(pre, RSTART + RLENGTH)
    }
    if (id != "") print id
  }' | head -n 1
}

# Downloads a release asset through the GitHub API when github.com itself is unreachable.
fetch_github_api() {
  local _repo="$1" _tag="$2" _asset="$3" _out="$4" _json _id _api
  _json="$TMP/gh-release-$(printf '%s_%s' "$_repo" "$_tag" | tr '/.:' '___').json"
  if [ ! -s "$_json" ]; then
    rm -f "$_json"
    if command -v curl >/dev/null 2>&1; then
      curl -fsSL --connect-timeout 15 --max-time 30 -o "$_json" "${GH_API_URL}/repos/${_repo}/releases/tags/${_tag}" 2>/dev/null || { rm -f "$_json"; return 1; }
    elif command -v wget >/dev/null 2>&1; then
      wget -q -T 30 -O "$_json" "${GH_API_URL}/repos/${_repo}/releases/tags/${_tag}" || { rm -f "$_json"; return 1; }
    else
      return 1
    fi
  fi
  _id="$(github_release_asset_id "$_json" "$_asset")"
  [ -n "$_id" ] || return 1
  _api="${GH_API_URL}/repos/${_repo}/releases/assets/${_id}"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --connect-timeout 15 --max-time 180 -H "Accept: application/octet-stream" -o "$_out" "$_api"
  else
    wget -q -T 180 --header "Accept: application/octet-stream" -O "$_out" "$_api"
  fi
}

fetch() {
  local url="$1" out="$2" rest repo tag asset _drc _dcode
  rm -f "$out"
  rest=""
  repo=""; tag=""; asset=""
  case "$url" in
    "${GH_URL}"/*/releases/download/*/*)
      rest="${url#${GH_URL}/}"
      repo="${rest%%/releases/download/*}"
      rest="${rest#*/releases/download/}"
      tag="${rest%%/*}"
      asset="${rest#*/}"
      case "$asset" in */*) asset="" ;; esac
      ;;
  esac
  if [ -n "$rest" ] && [ -n "$repo" ] && [ -n "$tag" ] && [ -n "$asset" ]; then
    if [ "$GH_DIRECT_BLOCKED" != 1 ]; then
      _drc=0
      _dcode=""
      if command -v curl >/dev/null 2>&1; then
        _dcode="$(curl -sSL --connect-timeout 8 --max-time 180 -w '%{http_code}' -o "$out" "$url" 2>/dev/null)" || _drc=$?
        if [ "$_drc" = 0 ] && [ -s "$out" ] && [ "$_dcode" = 200 ]; then return 0; fi
        rm -f "$out"
        case "$_drc:$_dcode" in
          0:4??|0:5??) return 1 ;;
        esac
        GH_DIRECT_BLOCKED=1
      elif command -v wget >/dev/null 2>&1; then
        if wget -q -T 180 -O "$out" "$url" && [ -s "$out" ]; then return 0; fi
        rm -f "$out"
        GH_DIRECT_BLOCKED=1
      fi
    fi
    fetch_github_api "$repo" "$tag" "$asset" "$out" && return 0
    rm -f "$out"
    return 1
  fi
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 180 -o "$out" "$url" && return 0
  elif command -v wget >/dev/null 2>&1; then
    wget -q -t 3 -T 180 -O "$out" "$url" && return 0
  fi
  rm -f "$out"
  return 1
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
  if [ "$MODE" != "remove" ] && [ "${INSTALL_FAILED:-0}" = 1 ] && [ "${INSTALL_DONE:-0}" != 1 ] && [ "${WT_ETC_PREEXISTED:-0}" != 1 ]; then
    if [ -x /etc/init.d/warp-transport ]; then
      /etc/init.d/warp-transport stop >/dev/null 2>&1 || true
      /etc/init.d/warp-transport disable >/dev/null 2>&1 || true
    fi
    rm -rf ${WT_ETC} ${WT_RUN}
    rm -f ${WT_LOG} ${WT_LOG}.* ${WT_AVAIL_LOG} ${WT_AVAIL_LOG}.*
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
check_required_tools

step "Проверка внешних зависимостей"
PREFLIGHT_URL="${WARP_TRANSPORT_PREFLIGHT_URL:-${RELEASE_URL}/preflight.conf}"
if [ -n "${WARP_TRANSPORT_PREFLIGHT_URL:-}" ]; then
  wait_msg "загрузка манифеста preflight.conf"
  if fetch "$PREFLIGHT_URL" "$TMP/preflight.conf"; then
    ok_msg "манифест preflight.conf получен"
  else
    fail_msg "манифест preflight.conf не получен"
    die "не удалось получить preflight.conf"
  fi
elif find_local_manifest; then
  ok_msg "манифест preflight.conf из локальной подложки: $PREFLIGHT_LOCAL"
elif fetch "$PREFLIGHT_URL" "$TMP/preflight.conf"; then
  ok_msg "манифест preflight.conf получен"
else
  fail_msg "манифест preflight.conf не получен"
  die "не удалось получить preflight.conf"
fi
preflight_dependencies "$TMP/preflight.conf"
case " $ALLOWED_ARCH " in
  *" $ARCH "*) ;;
  *) die "для архитектуры $ARCH пакет warp-transport не собран" ;;
esac
[ -n "$AWG_TOOLS_MIN" ] || AWG_TOOLS_MIN="$(manifest_value "$TMP/minver.conf" amneziawg-tools)"
if [ -z "$SB_MIN_BASE" ]; then
  _sbmin="$(manifest_value "$TMP/minver.conf" sing-box-extended)"
  case "$_sbmin" in
    *-extended-*)
      SB_MIN_BASE="${_sbmin%%-extended-*}"
      SB_MIN_EXT="${_sbmin#*-extended-}"
      ;;
  esac
fi
[ -n "$AWG_TOOLS_MIN" ] || die "в манифесте preflight.conf нет минимальной версии amneziawg-tools (minver)"
[ -n "$SB_MIN_BASE" ] && [ -n "$SB_MIN_EXT" ] || die "в манифесте preflight.conf нет минимальной версии sing-box-extended (minver)"
SB_MIN="${SB_MIN_BASE}-extended-${SB_MIN_EXT}"
[ -n "$AWG_REPOS" ] || AWG_REPOS="$(manifest_value "$TMP/sources.conf" awg_repos)"
[ -n "$SB_REPO" ] || SB_REPO="$(manifest_value "$TMP/sources.conf" singbox_repo)"
[ -n "$AWG_REPOS" ] || die "в манифесте preflight.conf нет источника awg_repos (source)"
[ -n "$SB_REPO" ] || die "в манифесте preflight.conf нет источника singbox_repo (source)"
awg_check_requirements

step "Системные зависимости"
install_packages ip-full firewall4 kmod-inet-diag kmod-tun kmod-nft-queue
command -v ip >/dev/null 2>&1 || die "не найден ip (пакет ip-full)"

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
  mkdir -p ${WT_ETC}
  { [ -f ${WT_ETC}/installer-awg-packages ] && cat ${WT_ETC}/installer-awg-packages; printf '%s\n' $AWG_NEW; } | sort -u > ${WT_ETC}/installer-awg-packages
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
SB_URL=""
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
    if [ -z "$SB_VERSION" ]; then
      SB_VERSION="$(singbox_latest_version "$SB_REPO")" || die "не удалось определить актуальную версию sing-box-extended в ${SB_REPO}"
      ok_msg "актуальная версия sing-box-extended: $SB_VERSION"
    fi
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
  _sb_force=0
  if [ "$UPGRADE_SINGBOX" = 1 ] && ! singbox_package_owns_binary; then _sb_force=1; fi
  if pkg_install_singbox "$SB_EXT" "$SB_LOG" "$_sb_force"; then
    SB_INSTALLED=1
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
      mkdir -p ${WT_ETC}
      printf 'sing-box-extended\n' > ${WT_ETC}/installer-singbox-package
    fi
    ok_msg "sing-box-extended $NEW_SB_VER установлен"
  else
    fail_msg "$PM сообщил об ошибке, но версия /usr/bin/sing-box: $NEW_SB_VER"
  fi
fi

OUR_URL="${WARP_TRANSPORT_URL:-${RELEASE_URL}/warp-transport_${VERSION}_${ARCH}.${EXT}}"
SUMS_URL="${WARP_TRANSPORT_SUMS_URL:-${RELEASE_URL}/SHA256SUMS}"
step "Пакет warp-transport $VERSION"
if sideload_pick "$TMP/warp-transport.${EXT}" "warp-transport_${VERSION}_*.${EXT}" sideload_validate_warp; then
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

wait_msg "установка пакета warp-transport"
if pkg_install_file "$TMP/warp-transport.${EXT}"; then
  ok_msg "пакет warp-transport установлен"
else
  fail_msg "пакет warp-transport не установлен"
  die "установка: $(tail -5 /tmp/wt-${PM}-install.log | tr '\n' ' ')"
fi

if [ -s "$TMP/control-plane.conf" ]; then
  mkdir -p ${WT_ETC}
  cp "$TMP/control-plane.conf" ${WT_ETC}/control-plane.conf
  chmod 0644 ${WT_ETC}/control-plane.conf
fi
rm -f "${WT_ETC}/endpoints" "${WT_SHARE}/endpoints"

step "Запуск службы"
_attempt=0
while [ -z "$PANEL_PORT" ] && [ "$_attempt" -lt 10 ]; do
  PANEL_PORT="$(read_panel_port)"
  [ -n "$PANEL_PORT" ] && break
  sleep 1
  _attempt=$((_attempt + 1))
done
[ -n "$PANEL_PORT" ] || die "не удалось определить порт панели (PANEL_PORT) в ${WT_ETC}/ui.json"
wait_msg "ожидание готовности WARP-профилей"
_prov_ok=0
_prov_deadline=$(( $(date +%s) + 75 ))
while [ "$(date +%s)" -lt "$_prov_deadline" ]; do
  if curl -fsS --connect-timeout 2 --max-time 10 \
      "http://127.0.0.1:${PANEL_PORT}/api/v1/provisioning/wait" >/dev/null 2>&1; then
    _prov_ok=1
    break
  fi
  sleep 1
done
if [ "$_prov_ok" != 1 ]; then
  fail_msg "WARP-профили не готовы"
  die "WARP-профили не зарегистрированы; прямой официальный Cloudflare API недоступен с роутера, подробности в ${WT_LOG}"
fi
ok_msg "WARP-профили готовы"
if /etc/init.d/warp-transport status >/dev/null 2>&1; then ok_msg "служба warp-transport запущена"; else fail_msg "служба warp-transport не запущена"; die "служба warp-transport не запустилась, смотрите ${WT_LOG}"; fi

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
  die "WARP не установил handshake; проверьте warp.json и параметры AmneziaWG, подробности в ${WT_LOG}"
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
INSTALL_DONE=1
ok_msg "warp-transport $VERSION; LuCI → Services → WARP-транспорт; http://<роутер>:${PANEL_PORT}/"
