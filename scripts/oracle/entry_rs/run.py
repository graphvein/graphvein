#!/usr/bin/env python3
"""Rust entry oracle (T104, round 0): runs every probe of the round-0
manifest with the real clap and rmcp, on fixture code only.

Usage: run.py OUT MANIFEST [--probe DIR ...] [--selected-only] [--lock | --lock-only]

For each probe (a directory of testdata/fixtures/entry-rs-round0 with its
own Cargo.toml and Cargo.lock) and each release it runs at (the release its
Cargo.lock selects, and unless the manifest marks it `pinned` one release
of each other behaviour line, RELEASES below), the probe is copied to
OUT/work, instrumented (below), built in debug and in release for each
feature set its truth names, and run:

- clap programs: one process per command path the truth names (the served
  paths, the absent paths, the empty path and `help`), with the program's
  own parse and dispatch; the handlers print `ran <name>`. A program whose
  truth names a `tree` expression also prints clap's built tree
  (`ENTRY_RS_TREE=1`: the `main` of the copy is renamed and a new `main`
  prints the tree of the expression after `Command::build`, or the
  build's panic in debug builds).
- rmcp servers: the copy's `rmcp::transport::stdio()` is replaced by one
  end of `tokio::io::duplex`; an rmcp client on the other end lists the
  tools (name, title, annotations) and calls each with no arguments,
  then the process exits. The program's own construction code runs
  unchanged before `serve`.

Writes OUT/obs.jsonl (one observation per run). With --lock, the copy at
the selected release is resolved with `cargo generate-lockfile` and
`cargo update --precise` and its Cargo.lock written back to the fixture
(used once when the fixtures were made; --lock-only stops there, without
building). Nothing but the fixtures and the
oracle's own code runs; crates come from crates.io.
"""
import json
import os
import re
import shutil
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
FIXTURES = os.path.join(REPO, "testdata", "fixtures", "entry-rs-round0")

# The selected release of each library (the newest admitted) and one
# release of each other behaviour line (the Rust API audit (an internal record)).
SELECTED = {"clap": "4.6.9", "rmcp": "3.11.0"}
RELEASES = {"clap": ["4.6.9", "4.6.4", "4.5.28"], "rmcp": ["3.11.0", "2.2.0", "1.5.0", "1.3.0"]}
MIN_FREE = int(float(os.environ.get("ENTRY_ORACLE_MIN_FREE_GB", "5")) * 1e9)
TIMEOUT = int(os.environ.get("ENTRY_ORACLE_TIMEOUT", "30"))


def sh(cmd, cwd, env=None, timeout=None):
    e = dict(os.environ)
    if env:
        e.update(env)
    return subprocess.run(cmd, cwd=cwd, env=e, capture_output=True, text=True, timeout=timeout)


def libs_of(probe):
    libs = []
    if probe["family"].startswith("clap") or "clap" in probe["family"]:
        libs.append("clap")
    if "rmcp" in probe["family"]:
        libs.append("rmcp")
    return libs


TREE_CODE = r'''

// ---- added by scripts/oracle/entry_rs/run.py (never committed) ----
fn main() -> ::std::process::ExitCode {
    if ::std::env::var_os("ENTRY_RS_TREE").is_some() {
        __entry_rs_tree();
        return ::std::process::ExitCode::SUCCESS;
    }
    ::std::process::Termination::report(__entry_rs_main())
}

fn __entry_rs_str(s: &str) -> ::std::string::String {
    let mut o = ::std::string::String::from("\"");
    for ch in s.chars() {
        match ch {
            '"' => o.push_str("\\\""),
            '\\' => o.push_str("\\\\"),
            '\n' => o.push_str("\\n"),
            c if (c as u32) < 0x20 => o.push_str(&::std::format!("\\u{:04x}", c as u32)),
            c => o.push(c),
        }
    }
    o.push('"');
    o
}

fn __entry_rs_node(c: &::clap::Command) -> ::std::string::String {
    let aliases: ::std::vec::Vec<::std::string::String> = c.get_all_aliases().map(__entry_rs_str).collect();
    let visible: ::std::vec::Vec<::std::string::String> = c.get_visible_aliases().map(__entry_rs_str).collect();
    let children: ::std::vec::Vec<::std::string::String> = c.get_subcommands().map(__entry_rs_node).collect();
    ::std::format!(
        "{{\"name\":{},\"aliases\":[{}],\"visible_aliases\":[{}],\"hidden\":{},\"subcommand_required\":{},\"external\":{},\"arg_required_else_help\":{},\"disable_help_subcommand\":{},\"args\":{},\"children\":[{}]}}",
        __entry_rs_str(c.get_name()),
        aliases.join(","),
        visible.join(","),
        c.is_hide_set(),
        c.is_subcommand_required_set(),
        c.is_allow_external_subcommands_set(),
        c.is_arg_required_else_help_set(),
        c.is_disable_help_subcommand_set(),
        c.get_arguments().count(),
        children.join(",")
    )
}

fn __entry_rs_tree() {
    let cmd: ::clap::Command = __ENTRY_RS_TREE_EXPR__;
    let built = ::std::panic::catch_unwind(::std::panic::AssertUnwindSafe(move || {
        let mut cmd = cmd;
        cmd.build();
        cmd
    }));
    match built {
        ::std::result::Result::Ok(c) => ::std::println!("{{\"tree\":{}}}", __entry_rs_node(&c)),
        ::std::result::Result::Err(e) => {
            let msg = e
                .downcast_ref::<::std::string::String>()
                .cloned()
                .or_else(|| e.downcast_ref::<&str>().map(|s| s.to_string()))
                .unwrap_or_default();
            ::std::println!("{{\"build_panic\":{}}}", __entry_rs_str(&msg));
        }
    }
}
'''

MCP_CODE = r'''

// ---- added by scripts/oracle/entry_rs/run.py (never committed) ----
fn __entry_rs_transport() -> ::tokio::io::DuplexStream {
    let (a, b) = ::tokio::io::duplex(1 << 20);
    ::tokio::spawn(__entry_rs_client(b));
    a
}

async fn __entry_rs_client(b: ::tokio::io::DuplexStream) {
    use ::rmcp::ServiceExt;
    let client = match ().serve(b).await {
        ::std::result::Result::Ok(c) => c,
        ::std::result::Result::Err(e) => {
            ::std::println!("{}", ::rmcp::serde_json::json!({"client_error": e.to_string()}));
            ::std::process::exit(0);
        }
    };
    match client.list_all_tools().await {
        ::std::result::Result::Ok(tools) => {
            for t in tools {
                let name = t.name.to_string();
                let listed = ::rmcp::serde_json::to_value(&t).unwrap_or_default();
                let res = client
                    .call_tool(::rmcp::model::CallToolRequestParams::new(name.clone()))
                    .await;
                let result = match res {
                    ::std::result::Result::Ok(r) => ::rmcp::serde_json::to_value(&r).unwrap_or_default(),
                    ::std::result::Result::Err(e) => ::rmcp::serde_json::json!({"error": e.to_string()}),
                };
                ::std::println!("{}", ::rmcp::serde_json::json!({"tool": name, "listed": listed, "result": result}));
            }
        }
        ::std::result::Result::Err(e) => {
            ::std::println!("{}", ::rmcp::serde_json::json!({"list_error": e.to_string()}));
        }
    }
    ::std::println!("{{\"done\":true}}");
    ::std::process::exit(0);
}
'''


def instrument(work, probe):
    """Adds the tree printer to clap programs and swaps the transport of
    rmcp servers, in the copy only."""
    done = set()
    for t in probe["truth"]:
        prog = os.path.join(work, t["program"])
        if prog in done or not os.path.exists(prog):
            continue
        done.add(prog)
        src = open(prog).read()
        if t["kind"] == "clap" and t.get("tree"):
            src, n = re.subn(r"(?m)^((?:pub\s+)?(?:async\s+)?)fn main\(", r"\1fn __entry_rs_main(", src, count=1)
            if n == 1:
                src += TREE_CODE.replace("__ENTRY_RS_TREE_EXPR__", t["tree"])
        if t["kind"] == "rmcp":
            src = src.replace("rmcp::transport::stdio()", "__entry_rs_transport()") + MCP_CODE
        open(prog, "w").write(src)
    if any(t["kind"] == "rmcp" for t in probe["truth"]):
        toml = os.path.join(work, "Cargo.toml")
        s = open(toml).read()
        s = s.replace('features = ["server", "macros", "transport-io"]', 'features = ["server", "client", "macros", "transport-io"]')
        s = s.replace('features = ["macros", "rt-multi-thread", "io-std"]', 'features = ["macros", "rt-multi-thread", "io-std", "io-util"]')
        open(toml, "w").write(s)


def pin(work, lib, version, selected):
    """Moves the copy's lockfile to `version` of `lib` (not for the selected
    release, whose committed lockfile is used as it is)."""
    if version == selected:
        return None
    toml = os.path.join(work, "Cargo.toml")
    s = open(toml).read()
    if lib == "rmcp":
        s = s.replace('rmcp = { version = "3"', 'rmcp = { version = ">=1"')
    open(toml, "w").write(s)
    pkgs = ["clap"] if lib == "clap" else ["rmcp", "rmcp-macros"]
    for p in pkgs:
        r = sh(["cargo", "update", "-q", "-p", p, "--precise", version], work)
        if r.returncode != 0:
            return "cargo update %s %s: %s" % (p, version, r.stderr.strip()[-400:])
    return None


def locked_versions(work):
    """The versions of the audited crates in the copy's lockfile (the
    rmcp client feature the oracle adds may add packages, never moves
    these)."""
    out = {}
    try:
        txt = open(os.path.join(work, "Cargo.lock")).read()
    except OSError:
        return out
    for block in txt.split("[[package]]"):
        n = re.search(r'^name = "([^"]+)"', block, re.M)
        v = re.search(r'^version = "([^"]+)"', block, re.M)
        if n and v and n.group(1) in ("clap", "clap_builder", "clap_derive", "rmcp", "rmcp-macros"):
            src = "path" if "source" not in block else "registry"
            out.setdefault(n.group(1), []).append(v.group(1) + ("" if src == "registry" else " (path)"))
    return out


def words(t):
    out = []
    for k in list(t.get("served", {}).keys()) + list(t.get("absent", [])) + ["", "help"]:
        if k not in out:
            out.append(k)
    return out


def run_probe(out, probe, lib, version, emit, lock=False):
    tag = "%s-%s" % (lib, version)
    work = os.path.join(out, "work", tag, probe["dir"])
    shutil.rmtree(work, ignore_errors=True)
    shutil.copytree(os.path.join(FIXTURES, probe["dir"]), work)
    base = {"probe": probe["id"], "dir": probe["dir"], "lib": lib, "release": version}
    if lock:
        os.remove(os.path.join(work, "Cargo.lock")) if os.path.exists(os.path.join(work, "Cargo.lock")) else None
        r = sh(["cargo", "generate-lockfile", "-q"], work)
        if r.returncode != 0:
            emit(dict(base, error="generate-lockfile: " + r.stderr[-600:]))
            return
        if not probe.get("pinned"):
            for l in libs_of(probe):
                pkgs = ["clap"] if l == "clap" else ["rmcp", "rmcp-macros"]
                for p in pkgs:
                    r = sh(["cargo", "update", "-q", "-p", p, "--precise", SELECTED[l]], work)
                    if r.returncode != 0:
                        emit(dict(base, error="update: " + r.stderr[-600:]))
                        return
        shutil.copy(os.path.join(work, "Cargo.lock"), os.path.join(FIXTURES, probe["dir"], "Cargo.lock"))
        if lock == "only":
            emit(dict(base, locked=locked_versions(work)))
            return
    else:
        err = pin(work, lib, version, SELECTED.get(lib))
        if err:
            emit(dict(base, error=err))
            return
    instrument(work, probe)
    featsets = []
    for t in probe["truth"]:
        fs = tuple(t["features"])
        if fs not in featsets:
            featsets.append(fs)
    for fs in featsets:
        for profile in ("debug", "release"):
            target = os.path.join(out, "target", "%s-%s" % (tag, profile))
            env = {"CARGO_TARGET_DIR": target}
            bindir = os.path.join(target, profile)
            for t in probe["truth"]:
                b = os.path.join(bindir, t["bin"])
                if os.path.exists(b):
                    os.remove(b)
            cmd = ["cargo", "build", "-q", "--bins"] + (["--release"] if profile == "release" else [])
            if fs:
                cmd += ["--features", ",".join(fs)]
            r = sh(cmd, work, env)
            ob = dict(base, features=list(fs), profile=profile, locked=locked_versions(work))
            if r.returncode != 0:
                emit(dict(ob, build_error=r.stderr.strip()[-1500:]))
                continue
            ran_programs = {}
            for t0 in probe["truth"]:
                if tuple(t0["features"]) == fs:
                    t = ran_programs.setdefault(t0["program"], dict(t0, served={}, absent=[]))
                    t["served"].update(t0.get("served", {}))
                    t["absent"] += [a for a in t0.get("absent", []) if a not in t["absent"]]
            for t in ran_programs.values():
                b = os.path.join(bindir, t["bin"])
                o = dict(ob, program=t["program"], bin=t["bin"])
                if not os.path.exists(b):
                    emit(dict(o, built=False))
                    continue
                if t["kind"] == "rmcp":
                    try:
                        r = sh([b], work, timeout=TIMEOUT)
                        lines = [json.loads(l) for l in r.stdout.splitlines() if l.startswith("{")]
                        ran = [l[4:] for l in r.stdout.splitlines() if l.startswith("ran ")]
                        emit(dict(o, built=True, mcp=lines, ran=ran, exit=r.returncode, panic="panicked" in r.stderr, stderr=r.stderr[-400:]))
                    except subprocess.TimeoutExpired:
                        emit(dict(o, built=True, timeout=True))
                    continue
                if t.get("tree"):
                    r = sh([b], work, {"ENTRY_RS_TREE": "1"}, timeout=TIMEOUT)
                    line = next((l for l in r.stdout.splitlines() if l.startswith("{")), None)
                    emit(dict(o, built=True, tree=json.loads(line) if line else None, tree_exit=r.returncode))
                for w in words(t):
                    argv = w.split() if w else []
                    try:
                        r = sh([b] + argv, work, timeout=TIMEOUT)
                        ran = [l[4:] for l in r.stdout.splitlines() if l.startswith("ran ")]
                        emit(dict(o, built=True, path=w, ran=ran, exit=r.returncode, panic="panicked" in r.stderr, stderr=r.stderr.strip()[-300:]))
                    except subprocess.TimeoutExpired:
                        emit(dict(o, built=True, path=w, timeout=True))


def main():
    args = sys.argv[1:]
    out, manifest = os.path.abspath(args[0]), args[1]
    only = [args[i + 1] for i, a in enumerate(args) if a == "--probe"]
    selected_only = "--selected-only" in args
    lock = "only" if "--lock-only" in args else ("--lock" in args)
    os.makedirs(out, exist_ok=True)
    probes = [json.loads(l) for l in open(manifest)]
    for p in probes:
        p.setdefault("dir", os.path.basename(p.get("fixture", "")))
    obs = open(os.path.join(out, "obs.jsonl"), "a")

    def emit(o):
        obs.write(json.dumps(o, ensure_ascii=False) + "\n")
        obs.flush()

    # Release lines outermost: each line's build targets are shared by its
    # probes and removed once their observations are recorded, so the disk
    # holds one line's targets at a time.
    plan = []
    for p in probes:
        if only and p["dir"] not in only:
            continue
        libs = libs_of(p)
        for i, lib in enumerate(libs):
            rels = [SELECTED[lib]] if (selected_only or lock or p.get("pinned")) else RELEASES[lib]
            for v in rels:
                if i > 0 and v == SELECTED[lib]:
                    continue  # the selected run of the first library covers it
                plan.append((lib, v, p))
    order = []
    for lib, v, _ in plan:
        if (lib, v) not in order:
            order.append((lib, v))
    for lib, v in order:
        free = shutil.disk_usage(out).free
        if free < MIN_FREE:
            sys.exit("stopping: %.1f GB free under %s (below %.0f GB)" % (free / 1e9, out, MIN_FREE / 1e9))
        for l2, v2, p in plan:
            if (l2, v2) == (lib, v):
                run_probe(out, p, lib, v, emit, lock=lock)
                print("%s %s %s" % (p["dir"], lib, v), flush=True)
        for profile in ("debug", "release"):
            shutil.rmtree(os.path.join(out, "target", "%s-%s-%s" % (lib, v, profile)), ignore_errors=True)
        shutil.rmtree(os.path.join(out, "work", "%s-%s" % (lib, v)), ignore_errors=True)

if __name__ == "__main__":
    main()
