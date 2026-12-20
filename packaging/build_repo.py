#!/usr/bin/env python3
"""Builds the warp-transport .ipk and a local opkg feed."""
import argparse
import gzip
import hashlib
import io
import os
import shutil
import subprocess
import tarfile
import tempfile
import glob

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))

POSTINST = """#!/bin/sh
[ -n "${IPKG_INSTROOT:-}" ] && exit 0
/etc/init.d/warp-transport stop >/dev/null 2>&1 || true
i=0
while [ "$i" -lt 10 ]; do
    pid="$(cat /var/run/warp-transport/singbox.pid 2>/dev/null || true)"
    if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
        break
    fi
    sleep 1
    i=$((i + 1))
done
/etc/init.d/warp-transport enable
/etc/init.d/warp-transport start
rm -rf /tmp/luci-modulecache /tmp/luci-indexcache*
[ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
exit 0
"""

PRERM = """#!/bin/sh
[ -n "${IPKG_INSTROOT:-}" ] && exit 0
/etc/init.d/warp-transport stop >/dev/null 2>&1 || true
exit 0
"""

POSTRM = """#!/bin/sh
[ -n "${IPKG_INSTROOT:-}" ] && exit 0
/etc/init.d/warp-transport disable >/dev/null 2>&1 || true
rm -rf /tmp/luci-modulecache /tmp/luci-indexcache*
[ -x /etc/init.d/rpcd ] && /etc/init.d/rpcd reload >/dev/null 2>&1 || true
exit 0
"""

APK_PRERM = """#!/bin/sh
[ -n "${IPKG_INSTROOT:-}" ] && exit 0
/etc/init.d/warp-transport stop >/dev/null 2>&1 || true
/etc/init.d/warp-transport disable >/dev/null 2>&1 || true
exit 0
"""

APK_DESCRIPTION = "WARP-транспорт: WARP-каналы и VLESS-туннели до VDS с интерфейсом LuCI"
APK_DEPENDS = "amneziawg-tools ip-full kmod-amneziawg libc"


def tar_gz(files):
    buf = io.BytesIO()
    with gzip.GzipFile(filename="", mode="wb", fileobj=buf, mtime=0) as gz:
        with tarfile.open(fileobj=gz, mode="w", format=tarfile.GNU_FORMAT) as tf:
            dirs = set()
            for name, data, mode in files:
                parts = name.strip("./").split("/")[:-1]
                for i in range(1, len(parts) + 1):
                    dirs.add("/".join(parts[:i]))
            for d in sorted(dirs):
                info = tarfile.TarInfo("./" + d)
                info.type = tarfile.DIRTYPE
                info.mode = 0o755
                info.mtime = 0
                info.uid = info.gid = 0
                tf.addfile(info)
            for name, data, mode in files:
                info = tarfile.TarInfo("./" + name.strip("./"))
                info.size = len(data)
                info.mode = mode
                info.mtime = 0
                info.uid = info.gid = 0
                tf.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def read(path):
    with open(path, "rb") as f:
        return f.read()


def read_control(path):
    outer = tarfile.open(path, "r:gz")
    names = outer.getnames()
    ctrl_name = "./control.tar.gz" if "./control.tar.gz" in names else "control.tar.gz"
    ctrl = outer.extractfile(ctrl_name).read()
    ct = tarfile.open(fileobj=io.BytesIO(ctrl), mode="r:gz")
    name = "./control" if "./control" in ct.getnames() else "control"
    return ct.extractfile(name).read().decode("utf-8", "replace").strip()


def build_singbox_pkg(outdir, binary_path, version, arch):
    binary = read(binary_path)
    data_tgz = tar_gz([("usr/bin/sing-box", binary, 0o755)])
    control = f"""Package: sing-box-extended
Version: {version}
Depends: libc
Provides: sing-box
Conflicts: sing-box
Replaces: sing-box
Source: local
Section: net
Architecture: {arch}
Installed-Size: {max(1, len(binary) // 1024)}
Maintainer: wolfram0108
Description: sing-box-extended с поддержкой AmneziaWG для WARP-транспорта.
"""
    control_tgz = tar_gz([("control", control.encode("utf-8"), 0o644)])
    ipk = tar_gz([
        ("debian-binary", b"2.0\n", 0o644),
        ("control.tar.gz", control_tgz, 0o644),
        ("data.tar.gz", data_tgz, 0o644),
    ])
    filename = f"sing-box-extended_{version}_{arch}.ipk"
    with open(os.path.join(outdir, filename), "wb") as f:
        f.write(ipk)
    return filename


def write_index(outdir):
    entries = []
    for path in sorted(glob.glob(os.path.join(outdir, "*.ipk"))):
        control = read_control(path)
        data = read(path)
        entry = (
            control
            + f"\nFilename: {os.path.basename(path)}\n"
            + f"Size: {len(data)}\n"
            + f"SHA256sum: {hashlib.sha256(data).hexdigest()}\n"
        )
        entries.append(entry)
    packages = "\n".join(entries)
    with open(os.path.join(outdir, "Packages"), "w", encoding="utf-8", newline="\n") as f:
        f.write(packages)
    with gzip.GzipFile(os.path.join(outdir, "Packages.gz"), "wb", mtime=0) as gz:
        gz.write(packages.encode("utf-8"))


def warp_data_files(binary_path):
    binary = read(binary_path)
    return [
        ("usr/bin/warp-transportd", binary, 0o755),
        ("etc/init.d/warp-transport", read(os.path.join(ROOT, "router", "warp-transport.init")), 0o755),
        ("usr/share/warp-transport/endpoints", read(os.path.join(ROOT, "router", "endpoints")), 0o644),
        ("usr/share/luci/menu.d/luci-app-warp-transport.json", read(os.path.join(ROOT, "luci", "menu.json")), 0o644),
        ("usr/share/rpcd/acl.d/luci-app-warp-transport.json", read(os.path.join(ROOT, "luci", "acl.json")), 0o644),
        ("www/luci-static/resources/view/warp-transport/main.js", read(os.path.join(ROOT, "luci", "main.js")), 0o644),
    ]


def build_apk(outdir, data_files, version, arch, apk_tool):
    root = tempfile.mkdtemp(prefix="wt-apk-files-")
    os.chmod(root, 0o755)
    scripts = tempfile.mkdtemp(prefix="wt-apk-scripts-")
    try:
        for name, data, mode in data_files:
            path = os.path.join(root, name)
            os.makedirs(os.path.dirname(path), mode=0o755, exist_ok=True)
            with open(path, "wb") as f:
                f.write(data)
            os.chmod(path, mode)
        postinst = os.path.join(scripts, "post-install")
        prerm = os.path.join(scripts, "pre-deinstall")
        with open(postinst, "w", encoding="utf-8", newline="\n") as f:
            f.write(POSTINST)
        with open(prerm, "w", encoding="utf-8", newline="\n") as f:
            f.write(APK_PRERM)
        os.chmod(postinst, 0o755)
        os.chmod(prerm, 0o755)
        filename = f"warp-transport_{version}_{arch}.apk"
        output = os.path.join(outdir, filename)
        cmd = [
            apk_tool, "mkpkg",
            "--info", "name:warp-transport",
            "--info", f"version:{version}-r1",
            "--info", f"description:{APK_DESCRIPTION}",
            "--info", f"arch:{arch}",
            "--info", "license:MIT",
            "--info", "origin:local",
            "--info", "url:https://github.com/wolfram0108/WARP-transport",
            "--info", "maintainer:wolfram0108",
            "--info", f"depends:{APK_DEPENDS}",
            "--script", f"post-install:{postinst}",
            "--script", f"pre-deinstall:{prerm}",
            "--script", f"post-upgrade:{postinst}",
            "--files", root,
            "--output", output,
        ]
        subprocess.run(cmd, check=True)
        return filename
    finally:
        shutil.rmtree(root, ignore_errors=True)
        shutil.rmtree(scripts, ignore_errors=True)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--binary", required=True)
    ap.add_argument("--version", default="0.2.0")
    ap.add_argument("--arch", default="mipsel_24kc")
    ap.add_argument("--format", choices=("ipk", "apk"), default="ipk")
    ap.add_argument("--out", default=None)
    ap.add_argument("--sing-box-binary", default=os.path.join(ROOT, "build", "sing-box-mipsel"))
    ap.add_argument("--sing-box-version", default="1.13.18-extended-2.6.5")
    ap.add_argument("--apk-tool", default="apk")
    args = ap.parse_args()
    if args.out is None:
        subdir = "opkg" if args.format == "ipk" else "apk"
        args.out = os.path.join(ROOT, "dist", subdir, args.arch)
    os.makedirs(args.out, exist_ok=True)
    data_files = warp_data_files(args.binary)
    if args.format == "apk":
        for stale in glob.glob(os.path.join(args.out, "warp-transport_*.apk")):
            os.remove(stale)
        filename = build_apk(args.out, data_files, args.version, args.arch, args.apk_tool)
        print(os.path.join(args.out, filename))
        return
    for stale in glob.glob(os.path.join(args.out, "warp-transport_*.ipk")):
        os.remove(stale)
    if os.path.isfile(args.sing_box_binary):
        build_singbox_pkg(args.out, args.sing_box_binary, args.sing_box_version, args.arch)
    installed_size = max(1, sum(len(x[1]) for x in data_files) // 1024)
    control = f"""Package: warp-transport
Version: {args.version}
Depends: libc, ip-full, kmod-amneziawg, amneziawg-tools
Source: local
Section: net
Architecture: {args.arch}
Installed-Size: {installed_size}
Maintainer: wolfram0108
Description: WARP-транспорт: WARP-каналы и VLESS-туннели до VDS с интерфейсом LuCI.
 Основной и резервный WARP-каналы с автопоиском резерва, приоритетный список
 VLESS-ссылок и параметр локального SOCKS5-прокси для клиентов.
"""
    data_tgz = tar_gz(data_files)
    control_tgz = tar_gz([
        ("control", control.encode("utf-8"), 0o644),
        ("postinst", POSTINST.encode("utf-8"), 0o755),
        ("prerm", PRERM.encode("utf-8"), 0o755),
        ("postrm", POSTRM.encode("utf-8"), 0o755),
    ])
    ipk = tar_gz([
        ("debian-binary", b"2.0\n", 0o644),
        ("control.tar.gz", control_tgz, 0o644),
        ("data.tar.gz", data_tgz, 0o644),
    ])
    filename = f"warp-transport_{args.version}_{args.arch}.ipk"
    with open(os.path.join(args.out, filename), "wb") as f:
        f.write(ipk)
    write_index(args.out)
    print(os.path.join(args.out, filename))


if __name__ == "__main__":
    main()
