"""Apply one verified Manager release. Run from a dedicated root-owned instance directory."""
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

active = Path("active.json")
journal = Path("update.json")
binary = Path("bin/bridge")
staged = Path("bin/candidate")
previous = Path("bin/previous")
unit = "console-bridge.service"


def require(condition):
    if not condition:
        raise ValueError("update validation failed")


def run(*args, env=None):
    return subprocess.check_output(args, env=env, timeout=300, stderr=subprocess.DEVNULL)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def sync(directory):
    fd = os.open(directory, os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def replace(path, data, mode=0o600):
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as f:
        os.fchmod(f.fileno(), mode)
        f.write(data)
        f.flush()
        os.fsync(f.fileno())
    os.replace(f.name, path)
    sync(path.parent)


def save(path, data):
    replace(path, json.dumps(data).encode())


def read(path):
    return json.loads(path.read_bytes()) if path.exists() else None


def version(v):
    require(re.fullmatch(r"v\d+\.\d+\.\d+", v))
    return tuple(map(int, v[1:].split(".")))


def pinned(meta, repo):
    require(re.fullmatch("ghcr.io/" + re.escape(repo.lower()) + r"@sha256:[a-f0-9]{64}", meta["image"]))
    require(re.fullmatch(r"[a-f0-9]{40}", meta["revision"]))
    require(re.fullmatch(r"sha256:[a-f0-9]{64}", meta["config"]))
    require(re.fullmatch(r"[a-f0-9]{64}", meta["bridge"]))
    version(meta["version"])


def check_repository(info, repo, repo_id, allow_public=False):
    require(type(allow_public) is bool)
    require(type(repo_id) is int and type(info["id"]) is int and info["id"] == repo_id
            and info["full_name"] == repo)
    require(info["private"] is True or (allow_public and info["private"] is False))


def release(repo, repo_id, allow_public=False):
    root = "repos/" + repo
    info = json.loads(run("gh", "api", root))
    check_repository(info, repo, repo_id, allow_public)
    rel = json.loads(run("gh", "api", root + "/releases/latest"))
    require(not rel["draft"] and not rel["prerelease"])
    version(rel["tag_name"])

    def asset(name):
        item, = [a for a in rel["assets"] if a["name"] == name]
        require(0 < item["size"] < 40000000)
        data = run("gh", "api", root + "/releases/assets/" + str(int(item["id"])),
                   "-H", "Accept: application/octet-stream")
        require("sha256:" + sha(data) == item["digest"])
        return data

    meta = json.loads(asset("release.json"))
    pinned(meta, repo)
    require(meta["version"] == rel["tag_name"])
    rev = json.loads(run("gh", "api", root + "/commits/" + meta["version"]))["sha"]
    require(rev == meta["revision"])
    relation = json.loads(run("gh", "api", root + "/compare/" + rev + "...master"))
    require(relation["status"] in ("identical", "ahead"))
    return meta, asset


def check_image(meta, repo):
    image = meta["image"]
    raw = run("docker", "buildx", "imagetools", "inspect", "--raw", image)
    require("sha256:" + sha(raw) == image.split("@")[1])
    require(json.loads(raw)["config"]["digest"] == meta["config"])
    run("docker", "pull", image)
    obj, = json.loads(run("docker", "image", "inspect", image))
    require(image in obj["RepoDigests"] and obj["Id"] in (meta["config"], image.split("@")[1]))
    require(obj["Architecture"] == "amd64" and obj["Os"] == "linux")
    labels = obj["Config"]["Labels"]
    require(labels["org.opencontainers.image.source"] == "https://github.com/" + repo)
    for name in ("revision", "version"):
        require(labels["org.opencontainers.image." + name] == meta[name])


def compose(meta, *args):
    env = dict(os.environ, PANEL_IMAGE=meta["image"])
    run("docker", "compose", "-f", "compose.yaml", *args, env=env)


def start(meta):
    require(sha(binary.read_bytes()) == meta["bridge"])
    run("systemctl", "restart", unit)
    compose(meta, "up", "-d", "--pull", "never", "--wait", "--wait-timeout", "100")
    run("systemctl", "is-active", unit)
    compose(meta, "exec", "-T", "panel", "/panel", "/settings.json", "health")


def discard(meta):
    if not meta:
        return
    ref = meta["image"]
    if ref in run("docker", "image", "ls", "--digests", "--format",
                  "{{.Repository}}@{{.Digest}}").decode().splitlines():
        run("docker", "image", "rm", ref)


def recover(repo):
    tx = read(journal)
    if not tx:
        return
    old, candidate = tx["old"], tx["next"]
    pinned(candidate, repo)
    if old:
        pinned(old, repo)
    state = read(active)
    if state == candidate:
        discard(old)
    else:
        require(state == old)
        if tx["phase"] == "switch":
            if old:
                require(sha(previous.read_bytes()) == old["bridge"])
                replace(binary, previous.read_bytes(), 0o700)
                start(old)
            else:
                compose(candidate, "down")
                run("systemctl", "stop", unit)
                binary.unlink(missing_ok=True)
        discard(candidate)
    staged.unlink(missing_ok=True)
    previous.unlink(missing_ok=True)
    sync("bin")
    journal.unlink()
    sync(".")


def main():
    os.umask(0o077)
    require(os.getuid() == 0 and Path.cwd().stat().st_uid == 0 and not Path.cwd().stat().st_mode & 0o077)
    cfg = read(Path("updater.json"))
    repo = cfg["Repository"]
    require(re.fullmatch(r"[A-Za-z0-9-]+/[A-Za-z0-9._-]+", repo))
    lock = open("update.lock", "a")
    fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
    recover(repo)
    old = read(active)
    if old:
        pinned(old, repo)
        require(sha(binary.read_bytes()) == old["bridge"])
    else:
        require(not binary.exists())
    new, asset = release(repo, cfg["RepositoryID"], cfg.get("AllowPublic", False))
    if old == new:
        return
    if old:
        require(version(new["version"]) > version(old["version"]) and old["image"] != new["image"])
    data = asset("bridge-linux-amd64")
    require(sha(data) == new["bridge"])
    tx = {"old": old, "next": new, "phase": "fetch"}
    save(journal, tx)
    try:
        check_image(new, repo)
        replace(staged, data, 0o700)
        if old:
            replace(previous, binary.read_bytes(), 0o700)
        tx["phase"] = "switch"
        save(journal, tx)
        os.replace(staged, binary)
        sync("bin")
        start(new)
        save(active, new)
    finally:
        recover(repo)


if __name__ == "__main__":
    try:
        main()
    except Exception:
        sys.exit("Manager update incomplete. Check release metadata, access and the local transaction.")
