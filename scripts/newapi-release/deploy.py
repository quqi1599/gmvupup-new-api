#!/usr/bin/env python3
"""Switch a ready NewAPI slot through the origin HAProxy Runtime API."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import csv
import fcntl
import json
import math
import os
from pathlib import Path
import re
import socket
import subprocess
import time
import urllib.request
import uuid


ROOT = Path("/opt/new-api/blue-green")
BASE = ROOT.parent / "docker-compose.yml"
MAP = ROOT / "active.map"
PORTS = {"legacy": 3000, "blue": 13001, "green": 13002}
NAMES = {"legacy": "new-api", "blue": "new-api-blue", "green": "new-api-green"}
LABEL = "org.opencontainers.image.revision"
DRAIN_SECONDS = 60


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


HTTP = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def run(*args, timeout=15):
    result = subprocess.run(args, capture_output=True, text=True, timeout=timeout)
    if result.returncode:
        # Compose errors may contain interpolated credentials.
        raise RuntimeError(f"{' '.join(args[:2])} failed ({result.returncode})")
    return result.stdout


def inspect(name):
    return json.loads(run("docker", "inspect", name))[0]


def origin(port):
    return f"http://127.0.0.1:{port}"


def fetch(base, path, token=None):
    headers = {"Cache-Control": "no-cache"}
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request(f"{base}{path}?release_probe={uuid.uuid4().hex}", headers=headers)
    with HTTP.open(request, timeout=4) as response:
        if response.status != 200:
            raise RuntimeError("readiness did not return HTTP 200")
        return json.loads(response.read(1024 * 1024))


def check(base, revision, token=None):
    status = fetch(base, "/api/status")
    if not status.get("success") or status["data"]["version"] != f"sha-{revision[:12]}":
        raise RuntimeError(f"unexpected version at {base}")
    if token:
        models = fetch(base, "/v1/models", token)
        if not isinstance(models.get("data"), list) or not models["data"]:
            raise RuntimeError("authenticated model list is empty")


def check_ingress(ingress, revision):
    with ThreadPoolExecutor(max_workers=len(ingress)) as executor:
        list(executor.map(lambda base: check(base, revision), ingress))


def admin(command):
    with socket.socket(socket.AF_UNIX, socket.SOCK_STREAM) as client:
        client.settimeout(3)
        client.connect(str(ROOT / "admin.sock"))
        client.sendall((command + "\n").encode())
        with client.makefile() as reply:
            return reply.read(65536).strip()


def runtime(slot):
    reply = admin(f"show map {MAP}")
    entries = [line.split()[1:] for line in reply.splitlines()]
    if entries != [["active", slot]]:
        raise RuntimeError("unexpected HAProxy runtime map")


def active_requests(slot):
    stats = admin("show stat")
    rows = csv.DictReader(stats.removeprefix("# ").splitlines())
    for row in rows:
        if row["pxname"] == slot and row["svname"] == "BACKEND":
            return int(row["scur"])
    raise RuntimeError("HAProxy did not report the previous backend")


def write_atomic(path, value):
    temp = path.with_name("." + path.name + "." + uuid.uuid4().hex)
    try:
        with temp.open("x") as output:
            output.write(value)
            output.flush()
            os.fsync(output.fileno())
        temp.replace(path)
        fd = os.open(path.parent, os.O_RDONLY)
        try:
            os.fsync(fd)
        finally:
            os.close(fd)
    finally:
        temp.unlink(missing_ok=True)


def select(slot):
    # Both slots remain healthy while the persisted and live routes converge.
    write_atomic(MAP, f"active {slot}\n")
    if admin(f"set map {MAP} active {slot}"):
        raise RuntimeError("HAProxy refused to change the route")
    runtime(slot)


def stage(slot, image, revision, old_env):
    slot_dir = ROOT / slot
    slot_dir.mkdir(exist_ok=True)
    marker = slot_dir / "active"
    project = f"newapi-{slot}"
    override = slot_dir / "compose.json"
    compose = ["docker", "compose", "-p", project, "-f", str(BASE)]
    service = json.loads(run(*compose, "config", "--format", "json"))["services"]["new-api"]
    env = service.get("environment", {})
    if service.get("network_mode") != "host" or service.get("ports"):
        raise RuntimeError("expected the existing host-network NewAPI service")
    if not env.get("SQL_DSN") or not env.get("REDIS_CONN_STRING") or not env.get("SESSION_SECRET"):
        raise RuntimeError("parallel instances require external SQL, Redis and a shared session secret")
    for name in ("SQL_DSN", "LOG_SQL_DSN", "REDIS_CONN_STRING", "SESSION_SECRET", "CRYPTO_SECRET"):
        if (name in old_env or name not in ("SESSION_SECRET", "CRYPTO_SECRET")) and env.get(name) != old_env.get(name):
            raise RuntimeError(f"{name} differs from the active instance")
    if env.get("BATCH_UPDATE_ENABLED") == "true":
        raise RuntimeError("parallel releases require synchronous writes instead of in-memory batch updates")
    if env.get("NODE_TYPE") == "slave" or env.get("ENABLE_PPROF") == "true":
        raise RuntimeError("expected a primary instance with no shared pprof listener")
    run("docker", "pull", image, timeout=300)
    metadata = json.loads(run("docker", "image", "inspect", image))[0]
    if metadata["Config"]["Labels"].get(LABEL) != revision or image not in metadata["RepoDigests"]:
        raise RuntimeError("candidate digest and OCI revision do not match")
    marker.unlink(missing_ok=True)
    write_atomic(override, json.dumps({"services": {"new-api": {
        "image": image,
        "container_name": NAMES[slot],
        "restart": "unless-stopped",
        "stop_grace_period": "60s",
        "environment": {
            "PORT": str(PORTS[slot]),
            "NEWAPI_LISTEN_HOST": "127.0.0.1",
            "NEWAPI_RELEASE_ACTIVATION_FILE": "/run/newapi-release/active",
            "REQUEST_BODY_METRICS_STATE_PATH": "/run/newapi-release/request-body-metrics.json",
            "SHUTDOWN_TIMEOUT_SECONDS": "55",
        },
        "volumes": [f"{slot_dir}:/run/newapi-release"],
        "healthcheck": {
            "test": ["CMD", "wget", "-q", "-O", "/dev/null", origin(PORTS[slot]) + "/api/status"]
        },
    }}}))
    run(*compose, "-f", str(override), "up", "-d", "--no-deps",
        "--no-build", "--pull", "never", "new-api", timeout=90)
    return marker


def logs_include(container, message):
    # Docker combines stderr and stdout. Keep the log text off the terminal.
    result = subprocess.run(["docker", "logs", "--tail", "1500", container],
                            stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                            text=True, timeout=5, check=True)
    return message in result.stdout.splitlines() or any(
        line.endswith(" | " + message) or line.endswith(" | " + message + " ")
        for line in result.stdout.splitlines()
    )


def ready(slot, revision, token):
    deadline = time.monotonic() + 120
    while True:
        try:
            check(origin(PORTS[slot]), revision, token)
            return
        except (OSError, ValueError, KeyError, RuntimeError):
            if time.monotonic() >= deadline:
                raise RuntimeError("candidate failed readiness before cutover") from None
            time.sleep(1)


def release(args, token):
    journal = ROOT / "pending.json"
    if journal.exists():
        raise RuntimeError("unfinished cutover; inspect pending.json before another release")
    active = MAP.read_text().split()
    if len(active) != 2 or active[0] != "active" or active[1] not in PORTS:
        raise RuntimeError("invalid persisted route")
    previous = active[1]
    runtime(previous)
    old = inspect(NAMES[previous])
    old_rev = old["Config"]["Labels"][LABEL]
    old_env = dict(item.split("=", 1) for item in old["Config"].get("Env", []))
    if old_env.get("BATCH_UPDATE_ENABLED") == "true":
        raise RuntimeError("retiring the active instance requires draining its in-memory batch writes first")
    if not old["State"]["Running"] or old_rev == args.revision:
        raise RuntimeError("expected a running instance of a different revision")
    check(origin(13000), old_rev, token)
    check_ingress(args.ingress, old_rev)

    slot = "green" if previous == "blue" else "blue"
    existing = run("docker", "ps", "-q", "--filter", f"name=^/{NAMES[slot]}$").strip()
    if existing:
        raise RuntimeError(f"inactive slot {slot} is already running")
    marker = stage(slot, args.image, args.revision, old_env)
    try:
        ready(slot, args.revision, token)
        if not logs_include(NAMES[slot], "release background jobs awaiting activation"):
            raise RuntimeError("candidate did not acknowledge the release gate")
    except Exception:
        run("docker", "stop", "--timeout", "5", NAMES[slot])
        raise

    write_atomic(journal, json.dumps({"previous": previous, "old_id": old["Id"], "old_revision": old_rev,
                                      "candidate": slot, "new_revision": args.revision}, indent=2))
    cut_started = time.monotonic()
    deadline = cut_started + DRAIN_SECONDS
    try:
        select(slot)
        check(origin(13000), args.revision, token)
        check_ingress(args.ingress, args.revision)
        if DRAIN_SECONDS - (time.monotonic() - cut_started) < 1:
            raise RuntimeError("cutover verification exceeded the drain window")
    except Exception:
        select(previous)
        check(origin(13000), old_rev, token)
        check_ingress(args.ingress, old_rev)
        run("docker", "stop", "--timeout", "5", NAMES[slot])
        journal.unlink()
        raise RuntimeError("candidate cutover check failed; previous instance restored") from None

    # An HTTP shutdown alone closes hijacked WebSockets immediately. Give
    # the old backend's HTTP streams and tunnels time to finish at the proxy.
    while time.monotonic() < deadline - 6 and active_requests(previous):
        time.sleep(0.25)
    # The previous container ID was captured before staging; a replacement
    # created by another operator is never stopped by this release.
    if old["HostConfig"]["RestartPolicy"]["Name"] == "always":
        run("docker", "update", "--restart", "unless-stopped", old["Id"], timeout=5)
    remaining = max(0, math.floor(deadline - time.monotonic()))
    run("docker", "stop", "--timeout", str(remaining), old["Id"], timeout=remaining + 10)
    if inspect(old["Id"])["State"]["Running"]:
        raise RuntimeError("previous instance still running; candidate jobs stay gated")
    write_atomic(marker, args.revision + "\n")
    check(origin(13000), args.revision, token)
    activation_deadline = time.monotonic() + 10
    while not logs_include(NAMES[slot], "release background jobs activated"):
        if time.monotonic() >= activation_deadline:
            raise RuntimeError("candidate HTTP is healthy; background activation is unconfirmed")
        time.sleep(0.5)
    journal.unlink()
    print(f"active={slot} revision={args.revision} previous={previous}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True, help="verified immutable GHCR digest")
    parser.add_argument("--revision", required=True, help="full CI commit SHA")
    parser.add_argument("--probe-token-file", type=Path, required=True)
    parser.add_argument("--ingress", action="append", required=True, help="one HTTPS base per migrated entry")
    parser.add_argument("--schema-compatible", action="store_true", required=True,
                        help="shared SQL and log schemas already support both revisions")
    args = parser.parse_args()
    if not re.fullmatch(r"ghcr\.io/quqi1599/gmvupup-new-api@sha256:[a-f0-9]{64}", args.image):
        parser.error("use the verified NewAPI image digest")
    if not re.fullmatch(r"[a-f0-9]{40}", args.revision):
        parser.error("use the full revision")
    if any(not re.fullmatch(r"https://[a-zA-Z0-9.-]+", base) for base in args.ingress):
        parser.error("--ingress accepts HTTPS hostnames only")
    os.umask(0o077)
    if args.probe_token_file.stat().st_mode & 0o077:
        parser.error("probe token file must not be accessible to group or other users")
    token = args.probe_token_file.read_text().strip()
    if not token or any(character.isspace() for character in token):
        parser.error("invalid probe token file")
    with (ROOT.parent / ".deploy-new-api.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        release(args, token)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError, RuntimeError, subprocess.SubprocessError) as error:
        raise SystemExit(f"NewAPI release stopped: {error}") from None
