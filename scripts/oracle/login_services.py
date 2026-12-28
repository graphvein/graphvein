"""Runs the services of login_services.sh and compares them with the goldens."""

import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request

ROOT, SCRATCH, NGINX = sys.argv[1:4]
PORTS = {"gateway": 48270, "users": 48271, "auth": 48272, "orders": 48273, "stock": 48274, "web": 48275, "edge": 48276, "nginx": 48277}
LOGINS = {
    "none": {},
    "empty": {"Authorization": "", "Cookie": "session="},
    "wrong": {"Authorization": "nope", "Cookie": "session=nope"},
    "right": {"Authorization": "t1", "Cookie": "session=t1"},
}
ENV = {k: v for k, v in os.environ.items() if "proxy" not in k.lower()}
ENV.update({n.upper() + "_URL": f"http://127.0.0.1:{PORTS[n]}" for n in ("gateway", "users", "auth", "orders", "stock")})
# The program's own login is a right one: a check that sends it lets everybody in.
ENV.update(UNSET_URL="http://127.0.0.1:9", SERVICE_KEY="t1", PYTHONPATH=SCRATCH)

# Names that the fixtures leave out on purpose, because their code is not read.
STUB = '''
import builtins
class Settings:
    caller = "gateway"; headers = {}; transport = None
    @staticmethod
    def cached(f): return f
class Anything:
    def __getattr__(self, name): return self
    def __call__(self, *a, **k): return None
builtins.settings, builtins.db, builtins.registry = Settings(), Anything(), Anything()
builtins.check_elsewhere = lambda request: {}
'''


class Stay(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


OPEN = urllib.request.build_opener(urllib.request.ProxyHandler({}), Stay)


def get(port, path, headers=None):
    try:
        return OPEN.open(urllib.request.Request(f"http://127.0.0.1:{port}{path}", headers=headers or {}), timeout=6).status
    except urllib.error.HTTPError as e:
        return e.code
    except Exception as e:  # noqa: BLE001 - no answer is an outcome here
        return type(e).__name__


def python(folder, port):
    run = f"import stub, sys, uvicorn; sys.path.insert(0, '.'); import main; uvicorn.run(main.app, host='127.0.0.1', port={port}, log_level='critical')"
    return subprocess.Popen([sys.executable, "-c", run], cwd=folder, env=ENV, stderr=subprocess.DEVNULL)


def up(port):
    for _ in range(100):
        if get(port, "/") != "URLError":
            return
        time.sleep(0.2)
    raise SystemExit(f"nothing answers on port {port}")


def golden(name):
    with open(f"{ROOT}/testdata/fixtures/{name}.golden.json", encoding="utf-8") as f:
        return json.load(f)


def passes(answer):
    return isinstance(answer, int) and 200 <= answer < 300


def services():
    rows, got, bad = golden("login-check-services"), {}, 0
    # A rejected promise nobody catches ends a node process: here it only
    # leaves the request without an answer.
    web = f"process.on('unhandledRejection', () => {{}}); globalThis.settings = {{}}; require('express').application.listen = ((l) => function () {{ return l.call(this, {PORTS['web']}, '127.0.0.1'); }})(require('express').application.listen); require('./server.js');"
    running = {n: python(f"{SCRATCH}/services/{n}", PORTS[n]) for n in ("gateway", "users", "auth", "orders", "stock")}
    running["web"] = subprocess.Popen(["node", "-e", web], cwd=f"{SCRATCH}/services/web", env=ENV, stderr=subprocess.DEVNULL)
    running["edge"] = subprocess.Popen([f"{SCRATCH}/edge"], env=ENV)
    try:
        for n in running:
            up(PORTS[n])
        for tag in ("none", "empty", "wrong", "right", "none again", "users off"):
            if tag == "users off":
                running["users"].terminate()
                running["users"].wait()
            for k in rows:
                folder, _, path = k.split(" ")
                if "loop" in path and tag not in ("none", "wrong"):
                    continue
                got.setdefault(k, {})[tag] = get(PORTS[folder], path, LOGINS.get(tag, {}))
    finally:
        for p in running.values():
            p.terminate()
    for k in sorted(rows):
        state, a, note = rows[k]["state"], got[k], ""
        if state == "seen":
            # An empty header counts as one that is there in the rows of a
            # check in the route's own code (LC-3): only what asks is held to it.
            asks = rows[k]["asks"] is not None
            tags = ("none", "none again", "users off") + (("empty", "wrong") if asks else ())
            if any(passes(a.get(t)) for t in tags):
                note = "WRONG: a request without a login gets through"
            elif not any(a.get(t) in (401, 403, 302, 307) for t in ("none", "empty")):
                note = "WRONG: never refused"
        elif state == "none_seen" and a["none"] in (401, 403):
            note = "WRONG: refused"
        bad += note != ""
        print(k, state, a, note)
    print(f"services: {len(rows)} routes, {bad} disagreements")
    return bad


def gateway():
    rows, bad = golden("login-check-gateway"), 0
    folder = f"{SCRATCH}/gateway"
    os.makedirs(f"{folder}/tmp", exist_ok=True)
    with open(f"{folder}/htusers", "w", encoding="utf-8") as f:
        f.write("ada:{PLAIN}x\n")
    with open(f"{folder}/edge/nginx.conf", encoding="utf-8") as f:
        conf = f.read()
    for name in ("users", "orders"):
        conf = conf.replace(f"http://{name}:8000", f"http://127.0.0.1:{PORTS[name]}")
    conf = conf.replace("listen 80;", f"listen 127.0.0.1:{PORTS['nginx']};").replace("/etc/nginx/users", f"{folder}/htusers")
    temp = "".join(f"{m}_temp_path {folder}/tmp/{m}; " for m in ("client_body", "proxy", "fastcgi", "uwsgi", "scgi"))
    conf = conf.replace("events {}", f"daemon off; pid {folder}/pid; error_log {folder}/err; events {{}}").replace("http {", "http { access_log off; " + temp, 1)
    with open(f"{folder}/nginx.conf", "w", encoding="utf-8") as f:
        f.write(conf)
    running = [python(f"{folder}/{n}", PORTS[n]) for n in ("users", "orders")]
    running.append(subprocess.Popen([NGINX, "-p", folder, "-c", f"{folder}/nginx.conf"], env=ENV, stderr=subprocess.DEVNULL))
    try:
        for n in ("users", "orders", "nginx"):
            up(PORTS[n])
        for k, row in rows.items():
            inside = re.match(r"GET /none/(\w+)/list$", k)
            if not inside or "front" not in row:
                continue
            says = row["front"][0]
            a = {t: get(PORTS["nginx"], f"/{inside.group(1)}/list", LOGINS[t]) for t in ("none", "wrong", "right")}
            refuses = says.endswith("before it forwards to this route.") or "refuses a request without a login" in says
            wrong = refuses and a["none"] not in (401, 403) or "without a login check" in says and not passes(a["none"])
            bad += wrong
            print(k, a, "WRONG" if wrong else "", "|", says)
    finally:
        for p in running:
            p.terminate()
    print(f"gateway: {bad} disagreements")
    return bad


with open(f"{SCRATCH}/stub.py", "w", encoding="utf-8") as f:
    f.write(STUB)
wrong = services()
if NGINX:
    wrong += gateway()
sys.exit(1 if wrong else 0)
