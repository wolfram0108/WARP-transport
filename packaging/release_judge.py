#!/usr/bin/env python3
"""Checks that a warp-transport tag is ready to publish."""
import argparse
import datetime
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

try:
    import yaml
except ImportError:
    yaml = None

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))


def run(args, env=None):
    full_env = os.environ.copy()
    if env:
        full_env.update(env)
    done = subprocess.run(args, cwd=ROOT, env=full_env, capture_output=True, text=True)
    return done.returncode, (done.stdout or "") + (done.stderr or "")


def read(path):
    with open(os.path.join(ROOT, path), encoding="utf-8") as f:
        return f.read()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--tag", required=True)
    ap.add_argument("--sha", default="")
    ap.add_argument("--out", default="")
    ap.add_argument("--apk-tool", default=os.environ.get("APK_TOOL", ""))
    ap.add_argument("--ci", action="store_true", help="require a green GitHub Actions run for the commit")
    args = ap.parse_args()

    blockers = []
    if not re.fullmatch(r"v\d+(?:\.\d+)+", args.tag):
        blockers.append("tag must have the form vX.Y or vX.Y.Z")
    version = args.tag[1:]

    code, head = run(["git", "rev-parse", "HEAD"])
    head = head.strip()
    if code != 0:
        blockers.append("cannot resolve HEAD")
    if args.sha and head and args.sha != head:
        blockers.append("requested sha does not match HEAD")
    sha = head

    code, status = run(["git", "status", "--porcelain"])
    if code != 0 or status.strip():
        blockers.append("working tree is not clean")

    code, tag_sha = run(["git", "rev-parse", "-q", "--verify", "refs/tags/" + args.tag])
    tag_sha = tag_sha.strip()
    if code != 0:
        blockers.append("local tag " + args.tag + " is missing")
    elif tag_sha != sha:
        blockers.append("local tag does not point to the release commit")

    install = read("install.sh")
    found = re.search(r'^VERSION="([^"]+)"$', install, re.M)
    if not found or found.group(1) != version:
        blockers.append("install.sh VERSION does not match the tag")
    if "releases/download/v${VERSION}" not in install:
        blockers.append("install.sh does not use the GitHub release URL")
    if "SHA256SUMS" not in install or "sha256sum" not in install:
        blockers.append("install.sh does not verify package checksums")
    if 'while [ "$_try" -le "$_attempts" ]' not in install:
        blockers.append("install.sh does not retry failed probes according to manifest attempts")

    code, tracked_dist = run(["git", "ls-files", "dist"])
    if tracked_dist.strip():
        blockers.append("prebuilt dist files are tracked in git")

    workflow = read(".github/workflows/release.yml")
    for needle in ('tags: ["v*"]', "SHA256SUMS", "gh release create", "gh release upload", "--format apk"):
        if needle not in workflow:
            blockers.append("release workflow is missing: " + needle)

    manifest_path = "internal/settings/preflight.conf"
    if "cp internal/settings/preflight.conf release-assets/preflight.conf" not in workflow:
        blockers.append("release workflow does not publish preflight.conf from " + manifest_path)
    try:
        manifest = read(manifest_path)
    except OSError as exc:
        manifest = ""
        blockers.append("cannot read " + manifest_path + ": " + str(exc))
    if manifest:
        entries = [
            line.strip()
            for line in manifest.splitlines()
            if line.strip() and not line.lstrip().startswith("#")
        ]
        if not entries:
            blockers.append("preflight manifest is empty")
        elif any(
            len(line.split("|")) < 3 or line.split("|", 1)[0] not in ("https", "minver", "source")
            for line in entries
        ):
            blockers.append("preflight manifest has malformed entries")

    code, _ = run([sys.executable, "-m", "py_compile", "packaging/build_repo.py", "packaging/release_judge.py"])
    if code != 0:
        blockers.append("packaging scripts do not compile")

    if os.name != "nt":
        code, _ = run(["sh", "-n", "install.sh"])
        if code != 0:
            blockers.append("install.sh has a shell syntax error")

    tmp = tempfile.mkdtemp(prefix="wt-release-judge-")
    try:
        targets = []
        if yaml is None:
            blockers.append("PyYAML is required to read build targets from .github/workflows/release.yml")
        else:
            try:
                workflow_doc = yaml.safe_load(workflow)
                matrix = workflow_doc["jobs"]["build"]["strategy"]["matrix"]["include"]
                for item in matrix:
                    extra = {"GOARCH": item["goarch"]}
                    if item.get("gomips"):
                        extra["GOMIPS"] = item["gomips"]
                    targets.append((item["arch"], extra))
            except (KeyError, TypeError, ValueError) as exc:
                blockers.append("cannot read build matrix from .github/workflows/release.yml: " + str(exc))
        if not targets and not blockers:
            blockers.append("build matrix declares no architectures in .github/workflows/release.yml")
        built = {}
        for arch, extra in targets:
            binary = os.path.join(tmp, "warp-transportd-" + arch)
            env = {"CGO_ENABLED": "0", "GOOS": "linux"}
            env.update(extra)
            code, out = run([
                "go", "build", "-trimpath",
                "-ldflags", "-s -w -X main.version=" + version,
                "-o", binary, "./cmd/warp-transportd",
            ], env=env)
            if code != 0:
                blockers.append("go build failed for " + arch + ": " + out.strip()[-300:])
                continue
            built[arch] = binary
            outdir = os.path.join(tmp, "ipk-" + arch)
            code, out = run([
                sys.executable, "packaging/build_repo.py",
                "--binary", binary,
                "--version", version,
                "--arch", arch,
                "--out", outdir,
            ])
            ipk = os.path.join(outdir, "warp-transport_%s_%s.ipk" % (version, arch))
            if code != 0 or not os.path.isfile(ipk) or os.path.getsize(ipk) == 0:
                blockers.append("ipk build failed for " + arch)

        apk_tool = args.apk_tool or shutil.which("apk")
        if apk_tool:
            for arch, _ in targets:
                binary = built.get(arch)
                if not binary:
                    continue
                outdir = os.path.join(tmp, "apk-" + arch)
                code, out = run([
                    sys.executable, "packaging/build_repo.py",
                    "--binary", binary,
                    "--version", version,
                    "--arch", arch,
                    "--format", "apk",
                    "--apk-tool", apk_tool,
                    "--out", outdir,
                ])
                apk = os.path.join(outdir, "warp-transport_%s_%s.apk" % (version, arch))
                if code != 0 or not os.path.isfile(apk) or os.path.getsize(apk) == 0:
                    blockers.append("apk build failed for " + arch)
        else:
            print("note: apk tool not found locally; apk build is checked by GitHub Actions")
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    if args.ci and sha:
        if not shutil.which("gh"):
            blockers.append("gh CLI not found for --ci check")
        else:
            repo = "wolfram0108/WARP-transport"
            try:
                repo = json.loads(read("release-judge.json")).get("repos", [repo])[0]
            except (ValueError, IndexError):
                pass
            code, out = run([
                "gh", "run", "list",
                "--repo", repo,
                "--commit", sha,
                "--limit", "10",
                "--json", "databaseId,workflowName,status,conclusion,headSha,event",
            ])
            try:
                runs = json.loads(out) if code == 0 else []
            except ValueError:
                runs = []
            if not any(
                r.get("workflowName") == "Build packages"
                and r.get("headSha") == sha
                and r.get("status") == "completed"
                and r.get("conclusion") == "success"
                for r in runs
            ):
                blockers.append("no green GitHub Actions run found for the release commit")

    at = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z")
    verdict = "PASS" if not blockers else "FAIL"
    stamp = {"verdict": verdict, "sha": sha, "tag": args.tag, "at": at, "blockers": blockers}
    out_path = args.out or os.path.join(ROOT, "release-verdicts", args.tag + ".json")
    os.makedirs(os.path.dirname(os.path.abspath(out_path)), exist_ok=True)
    with open(out_path, "w", encoding="utf-8", newline="\n") as f:
        json.dump(stamp, f, ensure_ascii=False, indent=2)
        f.write("\n")
    print(verdict, args.tag, sha, "blockers=" + str(len(blockers)))
    for item in blockers:
        print(" - " + item)
    return 0 if verdict == "PASS" else 1


if __name__ == "__main__":
    sys.exit(main())
