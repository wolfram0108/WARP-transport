#!/bin/sh
# Installs or removes warp-transport on OpenWrt 24.10 (opkg) or 25.12 (apk).
# Usage: sh install.sh [install|remove]
set -u
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy

GH_URL="${WARP_TRANSPORT_GITHUB_URL:-https://github.com}"
REPO="${WARP_TRANSPORT_REPO:-${GH_URL}/wolfram0108/WARP-transport}"
VERSION="1.4"
RELEASE_URL="${WARP_TRANSPORT_RELEASE_URL:-${REPO}/releases/download/v${VERSION}}"
MEOW_REPO="${WARP_TRANSPORT_MEOW_REPO:-mrFrok/meow-openwrt}"
MEOW_TAG="${WARP_TRANSPORT_MEOW_TAG:-owrt-v0.33.3-3}"
AWG_REPOS="${WARP_TRANSPORT_AWG_REPOS:-}"
AWG_TOOLS_MIN="${WARP_TRANSPORT_AWG_TOOLS_MIN:-}"
MODE="${1:-install}"
STATE="/etc/warp-transport-installer"
TMP=""
NET_TIMEOUT="${WARP_TRANSPORT_NET_TIMEOUT:-60}"

# Pinned meow-tiny artifacts from the fixed release owrt-v0.33.3-3.
MEOW_SHA_IPK_MIPSEL="2173983378637401ddff988e54f15c0124e1edef87d0079f2269b6ea1bb0f190"
MEOW_SHA_APK_MIPSEL="89888fbb7b737b1e0db03baee9436a62afc3ea0a647c2789ba94311c85bb2282"
MEOW_SHA_IPK_AARCH64="b4b3e8eeb957d2c8ddf4826e5679a82214dda6e313e6f6b434475fb34754b4bb"
MEOW_SHA_APK_AARCH64="3d9dc07c0b62b7bb779fd876b538d86c63a874f0cd336268f6f375d51d1178d7"

say() { echo "warp-transport: $*"; }
step() { printf '\n==> %s\n' "$*"; }
wait_msg() { printf '  [ .. ] %s\n' "$*"; }
ok_msg() { printf '  [ OK ] %s\n' "$*"; }
fail_msg() { printf '  [FAIL] %s\n' "$*"; }
skip_msg() { printf '  [SKIP] %s\n' "$*"; }
die() { fail_msg "$*"; exit 1; }

cleanup() {
  [ -n "$TMP" ] && [ -d "$TMP" ] && rm -rf "$TMP"
  rm -f /tmp/wt-opkg-update.log /tmp/wt-opkg-dep.log /tmp/wt-apk-update.log /tmp/wt-apk-dep.log
}
trap cleanup EXIT INT TERM

init_platform() {
  step "Платформа и пакетный менеджер"
  [ -f /etc/openwrt_release ] || die "поддерживается только OpenWrt"
  # shellcheck disable=SC1091
  . /etc/openwrt_release
  REL="${DISTRIB_RELEASE:-}"
  ARCH="${DISTRIB_ARCH:-}"
  TGT="$(printf '%s' "${DISTRIB_TARGET:-}" | tr '/' '_')"
  [ -n "$REL" ] && [ -n "$ARCH" ] && [ -n "$TGT" ] || die "не удалось определить REL/ARCH/TARGET из /etc/openwrt_release"
  case "$ARCH" in x86_64|mipsel_24kc|aarch64_cortex-a53) ;; *) die "архитектура $ARCH не поддерживается (только x86_64, mipsel_24kc, aarch64_cortex-a53)" ;; esac
  if command -v apk >/dev/null 2>&1; then PM=apk; EXT=apk; elif command -v opkg >/dev/null 2>&1; then PM=opkg; EXT=ipk; else die "не найден ни opkg, ни apk"; fi
  ok_msg "OpenWrt $REL / $ARCH / $TGT, менеджер $PM ($EXT)"
  case "$MODE" in install|remove) ;; *) die "использование: install.sh [install|remove]" ;; esac
  TMP="$(mktemp -d /tmp/wt-install.XXXXXX)" || die "не создать временный каталог"
}

pkg_installed() {
  if [ "$PM" = opkg ]; then opkg list-installed 2>/dev/null | grep -q "^$1 "; else apk info -e "$1" >/dev/null 2>&1; fi
}
pkg_update() {
  if [ "$PM" = opkg ]; then opkg update >/tmp/wt-opkg-update.log 2>&1; else apk update >/tmp/wt-apk-update.log 2>&1; fi
}
pkg_add() {
  if [ "$PM" = opkg ]; then opkg install "$@" >/tmp/wt-opkg-dep.log 2>&1; else apk add "$@" >/tmp/wt-apk-dep.log 2>&1; fi
}
pkg_add_file() {
  if [ "$PM" = opkg ]; then opkg install "$@" >/tmp/wt-opkg-dep.log 2>&1; else apk add --allow-untrusted "$@" >/tmp/wt-apk-dep.log 2>&1; fi
}
pkg_reinstall_file() {
  # Same-version packages must still replace the installed binary on reinstall.
  if [ "$PM" = opkg ]; then opkg install --force-reinstall "$@" >/tmp/wt-opkg-dep.log 2>&1; else apk add --allow-untrusted --force-reinstall "$@" >/tmp/wt-apk-dep.log 2>&1; fi
}
pkg_del() {
  if [ "$PM" = opkg ]; then opkg remove "$1" >/dev/null 2>&1; else apk del "$1" >/dev/null 2>&1; fi
}
fetch() {
  # fetch <url> <dest>
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --connect-timeout 15 --max-time "$NET_TIMEOUT" -o "$2" "$1" 2>/dev/null
  else
    wget -q -T "$NET_TIMEOUT" -O "$2" "$1" 2>/dev/null
  fi
}
sha_of() { sha256sum "$1" 2>/dev/null | awk '{print $1}'; }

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

awg_tools_version_ok() {
  _v="${1%%-*}"
  [ -n "${AWG_TOOLS_MIN:-}" ] && ver_ge "$_v" "$AWG_TOOLS_MIN"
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

pkg_field() {
  _file="$1"; _field="$2"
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

manifest_value() {
  awk -F'|' -v k="$2" '$1==k {print $2; exit}' "$1"
}

ensure_base_tools() {
  step "Базовые инструменты и preflight"
  for _t in awk sed grep tr cut sort head tail sha256sum tar gzip mktemp date df ps; do
    command -v "$_t" >/dev/null 2>&1 || die "не найден обязательный инструмент $_t"
  done
  if ! command -v curl >/dev/null 2>&1 || [ ! -f /etc/ssl/certs/ca-certificates.crt ]; then
    pkg_update >/dev/null 2>&1 || true
    pkg_add curl ca-bundle >/dev/null 2>&1 || pkg_add curl ca-bundle >/dev/null 2>&1 || true
    if ! command -v curl >/dev/null 2>&1 || [ ! -f /etc/ssl/certs/ca-certificates.crt ]; then
      die "не удалось установить curl/ca-bundle"
    fi
  fi
  command -v curl >/dev/null 2>&1 || die "curl недоступен после установки"
  ok_msg "базовые инструменты и curl доступны"
}

init_sideload() {
  SIDELOAD_DIRS=""
  if [ -n "${WARP_TRANSPORT_SIDELOAD_DIR:-}" ]; then
    [ -d "$WARP_TRANSPORT_SIDELOAD_DIR" ] && SIDELOAD_DIRS="$WARP_TRANSPORT_SIDELOAD_DIR"
    return 0
  fi
  for _d in "$(CDPATH= cd -- "$(dirname -- "$0")" 2>/dev/null && pwd)" "$PWD" "$PWD/packages"; do
    [ -n "$_d" ] && [ -d "$_d" ] || continue
    case "|$SIDELOAD_DIRS|" in *"|$_d|"*) ;; *) SIDELOAD_DIRS="${SIDELOAD_DIRS:+$SIDELOAD_DIRS|}$_d" ;; esac
  done
}

# sideload_find <glob> : prints first matching regular file from sideload dirs.
sideload_find() {
  oldIFS=$IFS; IFS='|'
  for _d in $SIDELOAD_DIRS; do
    IFS=$oldIFS
    for _f in "$_d"/$1; do [ -f "$_f" ] && { echo "$_f"; return 0; }; done
    IFS='|'
  done
  IFS=$oldIFS
  return 1
}

# verify_with_sums <file> <sums-file> <expected-name>
verify_with_sums() {
  _f="$1"; _sums="$2"; _name="${3:-$(basename "$1")}"
  [ -f "$_f" ] || return 1
  [ -f "$_sums" ] || return 2
  _want="$(tr -d '\r' < "$_sums" | awk -v n="$_name" '$2==n || $2=="*"n {print tolower($1); exit}')"
  [ -n "$_want" ] || return 3
  _got="$(sha_of "$_f")"
  [ "$_want" = "$_got" ] || return 4
  return 0
}

sideload_verified() {
  # sideload_verified <glob> : finds file and requires its SHA256SUMS entry.
  _f="$(sideload_find "$1")" || return 1
  _base="$(basename "$_f")"
  _dir="$(dirname "$_f")"
  _sums="$_dir/SHA256SUMS"
  if verify_with_sums "$_f" "$_sums" "$_base"; then
    ok_msg "SHA-256 $_base подтверждена по локальному SHA256SUMS" >&2
    echo "$_f"; return 0
  fi
  fail_msg "SHA-256 $_base отсутствует или не совпадает с $_sums" >&2
  return 1
}

preflight_check() {
  _manifest=""
  if _mf="$(sideload_find preflight.conf)"; then _manifest="$_mf"; ok_msg "preflight.conf взят из локальной подложки"; else
    _manifest="$TMP/preflight.conf"
    if fetch "${WARP_TRANSPORT_PREFLIGHT_URL:-${RELEASE_URL}/preflight.conf}" "$_manifest"; then ok_msg "preflight.conf получен из релиза"; else fail_msg "preflight.conf не получен"; die "не удалось получить preflight.conf"; fi
  fi
  _failed=0
  : > "$TMP/minver.conf"
  : > "$TMP/sources.conf"
  while IFS='|' read -r _type _name _targets _timeout _attempts _rest || [ -n "${_type:-}" ]; do
    case "$_type" in ''|\#*) continue ;; esac
    case "$_type" in
      https)
        [ -n "${_timeout:-}" ] || _timeout=10
        [ -n "${_attempts:-}" ] || _attempts=1
        _ok=0
        for _target in $_targets; do
          _try=1
          while [ "$_try" -le "$_attempts" ]; do
            _code="$(curl -sS --http1.1 --noproxy '*' --connect-timeout "$_timeout" --max-time "$_timeout" -o /dev/null -w '%{http_code}' "$_target" 2>/dev/null || true)"
            case "$_code" in ''|000) ;; *) _ok=1; break ;; esac
            _try=$((_try + 1))
          done
          [ "$_ok" = 1 ] && { ok_msg "preflight: $_name — $_target доступен (HTTP $_code)"; break; }
          fail_msg "preflight: $_name — $_target недоступен"
        done
        [ "$_ok" = 1 ] || { fail_msg "preflight: $_name — все адреса недоступны"; _failed=1; }
        ;;
      minver)
        printf '%s|%s\n' "$_name" "$_targets" >> "$TMP/minver.conf"
        ok_msg "preflight: $_name — минимальная версия $_targets"
        ;;
      source)
        printf '%s|%s\n' "$_name" "$_targets" >> "$TMP/sources.conf"
        ok_msg "preflight: источник $_name = $_targets"
        ;;
      *)
        fail_msg "preflight: $_name — неизвестный тип $_type"
        _failed=1
        ;;
    esac
  done < "$_manifest"
  [ "$_failed" = 0 ] || die "не все внешние зависимости доступны; установка остановлена"
  [ -n "$AWG_TOOLS_MIN" ] || AWG_TOOLS_MIN="$(manifest_value "$TMP/minver.conf" amneziawg-tools)"
  [ -n "$AWG_TOOLS_MIN" ] || die "в preflight.conf нет minver|amneziawg-tools (минимальная версия с поддержкой I1)"
  [ -n "$AWG_REPOS" ] || AWG_REPOS="$(manifest_value "$TMP/sources.conf" awg_repos)"
  [ -n "$AWG_REPOS" ] || die "в preflight.conf нет source|awg_repos"
}

record_pkg() { mkdir -p "$STATE"; touch "$STATE/packages"; grep -qx "$1" "$STATE/packages" || echo "$1" >> "$STATE/packages"; }
pkg_preinstalled() { [ -f "$1" ]; }

ensure_awg() {
  step "Зависимости AmneziaWG"
  _need=""
  for _p in kmod-amneziawg amneziawg-tools; do
    _iv=""
    if pkg_installed "$_p"; then
      if [ "$PM" = opkg ]; then
        _iv="$(opkg list-installed 2>/dev/null | awk -v n="$_p" '$1==n {print $3; exit}')"
      else
        _iv="$(apk info -e -v "$_p" 2>/dev/null | head -n1 | sed -n "s/^${_p}-//p")"
      fi
    fi
    if [ -n "$_iv" ] && awg_version_ok "$_p" "$_iv"; then
      ok_msg "$_p уже установлен: $_iv (совместим)"
    else
      [ -n "$_iv" ] && skip_msg "$_p $_iv не подходит (нужен kmod с поддержкой I1 и tools >= $AWG_TOOLS_MIN) — заменяем"
      _need="$_need $_p"
    fi
  done
  [ -n "$_need" ] || return 0
  _sums_asset="sha256sums_v${REL}_${ARCH}_${TGT}.txt"
  _files=""
  _found=""

  # Try a complete local pair first; validate metadata versions and optional SHA256SUMS.
  _local_ok=1
  for _p in kmod-amneziawg amneziawg-tools; do
    _f="$(sideload_find "${_p}*.${EXT}")" || _f=""
    if [ -z "$_f" ]; then _local_ok=0; break; fi
    _ver="$(pkg_field "$_f" Version)"
    _pkg="$(pkg_field "$_f" Package)"
    [ -n "$_pkg" ] || _pkg="$(pkg_field "$_f" name)"
    if [ "$_pkg" != "$_p" ] || [ -z "$_ver" ] || ! awg_version_ok "$_p" "$_ver"; then
      skip_msg "локальный $_f не подходит (package=$_pkg version=${_ver:-?})"
      _local_ok=0; break
    fi
    _lfdir="$(dirname "$_f")"; _lfbase="$(basename "$_f")"
    if [ -f "$_lfdir/SHA256SUMS" ]; then
      if verify_with_sums "$_f" "$_lfdir/SHA256SUMS" "$_lfbase"; then
        ok_msg "SHA-256 $_lfbase подтверждена по локальному SHA256SUMS"
      else
        skip_msg "локальный $_lfbase не прошёл SHA-256 — пробуем релиз"
        _local_ok=0; break
      fi
    fi
    _files="$_files $_f"
  done
  if [ "$_local_ok" = 1 ] && [ -n "$_files" ]; then
    _found="local sideload"
    ok_msg "AmneziaWG выбран из локальной подложки"
  else
    _files=""
  fi

  # Otherwise resolve assets dynamically for the current OpenWrt REL/ARCH/TGT.
  for _repo in $AWG_REPOS; do
    [ -z "$_found" ] || break
    _sums="$TMP/awg-sums-$(printf '%s' "$_repo" | tr '/' '_').txt"
    rm -f "$_sums"
    if ! fetch "${GH_URL}/${_repo}/releases/download/v${REL}/${_sums_asset}" "$_sums"; then
      skip_msg "в релизе ${_repo} нет ${_sums_asset} — источник пропущен"
      continue
    fi
    ok_msg "sha256sums релиза ${_repo} получен"
    _repo_files=""; _ok=1
    for _p in $_need; do
      _asset="${_p}_v${REL}_${ARCH}_${TGT}.${EXT}"
      _dest="$TMP/${_p}_${_repo##*/}.${EXT}"
      rm -f "$_dest"
      wait_msg "загрузка $_p из ${_repo}"
      if ! fetch "${GH_URL}/${_repo}/releases/download/v${REL}/$_asset" "$_dest"; then
        fail_msg "$_p не загружен из ${_repo}"; _ok=0; break
      fi
      ok_msg "$_p загружен из ${_repo}"
      if ! verify_with_sums "$_dest" "$_sums" "$_asset"; then
        fail_msg "SHA-256 $_asset не совпадает с sha256sums релиза ${_repo}"; _ok=0; break
      fi
      ok_msg "SHA-256 $_asset подтверждена"
      _ver="$(pkg_field "$_dest" Version)"
      if [ -z "$_ver" ] || ! awg_version_ok "$_p" "$_ver"; then
        fail_msg "$_p из ${_repo}: версия ${_ver:-не определена} не подходит (нужен kmod с поддержкой I1 и tools >= $AWG_TOOLS_MIN)"
        _ok=0; break
      fi
      ok_msg "$_p из ${_repo}: версия $_ver"
      _repo_files="$_repo_files $_dest"
    done
    if [ "$_ok" = 1 ]; then
      _files="$_repo_files"; _found="$_repo"
      ok_msg "AmneziaWG выбран из ${_repo}"
      break
    fi
    rm -f $_repo_files
    fail_msg "источник ${_repo} не подошёл, пробуем следующий"
  done
  [ -n "$_found" ] || die "нет совместимых kmod-amneziawg/amneziawg-tools с поддержкой I1 для OpenWrt ${REL}/${ARCH}/${TGT} (источники: $AWG_REPOS)"
  for _p in $_need; do record_pkg "$_p"; done
  # shellcheck disable=SC2086
  pkg_add_file $_files || die "не удалось установить AmneziaWG"
  pkg_installed kmod-amneziawg && pkg_installed amneziawg-tools || die "AmneziaWG не установился"
  ok_msg "AmneziaWG установлен (${_found})"
}

ensure_ip_full() {
  if pkg_installed ip-full; then skip_msg "ip-full уже установлен"; return 0; fi
  pkg_update >/dev/null 2>&1 || true
  record_pkg ip-full
  pkg_add ip-full || die "не удалось установить ip-full"
  ok_msg "ip-full установлен"
}

ensure_meow() {
  step "Ядро meow-tiny (закреплённый релиз ${MEOW_TAG})"
  if [ -x /usr/bin/meow ] && /usr/bin/meow -v 2>/dev/null | grep -q '0\.33\.3'; then
    skip_msg "/usr/bin/meow уже установлен (0.33.3)"
    return 0
  fi
  case "$ARCH" in
    x86_64)
      if _lf="$(sideload_verified 'meow-tiny-x86_64*')"; then
        cp -f "$_lf" /usr/bin/meow && chmod 0755 /usr/bin/meow || die "не удалось установить /usr/bin/meow"
        mkdir -p "$STATE"; touch "$STATE/meow-binary"
        /usr/bin/meow -v 2>/dev/null | grep -q '0\.33\.3' || die "бинарник meow не запускается"
        ok_msg "meow-tiny x86_64 установлен из подложки"
        return 0
      fi
      die "для x86_64 нет релизного пакета meow-tiny: нужна локальная подложка meow-tiny-x86_64* с SHA256SUMS"
      ;;
  esac
  if pkg_installed meow-tiny; then skip_msg "пакет meow-tiny уже установлен — не трогаем"; return 0; fi
  if [ "$PM" = opkg ]; then _asset="meow-tiny_0.33.3-3_${ARCH}.ipk"; _pin="$MEOW_SHA_IPK_AARCH64"; _pin="$MEOW_SHA_IPK_AARCH64"; [ "$ARCH" = mipsel_24kc ] && _pin="$MEOW_SHA_IPK_MIPSEL"; else _asset="meow-tiny-0.33.3-r3_${ARCH}.apk"; _pin="$MEOW_SHA_APK_AARCH64"; [ "$ARCH" = mipsel_24kc ] && _pin="$MEOW_SHA_APK_MIPSEL"; fi
  _dest="$TMP/$_asset"
  if _lf="$(sideload_find "$_asset")"; then cp -f "$_lf" "$_dest"; ok_msg "meow-tiny найден в подложке: $_lf"; else
    wait_msg "загрузка $_asset из ${MEOW_REPO} ${MEOW_TAG}"
    fetch "${GH_URL}/${MEOW_REPO}/releases/download/${MEOW_TAG}/${_asset}" "$_dest" || die "не удалось скачать $_asset из ${MEOW_REPO} ${MEOW_TAG}"
    ok_msg "$_asset загружен"
  fi
  _got="$(sha_of "$_dest")"
  if [ "$_got" != "$_pin" ]; then
    if _sf="$(sideload_find SHA256SUMS)" && verify_with_sums "$_dest" "$_sf" "$_asset"; then ok_msg "SHA-256 $_asset подтверждена по SHA256SUMS подложки"; else die "SHA-256 $_asset не совпадает с закреплённым значением релиза"; fi
  else ok_msg "SHA-256 $_asset совпадает с закреплённым релизом"; fi
  record_pkg meow-tiny
  pkg_add_file "$_dest" || die "не удалось установить meow-tiny"
  pkg_installed meow-tiny || die "meow-tiny не установился"
  /usr/bin/meow -v 2>/dev/null | grep -q '0\.33\.3' || die "meow-tiny не запускается после установки"
  ok_msg "meow-tiny $(/usr/bin/meow -v 2>/dev/null | head -n1) установлен"
}

install_warp_package() {
  step "Пакет warp-transport ${VERSION} (${ARCH}/${EXT})"
  _asset="warp-transport_${VERSION}_${ARCH}.${EXT}"
  _dest="$TMP/$_asset"
  if _lf="$(sideload_find "$_asset")"; then
    cp -f "$_lf" "$_dest"
    _sf="$(dirname "$_lf")/SHA256SUMS"
    if verify_with_sums "$_dest" "$_sf" "$_asset"; then ok_msg "SHA-256 $_asset подтверждена по локальному SHA256SUMS"; else die "SHA-256 $_asset не подтверждена локальным SHA256SUMS"; fi
    ok_msg "пакет взят из локальной подложки: $_lf"
  else
    wait_msg "загрузка $_asset"
    fetch "${WARP_TRANSPORT_URL:-${RELEASE_URL}/$_asset}" "$_dest" || die "не удалось скачать $_asset"
    _sums_url="${WARP_TRANSPORT_SUMS_URL:-${RELEASE_URL}/SHA256SUMS}"
    fetch "$_sums_url" "$TMP/SHA256SUMS" || die "не удалось скачать SHA256SUMS"
    verify_with_sums "$_dest" "$TMP/SHA256SUMS" "$_asset" || die "SHA-256 $_asset не совпадает с SHA256SUMS релиза"
    ok_msg "SHA-256 $_asset подтверждена по SHA256SUMS релиза"
  fi
  pkg_reinstall_file "$_dest" || die "не удалось установить/обновить warp-transport $_asset"
  pkg_installed warp-transport || die "пакет warp-transport не установился"
  ok_msg "warp-transport ${VERSION} установлен"
  _i=0
  while [ "$_i" -lt 10 ]; do
    /etc/init.d/warp-transport running >/dev/null 2>&1 && break
    sleep 1; _i=$((_i + 1))
  done
  if /etc/init.d/warp-transport running >/dev/null 2>&1; then ok_msg "служба warp-transport запущена"; else fail_msg "служба warp-transport не запущена (проверьте logread)"; fi
  _port="$(sed -n 's/.*"port"[[:space:]]*:[[:space:]]*\([0-9][0-9]*\).*/\1/p' /etc/warp-transport/ui.json 2>/dev/null | head -n1)"
  [ -n "$_port" ] || _port=8090
  say "готово; LuCI → Services → WARP-транспорт; панель: http://<роутер>:${_port}/"
}

# ---------------- remove ----------------
pkg_needed_by_others() {
  _p="$1"
  if [ "$PM" = opkg ]; then
    _out="$(opkg whatdepends "$_p" 2>/dev/null | sed -n '/depends on/,$p' | grep -v -E 'depends on|Root set|^[[:space:]]*$' | grep -v "^[[:space:]]*$_p " | head -n1)"
    [ -n "$_out" ]
  else
    [ -n "$(apk info -r "$_p" 2>/dev/null | sed 1d | grep -v -E '^[[:space:]]*$' | head -n1)" ]
  fi
}

remove_all() {
  step "Удаление warp-transport"
  _failed=0
  if [ -x /etc/init.d/warp-transport ]; then /etc/init.d/warp-transport stop >/dev/null 2>&1 || true; /etc/init.d/warp-transport disable >/dev/null 2>&1 || true; fi
  if pkg_installed warp-transport; then
    pkg_del warp-transport && ok_msg "пакет warp-transport удалён" || { fail_msg "не удалось удалить пакет warp-transport"; _failed=1; }
  else skip_msg "пакет warp-transport не установлен"; fi
  if [ -f "$STATE/meow-binary" ]; then
    rm -f /usr/bin/meow && ok_msg "установленный установщиком бинарник /usr/bin/meow удалён"
  fi
  if [ -f "$STATE/packages" ]; then
    awk '{a[NR]=$0} END {for (i=NR; i>0; i--) print a[i]}' "$STATE/packages" > "$TMP/remove-list"
    # Up to three passes: removing a dependent package can unblock a package
    # that was still needed on the previous pass (e.g. ip-full after tools).
    _pass=1
    while [ "$_pass" -le 3 ] && [ -s "$TMP/remove-list" ]; do
      : > "$TMP/next-list"
      while read -r _p; do
        [ -n "$_p" ] || continue
        case "$_p" in
          kmod-amneziawg|amneziawg-tools)
            if pkg_installed podkop || pkg_installed luci-proto-amneziawg; then skip_msg "$_p оставлен: используется podkop/AmneziaWG"; continue; fi ;;
        esac
        if ! pkg_installed "$_p"; then continue; fi
        if pkg_needed_by_others "$_p"; then echo "$_p" >> "$TMP/next-list"; continue; fi
        if pkg_del "$_p"; then ok_msg "$_p (установлен установщиком) удалён"; else echo "$_p" >> "$TMP/next-list"; fi
      done < "$TMP/remove-list"
      mv "$TMP/next-list" "$TMP/remove-list"
      [ -s "$TMP/remove-list" ] && sleep 1
      _pass=$((_pass + 1))
    done
    while read -r _p; do
      [ -n "$_p" ] || continue
      if ! pkg_installed "$_p"; then continue; fi
      if pkg_needed_by_others "$_p"; then skip_msg "$_p оставлен: нужен другим пакетам"; continue; fi
      fail_msg "не удалось удалить $_p"; touch "$TMP/remove-failed"
    done < "$TMP/remove-list"
  fi
  # shellcheck disable=SC2094
  [ -f "$TMP/remove-failed" ] && _failed=1
  rm -rf /etc/warp-transport /var/run/warp-transport
  if [ "$_failed" = 0 ]; then rm -rf "$STATE"; else fail_msg "часть пакетов установщика не удалена; запись о них сохранена в $STATE/packages"; fi
  rm -f /var/log/warp-transport.log /var/log/warp-transport-availability.log
  rm -rf /tmp/wt-install.* /tmp/warp-transport-install.* /tmp/wt-opkg-*.log /tmp/wt-apk-*.log
  rm -rf /tmp/luci-modulecache /tmp/luci-indexcache* /tmp/luci-indexcache.*
  [ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
  ok_msg "каталоги, журналы и временные файлы продукта удалены"
  return "$_failed"
}

main() {
  init_platform
  if [ "$MODE" = remove ]; then remove_all; return $?; fi
  init_sideload
  # Local sideload packages still resolve their kernel dependencies from the
  # package feeds, so refresh lists even when curl is already present.
  pkg_update >/dev/null 2>&1 || true
  ensure_base_tools
  preflight_check
  ensure_awg
  ensure_ip_full
  ensure_meow
  install_warp_package
}

main "$@"
