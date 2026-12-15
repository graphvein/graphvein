//! The Rust API audit's generator (T104, the Rust API audit, an internal record).
//!
//! `entry-rs-apilist list SRC ADMITTED` prints the listing: every public
//! item of the files in `SCOPE` of each admitted release (one JSON object
//! per item, with the admitted releases that have it as ranges, its
//! signature and source line at the newest of them).
//!
//! `entry-rs-apilist follow SRC ADMITTED FOLLOW` prints, for every function
//! named in FOLLOW (`crate file Type::method` or `crate file function`), a
//! hash of its printed tokens (documentation removed) per admitted release,
//! and the releases where the hash changes (the behaviour lines' change
//! points, each read by hand).
//!
//! SRC holds the extracted `.crate` archives (`SRC/<crate>-<version>/`);
//! ADMITTED is a JSON object `{crate: [versions in order]}`. Nothing is
//! built or run: the files are parsed with syn.

use std::collections::BTreeMap;
use std::fs;
use std::path::{Path, PathBuf};

use quote::ToTokens;
use serde_json::{json, Value};
use syn::visit::Visit;

/// The files listed per crate: the modules the claim rows reach (clap's
/// re-exports, clap_builder's `Command`, `ArgMatches`, derive traits and
/// macros, clap_derive's derives and attribute keys, rmcp's router, server
/// handler, service and tool modules, rmcp-macros' attributes and keys).
const SCOPE: &[(&str, &[&str])] = &[
    ("clap", &["src/lib.rs"]),
    (
        "clap_builder",
        &[
            "src/lib.rs",
            "src/builder/mod.rs",
            "src/builder/command.rs",
            "src/parser/mod.rs",
            "src/parser/matches/mod.rs",
            "src/parser/matches/arg_matches.rs",
            "src/derive.rs",
            "src/macros.rs",
        ],
    ),
    ("clap_derive", &["src/lib.rs", "src/attr.rs"]),
    (
        "rmcp",
        &[
            "src/lib.rs",
            "src/service.rs",
            "src/handler/server.rs",
            "src/handler/server/router.rs",
            "src/handler/server/router/tool.rs",
            "src/handler/server/router/tool/tool_traits.rs",
            "src/handler/server/tool.rs",
        ],
    ),
    ("rmcp-macros", &["src/lib.rs", "src/tool.rs", "src/tool_router.rs", "src/tool_handler.rs"]),
];

fn main() {
    let args: Vec<String> = std::env::args().collect();
    if args.len() < 4 {
        eprintln!("usage: entry-rs-apilist list SRC ADMITTED | follow SRC ADMITTED FOLLOW");
        std::process::exit(2);
    }
    let src = PathBuf::from(&args[2]);
    let admitted: BTreeMap<String, Vec<String>> =
        serde_json::from_str(&fs::read_to_string(&args[3]).expect("read ADMITTED")).expect("parse ADMITTED");
    match args[1].as_str() {
        "list" => list(&src, &admitted),
        "follow" if args.len() == 5 => follow(&src, &admitted, &fs::read_to_string(&args[4]).expect("read FOLLOW")),
        _ => {
            eprintln!("unknown mode");
            std::process::exit(2);
        }
    }
}

/// One public item of one release.
struct Item {
    module: String,
    kind: String,
    name: String,
    signature: String,
    pos: String,
}

fn module_of(krate: &str, file: &str) -> String {
    let mut parts = vec![krate.replace('-', "_")];
    let p = file.trim_start_matches("src/").trim_end_matches(".rs");
    for seg in p.split('/') {
        if seg != "lib" && seg != "mod" {
            parts.push(seg.to_string());
        }
    }
    parts.join("::")
}

fn list(src: &Path, admitted: &BTreeMap<String, Vec<String>>) {
    for (krate, files) in SCOPE {
        let Some(versions) = admitted.get(*krate) else { continue };
        // key -> (releases present, newest item)
        let mut seen: BTreeMap<(String, String, String), (Vec<usize>, Item)> = BTreeMap::new();
        for (vi, v) in versions.iter().enumerate() {
            let root = src.join(format!("{krate}-{v}"));
            let mut items = Vec::new();
            for f in *files {
                let path = root.join(f);
                let Ok(text) = fs::read_to_string(&path) else { continue };
                let file = syn::parse_file(&text).unwrap_or_else(|e| panic!("{}: {e}", path.display()));
                let mut l = Lister { krate, file: f, version: v, module: module_of(krate, f), out: &mut items, local_macros: local_macros(&file.items) };
                l.items(&file.items);
                if *krate == "clap_derive" && f.ends_with("attr.rs") {
                    let mut m = MagicKeys { keys: Vec::new() };
                    m.visit_file(&file);
                    for (k, line) in m.keys {
                        items.push(Item { module: module_of(krate, f), kind: "derive key".into(), name: k.clone(), signature: format!("#[command({k} ..)] / #[arg({k} ..)] (MagicAttrName)"), pos: format!("{f}:{line}@{v}") });
                    }
                }
            }
            for it in items {
                let key = (it.module.clone(), it.kind.clone(), it.name.clone());
                let e = seen.entry(key).or_insert_with(|| (Vec::new(), Item { module: String::new(), kind: String::new(), name: String::new(), signature: String::new(), pos: String::new() }));
                if e.0.last() != Some(&vi) {
                    e.0.push(vi);
                }
                e.1 = it; // newest wins (versions are in order)
            }
        }
        for ((module, kind, name), (present, it)) in seen {
            let o = json!({
                "library": krate,
                "module": module,
                "kind": kind,
                "name": name,
                "signature": it.signature,
                "releases": ranges(versions, &present),
                "pos": it.pos,
            });
            println!("{o}");
        }
    }
}

/// Compresses release indexes into `a..b` ranges of the admitted order.
fn ranges(versions: &[String], present: &[usize]) -> String {
    let mut out = Vec::new();
    let mut i = 0;
    while i < present.len() {
        let start = present[i];
        let mut end = start;
        while i + 1 < present.len() && present[i + 1] == end + 1 {
            i += 1;
            end = present[i];
        }
        if start == end {
            out.push(versions[start].clone());
        } else {
            out.push(format!("{}..{}", versions[start], versions[end]));
        }
        i += 1;
    }
    out.join(", ")
}

/// Local `macro_rules!` with one empty-matcher rule (rmcp's
/// `server_handler_methods!()`), expanded where a trait or impl invokes
/// them.
fn local_macros(items: &[syn::Item]) -> BTreeMap<String, proc_macro2::TokenStream> {
    let mut m = BTreeMap::new();
    for it in items {
        if let syn::Item::Macro(mac) = it {
            if mac.mac.path.is_ident("macro_rules") {
                if let Some(id) = &mac.ident {
                    // `() => { BODY }`: tokens are ( ) => { BODY } [;]
                    let toks: Vec<proc_macro2::TokenTree> = mac.mac.tokens.clone().into_iter().collect();
                    if toks.len() >= 3 {
                        if let (proc_macro2::TokenTree::Group(g0), proc_macro2::TokenTree::Group(body)) = (&toks[0], &toks[toks.len() - 1 - usize::from(matches!(toks.last(), Some(proc_macro2::TokenTree::Punct(_))))]) {
                            if g0.stream().is_empty() {
                                m.insert(id.to_string(), body.stream());
                            }
                        }
                    }
                }
            }
        }
    }
    m
}

struct Lister<'a> {
    krate: &'a str,
    file: &'a str,
    version: &'a str,
    module: String,
    out: &'a mut Vec<Item>,
    local_macros: BTreeMap<String, proc_macro2::TokenStream>,
}

fn is_pub(v: &syn::Visibility) -> bool {
    matches!(v, syn::Visibility::Public(_))
}

/// The attributes kept in a signature: configuration, hidden and
/// deprecated markers (documentation and lint attributes dropped).
fn kept_attrs(attrs: &[syn::Attribute]) -> String {
    let mut s = String::new();
    for a in attrs {
        let p = a.path();
        let keep = p.is_ident("cfg") || p.is_ident("cfg_attr") || p.is_ident("deprecated") || p.is_ident("macro_export")
            || (p.is_ident("doc") && a.to_token_stream().to_string().replace(' ', "") == "#[doc(hidden)]");
        if keep {
            s.push_str(&tidy(&a.to_token_stream().to_string()));
            s.push(' ');
        }
    }
    s
}

/// Joins printed tokens the way they are usually written.
fn tidy(s: &str) -> String {
    let mut t = s.to_string();
    for (a, b) in [(" ,", ","), (" ;", ";"), ("( ", "("), (" )", ")"), ("< ", "<"), (" >", ">"), (" <", "<"), ("[ ", "["), (" ]", "]"), (" :: ", "::"), (":: ", "::"), (" ::", "::"), ("& ", "&"), ("# [", "#["), ("! (", "!("), (" (", "("), (" .", "."), (". ", "."), ("' ", "'")] {
        t = t.replace(a, b);
    }
    t = t.replace(" : ", ": ").replace("->", " -> ").replace("  ", " ");
    t.replace("=>", " => ").replace("  ", " ").trim().to_string()
}

fn line_of<T: syn::spanned::Spanned>(x: &T) -> usize {
    x.span().start().line
}

impl Lister<'_> {
    fn push(&mut self, kind: &str, name: String, signature: String, line: usize) {
        self.out.push(Item { module: self.module.clone(), kind: kind.into(), name, signature, pos: format!("{}:{}@{}", self.file, line, self.version) });
    }

    fn items(&mut self, items: &[syn::Item]) {
        for it in items {
            self.item(it);
        }
    }

    fn item(&mut self, it: &syn::Item) {
        match it {
            syn::Item::Struct(s) => {
                let from_meta = s.attrs.iter().any(|a| a.path().is_ident("derive") && a.to_token_stream().to_string().contains("FromMeta"));
                if is_pub(&s.vis) {
                    let mut head = s.clone();
                    head.fields = syn::Fields::Unit;
                    head.attrs.clear();
                    self.push("struct", s.ident.to_string(), format!("{}{}", kept_attrs(&s.attrs), tidy(&head.to_token_stream().to_string())), line_of(&s.ident));
                    for (i, f) in s.fields.iter().enumerate() {
                        let fname = f.ident.as_ref().map(|x| x.to_string()).unwrap_or_else(|| i.to_string());
                        if is_pub(&f.vis) && !from_meta {
                            self.push("field", format!("{}.{}", s.ident, fname), format!("{}{}", kept_attrs(&f.attrs), tidy(&f.ty.to_token_stream().to_string())), line_of(f));
                        }
                    }
                }
                if from_meta {
                    // darling keys: every field (renamed by #[darling(rename = "..")]).
                    for f in &s.fields {
                        let Some(id) = &f.ident else { continue };
                        let mut key = id.to_string();
                        for a in &f.attrs {
                            if a.path().is_ident("darling") {
                                let t = a.to_token_stream().to_string();
                                if let Some(p) = t.find("rename = \"") {
                                    let rest = &t[p + 10..];
                                    key = rest[..rest.find('"').unwrap_or(0)].to_string();
                                }
                            }
                        }
                        self.push("macro key", format!("{}.{}", s.ident, key), tidy(&f.ty.to_token_stream().to_string()), line_of(f));
                    }
                }
            }
            syn::Item::Enum(e) if is_pub(&e.vis) => {
                self.push("enum", e.ident.to_string(), format!("{}pub enum {}{}", kept_attrs(&e.attrs), e.ident, tidy(&e.generics.to_token_stream().to_string())), line_of(&e.ident));
                for v in &e.variants {
                    let mut v2 = v.clone();
                    v2.attrs.clear();
                    self.push("variant", format!("{}::{}", e.ident, v.ident), format!("{}{}", kept_attrs(&v.attrs), tidy(&v2.to_token_stream().to_string())), line_of(&v.ident));
                }
            }
            syn::Item::Trait(t) if is_pub(&t.vis) => {
                let mut head = t.clone();
                head.items.clear();
                head.attrs.clear();
                self.push("trait", t.ident.to_string(), format!("{}{}", kept_attrs(&t.attrs), tidy(&head.to_token_stream().to_string()).trim_end_matches("{}").trim().to_string()), line_of(&t.ident));
                let tname = t.ident.to_string();
                let mut items = t.items.clone();
                self.expand_trait_macros(&mut items);
                for ti in &items {
                    match ti {
                        syn::TraitItem::Fn(f) => {
                            let def = if f.default.is_some() { " (provided)" } else { "" };
                            self.push("trait method", format!("{}::{}", tname, f.sig.ident), format!("{}{}{}", kept_attrs(&f.attrs), tidy(&f.sig.to_token_stream().to_string()), def), line_of(&f.sig.ident));
                        }
                        syn::TraitItem::Type(ty) => {
                            self.push("trait type", format!("{}::{}", tname, ty.ident), tidy(&ty.to_token_stream().to_string()), line_of(&ty.ident));
                        }
                        syn::TraitItem::Const(c) => {
                            self.push("trait const", format!("{}::{}", tname, c.ident), tidy(&c.to_token_stream().to_string()), line_of(&c.ident));
                        }
                        _ => {}
                    }
                }
            }
            syn::Item::Impl(im) => {
                let self_ty = type_name(&im.self_ty);
                if let Some((_, tr, _)) = &im.trait_ {
                    let trait_name = tidy(&tr.to_token_stream().to_string());
                    let mut head = im.clone();
                    head.items.clear();
                    head.attrs.clear();
                    self.push("trait impl", format!("{} for {}", trait_name, tidy(&im.self_ty.to_token_stream().to_string())), format!("{}{}", kept_attrs(&im.attrs), tidy(&head.to_token_stream().to_string()).trim_end_matches("{}").trim().to_string()), line_of(&im.self_ty));
                } else {
                    let cfg = kept_attrs(&im.attrs);
                    for ii in &im.items {
                        match ii {
                            syn::ImplItem::Fn(f) if is_pub(&f.vis) => {
                                self.push("method", format!("{}::{}", self_ty, f.sig.ident), format!("{}{}{}", cfg, kept_attrs(&f.attrs), tidy(&f.sig.to_token_stream().to_string())), line_of(&f.sig.ident));
                            }
                            syn::ImplItem::Const(c) if is_pub(&c.vis) => {
                                self.push("const", format!("{}::{}", self_ty, c.ident), tidy(&c.ty.to_token_stream().to_string()), line_of(&c.ident));
                            }
                            _ => {}
                        }
                    }
                }
            }
            syn::Item::Fn(f) => {
                let pm = f.attrs.iter().find(|a| a.path().is_ident("proc_macro_derive") || a.path().is_ident("proc_macro_attribute") || a.path().is_ident("proc_macro"));
                if let Some(a) = pm {
                    if a.path().is_ident("proc_macro_derive") {
                        let t = a.to_token_stream().to_string();
                        let inner = t.split_once('(').map(|x| x.1).unwrap_or("").trim_end_matches(']').trim_end_matches(')');
                        let derive = inner.split(',').next().unwrap_or("").trim().to_string();
                        self.push("derive macro", derive.clone(), tidy(&t), line_of(a));
                        if let Some(p) = inner.find("attributes") {
                            let list = &inner[p..];
                            let list = list.split_once('(').map(|x| x.1).unwrap_or("").trim_end_matches(')');
                            for h in list.split(',') {
                                let h = h.trim().trim_end_matches(')').trim();
                                if !h.is_empty() {
                                    self.push("derive helper", format!("{derive}({h})"), format!("#[{h}(..)] on an item deriving {derive}"), line_of(a));
                                }
                            }
                        }
                    } else {
                        let kind = if a.path().is_ident("proc_macro") { "function-like macro" } else { "attribute macro" };
                        self.push(kind, f.sig.ident.to_string(), format!("{} {}", tidy(&a.to_token_stream().to_string()), tidy(&f.sig.to_token_stream().to_string())), line_of(&f.sig.ident));
                    }
                } else if is_pub(&f.vis) {
                    self.push("function", f.sig.ident.to_string(), format!("{}{}", kept_attrs(&f.attrs), tidy(&f.sig.to_token_stream().to_string())), line_of(&f.sig.ident));
                }
            }
            syn::Item::Macro(m) => {
                let exported = m.attrs.iter().any(|a| a.path().is_ident("macro_export"));
                if exported && m.mac.path.is_ident("macro_rules") {
                    if let Some(id) = &m.ident {
                        self.push("macro", format!("{id}!"), format!("{}macro_rules! {id}", kept_attrs(&m.attrs)), line_of(id));
                    }
                }
            }
            syn::Item::Use(u) if is_pub(&u.vis) => {
                let mut names = Vec::new();
                use_names(&u.tree, String::new(), &mut names);
                let attrs = kept_attrs(&u.attrs);
                for n in names {
                    self.push("re-export", n.clone(), format!("{attrs}pub use {n}"), line_of(u));
                }
            }
            syn::Item::Mod(m) if is_pub(&m.vis) => {
                self.push("module", m.ident.to_string(), format!("{}pub mod {}", kept_attrs(&m.attrs), m.ident), line_of(&m.ident));
                if let Some((_, items)) = &m.content {
                    let saved = self.module.clone();
                    self.module = format!("{}::{}", saved, m.ident);
                    self.items(items);
                    self.module = saved;
                }
            }
            syn::Item::Type(t) if is_pub(&t.vis) => {
                self.push("type", t.ident.to_string(), format!("{}{}", kept_attrs(&t.attrs), tidy(&t.to_token_stream().to_string())), line_of(&t.ident));
            }
            syn::Item::Const(c) if is_pub(&c.vis) => {
                self.push("const", c.ident.to_string(), tidy(&c.ty.to_token_stream().to_string()), line_of(&c.ident));
            }
            syn::Item::Static(s) if is_pub(&s.vis) => {
                self.push("static", s.ident.to_string(), tidy(&s.ty.to_token_stream().to_string()), line_of(&s.ident));
            }
            _ => {}
        }
        let _ = self.krate;
    }

    fn expand_trait_macros(&self, items: &mut Vec<syn::TraitItem>) {
        let mut out = Vec::new();
        for ti in items.drain(..) {
            if let syn::TraitItem::Macro(m) = &ti {
                if let Some(id) = m.mac.path.get_ident() {
                    if let Some(body) = self.local_macros.get(&id.to_string()) {
                        let wrapped = quote::quote!(trait __Expanded { #body });
                        if let Ok(t) = syn::parse2::<syn::ItemTrait>(wrapped) {
                            out.extend(t.items);
                            continue;
                        }
                    }
                }
            }
            out.push(ti);
        }
        *items = out;
    }
}

fn type_name(t: &syn::Type) -> String {
    match t {
        syn::Type::Path(p) => p.path.segments.last().map(|s| s.ident.to_string()).unwrap_or_default(),
        _ => tidy(&t.to_token_stream().to_string()),
    }
}

fn use_names(t: &syn::UseTree, prefix: String, out: &mut Vec<String>) {
    match t {
        syn::UseTree::Path(p) => use_names(&p.tree, format!("{prefix}{}::", p.ident), out),
        syn::UseTree::Name(n) => out.push(format!("{prefix}{}", n.ident)),
        syn::UseTree::Rename(r) => out.push(format!("{prefix}{} as {}", r.ident, r.rename)),
        syn::UseTree::Glob(_) => out.push(format!("{prefix}*")),
        syn::UseTree::Group(g) => {
            for i in &g.items {
                use_names(i, prefix.clone(), out);
            }
        }
    }
}

/// clap_derive's magic attribute names: the string arms of the match that
/// maps a key to `MagicAttrName` (`attr.rs`).
struct MagicKeys {
    keys: Vec<(String, usize)>,
}

impl<'ast> Visit<'ast> for MagicKeys {
    fn visit_arm(&mut self, arm: &'ast syn::Arm) {
        if let syn::Pat::Lit(l) = &arm.pat {
            if let syn::Lit::Str(s) = &l.lit {
                if arm.body.to_token_stream().to_string().contains("MagicAttrName") {
                    self.keys.push((s.value(), line_of(s)));
                }
            }
        }
        syn::visit::visit_arm(self, arm);
    }
}

// ---------------------------------------------------------------- follow

/// FNV-1a 64: a stable hash of the printed tokens.
fn fnv(s: &str) -> String {
    let mut h: u64 = 0xcbf29ce484222325;
    for b in s.bytes() {
        h ^= u64::from(b);
        h = h.wrapping_mul(0x100000001b3);
    }
    format!("{h:016x}")
}

/// Removes documentation attributes (`///`, `//!`, `#[doc = ..]`) from the
/// printed tokens, so that a change in comments is not a change point.
struct StripDocs;
impl syn::visit_mut::VisitMut for StripDocs {
    fn visit_attributes_mut(&mut self, attrs: &mut Vec<syn::Attribute>) {
        attrs.retain(|a| !a.path().is_ident("doc"));
    }
}

fn find_fn(items: &[syn::Item], target: &str, local: &BTreeMap<String, proc_macro2::TokenStream>) -> Option<String> {
    let (ty, name) = match target.rsplit_once("::") {
        Some((t, n)) => (Some(t), n),
        None => (None, target),
    };
    let mut hits = Vec::new();
    for it in items {
        match it {
            syn::Item::Fn(f) if ty.is_none() && f.sig.ident == name => hits.push(f.to_token_stream().to_string()),
            syn::Item::Impl(im) if ty.is_some() && type_name(&im.self_ty) == ty.unwrap() => {
                for ii in &im.items {
                    if let syn::ImplItem::Fn(f) = ii {
                        if f.sig.ident == name {
                            hits.push(f.to_token_stream().to_string());
                        }
                    }
                }
            }
            syn::Item::Trait(t) if ty.is_some() && t.ident == ty.unwrap() => {
                for ti in &t.items {
                    match ti {
                        syn::TraitItem::Fn(f) if f.sig.ident == name => hits.push(f.to_token_stream().to_string()),
                        syn::TraitItem::Macro(m) => {
                            if let Some(body) = m.mac.path.get_ident().and_then(|id| local.get(&id.to_string())) {
                                let wrapped = quote::quote!(trait __Expanded { #body });
                                if let Ok(t2) = syn::parse2::<syn::ItemTrait>(wrapped) {
                                    for ti2 in &t2.items {
                                        if let syn::TraitItem::Fn(f) = ti2 {
                                            if f.sig.ident == name {
                                                hits.push(f.to_token_stream().to_string());
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        _ => {}
                    }
                }
            }
            syn::Item::Mod(m) => {
                if let Some((_, inner)) = &m.content {
                    if let Some(h) = find_fn(inner, target, local) {
                        hits.push(h);
                    }
                }
            }
            _ => {}
        }
    }
    if hits.is_empty() {
        None
    } else {
        Some(hits.join("\n"))
    }
}

fn follow(src: &Path, admitted: &BTreeMap<String, Vec<String>>, spec: &str) {
    for line in spec.lines() {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            continue;
        }
        let parts: Vec<&str> = line.split_whitespace().collect();
        if parts.len() != 3 {
            panic!("FOLLOW line {line:?}: want `crate file target`");
        }
        let (krate, file, target) = (parts[0], parts[1], parts[2]);
        let Some(versions) = admitted.get(krate) else { panic!("{krate} not admitted") };
        let mut per = Vec::new();
        let mut prev: Option<String> = None;
        let mut changes = Vec::new();
        for v in versions {
            let path = src.join(format!("{krate}-{v}")).join(file);
            let h = match fs::read_to_string(&path) {
                Err(_) => "absent".to_string(),
                Ok(text) => {
                    let mut f = syn::parse_file(&text).unwrap_or_else(|e| panic!("{}: {e}", path.display()));
                    syn::visit_mut::VisitMut::visit_file_mut(&mut StripDocs, &mut f);
                    let local = local_macros(&f.items);
                    if target == "*" {
                        fnv(&f.to_token_stream().to_string())
                    } else {
                        match find_fn(&f.items, target, &local) {
                            Some(t) => fnv(&t),
                            None => "absent".to_string(),
                        }
                    }
                }
            };
            if prev.as_ref() != Some(&h) {
                changes.push(v.clone());
            }
            per.push(json!([v, h.clone()]));
            prev = Some(h);
        }
        let o: Value = json!({"crate": krate, "file": file, "target": target, "changes": changes, "hashes": per});
        println!("{o}");
    }
}
