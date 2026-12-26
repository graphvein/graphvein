package identity

import (
	"encoding/json"
	"path"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/deploy"
	"github.com/graphvein/graphvein/internal/extract/gateway"
)

// scriptedNginx reads an nginx service whose image has its own entrypoint
// (rows EP): the script is a file of the build context, and every state
// it may leave gives nginx the same routing and static files. The reason
// starts with ": " or is " " when the entrypoint names no such script.
func scriptedNginx(cs *composeService, spec *gwSpec, stage *dockerStage, cf containerFiles, cmd []string, port string, sources map[string][]byte, r *renderer, env serviceEnv) (nginxRead, string) {
	none := nginxRead{}
	words := stage.entrypoint
	if len(words) > 1 && (path.Base(words[0]) == "sh" || path.Base(words[0]) == "bash") && !strings.HasPrefix(words[1], "-") {
		words = words[1:]
	}
	repo, ok := cf.files[path.Clean(words[0])]
	if !ok || !strings.HasPrefix(words[0], "/") {
		return none, ""
	}
	image, reason := readImage(cs, spec, sources)
	if reason != "" {
		return none, ": " + reason
	}
	// The values envsubst sees: the Compose environment, then the
	// image's ENV for a name Compose sets nowhere (rows CE-1, CE-17).
	r2 := &renderer{env: map[string]*envEntry{}, image: containerNames, known: r.known, seen: map[string]bool{}}
	for name, e := range r.env {
		r2.env[name] = e
	}
	imageEnv, _, _ := dockerfileEnv(cs.dockerfile, sources)
	for _, e := range imageEnv {
		if _, set := r.env[e.name]; set {
			continue
		}
		entry := *e
		entry.layer = layerEnvFile
		entry.uncertain = len(env.blocked) > 0
		r2.env[e.name] = &entry
	}
	files := map[string]gateway.NginxFile{}
	for cp, rp := range cf.files {
		if strings.HasPrefix(cp, "/etc/nginx/templates/") || strings.HasPrefix(cp, "/docker-entrypoint.d/") {
			// The image's own entrypoint, which reads them, does not run.
			continue
		}
		files[cp] = gateway.NginxFile{Repo: rp, Content: sources[rp]}
	}
	if _, given := files[nginxMainFile]; !given && !hiddenPath(nginxMainFile, cf.hidden) {
		files[nginxMainFile] = gateway.NginxFile{Content: []byte(gateway.ImageNginxConf)}
	}
	reader := &epReader{args: append(append([]string{}, words[1:]...), cmd...), served: image.serves, render: func(text string, list map[string]bool) (string, map[int][]string) {
		return r2.renderList(text, list)
	}}
	worlds, reason := runEntrypoint(reader, string(sources[repo]), files)
	if reason != "" {
		return none, ": " + repo + ": " + reason
	}
	out := nginxRead{script: repo, written: map[string]epWritten{}}
	for i, w := range worlds {
		conf := map[string]gateway.NginxFile{}
		for p, f := range w.files {
			if strings.HasPrefix(p, "/etc/nginx/") {
				conf[p] = f
			}
		}
		table, static := gateway.ReadNginx(conf, port, cf.hidden), gateway.ReadNginxStatic(conf, port, cf.hidden)
		if i == 0 {
			out.table, out.static = table, static
		} else if !sameJSON(table, out.table) || !reflect.DeepEqual(static, out.static) {
			return none, ": " + repo + ": its branches leave different configurations"
		}
		for p, o := range w.written {
			u := out.written[p]
			u.From = appendUnique(u.From, o.From...)
			u.Unknown = u.Unknown || o.Unknown
			sort.Strings(u.From)
			out.written[p] = u
		}
	}
	for t := range reader.templates {
		out.template = templateAttrs(t, "envsubst in "+repo, r2.vars)
	}
	return out, ""
}

// containerNames are the variables the shell, the container runtime and
// the nginx image set, whose values the repository does not hold.
var containerNames = map[string]bool{"PATH": true, "HOME": true, "HOSTNAME": true, "PWD": true, "OLDPWD": true, "SHLVL": true, "TERM": true, "NGINX_VERSION": true,
	"NJS_VERSION": true, "NJS_RELEASE": true, "PKG_RELEASE": true, "DYNPKG_RELEASE": true, "ACME_VERSION": true}

const nginxMainFile = "/etc/nginx/nginx.conf"

func sameJSON(a, b any) bool {
	x, err1 := json.Marshal(a)
	y, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(x) == string(y)
}

func hiddenPath(p string, hidden []string) bool {
	for _, h := range hidden {
		if p == h || strings.HasPrefix(p, strings.TrimSuffix(h, "/")+"/") {
			return true
		}
	}
	return false
}

// renderList is envsubst: with a list only its variables are replaced,
// without one every variable is; an undefined one becomes empty.
func (r *renderer) renderList(text string, list map[string]bool) (string, map[int][]string) {
	if list == nil {
		return r.render(text, true)
	}
	// Hide the variables outside the list from the renderer.
	const keep = "\x01"
	hidden := placeholder.ReplaceAllStringFunc(text, func(m string) string {
		sub := placeholder.FindStringSubmatch(m)
		if list[sub[1]+sub[2]] {
			return m
		}
		return keep + m[1:]
	})
	out, vars := r.render(hidden, true)
	return strings.ReplaceAll(out, keep, "$"), vars
}

// servedCopy is one file or folder of the repository the container holds
// at To, by a Dockerfile COPY or a bind mount.
type servedCopy struct{ from, to string }

// imageRead is what the image and its mounts put into the container from
// the repository, in order: a later copy replaces an earlier one's files.
type imageRead struct{ copies []servedCopy }

// serves reports a container path the repository's files may lie at.
func (i imageRead) serves(p string) bool {
	for _, c := range i.copies {
		if p == c.to || strings.HasPrefix(p, strings.TrimSuffix(c.to, "/")+"/") {
			return true
		}
	}
	return false
}

// quietInstructions change no file of the image (row NG-S3).
var quietInstructions = map[string]bool{"ENV": true, "ARG": true, "LABEL": true, "EXPOSE": true, "WORKDIR": true, "USER": true, "CMD": true, "ENTRYPOINT": true,
	"HEALTHCHECK": true, "STOPSIGNAL": true, "MAINTAINER": true}

// readImage reads the Dockerfile's last stage as committed (row NG-S3):
// the base image itself, copies of the build context, no command that
// changes a file and no ignore file; then the bind mounts.
func readImage(cs *composeService, spec *gwSpec, sources map[string][]byte) (out imageRead, reason string) {
	if spec.targetGiven {
		return out, "a build target"
	}
	if cs.dockerfile != "" {
		src, ok := sources[cs.dockerfile]
		if !ok {
			return out, "no Dockerfile"
		}
		for _, p := range ignoreFiles(cs) {
			if _, ok := sources[p]; ok {
				return out, p
			}
		}
		workdir, command := "/", false
		for _, l := range finalStage(dockerLines(src)) {
			instruction, rest, _ := strings.Cut(l, " ")
			instruction, rest = strings.ToUpper(instruction), strings.TrimSpace(rest)
			stop := func() (imageRead, string) { return out, instruction + " " + rest + " (" + cs.dockerfile + ")" }
			switch {
			case instruction == "COPY" || instruction == "ADD":
				words := dockerWords(rest)
				if len(words) > 1 && words[0] == "/bin/sh" {
					words = splitWords(rest)
				}
				var args []string
				stage := false
				for _, w := range words {
					if !strings.HasPrefix(w, "--") {
						args = append(args, w)
						continue
					}
					switch flag, _, _ := strings.Cut(w, "="); flag {
					case "--from":
						stage = true
					case "--chown", "--chmod", "--link":
					default:
						return stop()
					}
				}
				if len(args) < 2 || deploy.Interpolated(rest) {
					return stop()
				}
				to := args[len(args)-1]
				folder := strings.HasSuffix(to, "/") || len(args) > 2
				if !strings.HasPrefix(to, "/") {
					to = path.Join(workdir, to)
				}
				to = path.Clean(to)
				if stage || instruction == "ADD" {
					// Files the repository does not hold: harmless only
					// where no other file and no configuration lies.
					if !strings.HasPrefix(to, "/tmp") && !strings.HasPrefix(to, "/usr/lib/nginx/modules") {
						return stop()
					}
					continue
				}
				for _, s := range args[:len(args)-1] {
					from, ok := deploy.ResolvePath(cs.context, s)
					if !ok || strings.ContainsAny(s, "*?[") {
						return stop()
					}
					switch _, isFile := sources[from]; {
					case isFile && folder:
						out.copies = append(out.copies, servedCopy{from, path.Join(to, path.Base(from))})
					case isFile || holds(sources, from):
						out.copies = append(out.copies, servedCopy{from, to})
					default:
						return stop()
					}
				}
			case instruction == "RUN":
				for _, step := range strings.Split(rest, "&&") {
					w := strings.Fields(step)
					if len(w) < 3 || strings.ContainsAny(step, "$`;|><*?") || !(w[0] == "chmod" && fileMode.MatchString(w[1]) || w[0] == "mkdir" && w[1] == "-p") {
						return stop()
					}
				}
			case !quietInstructions[instruction]:
				return stop()
			case instruction == "WORKDIR":
				if strings.HasPrefix(rest, "/") {
					workdir = path.Clean(rest)
				} else {
					workdir = path.Join(workdir, rest)
				}
			case instruction == "CMD":
				command = true
			case instruction == "ENTRYPOINT" && command:
				// readDockerStage drops a CMD written first.
				return stop()
			}
		}
	}
	defer func() {
		for _, c := range out.copies {
			if o := spec.overlay(c.to); o != "" && reason == "" {
				reason = o
			}
		}
	}()
	for _, m := range spec.volumes {
		from, ok := deploy.ResolvePath(cs.group.dir, m.source)
		if !m.bind || !ok || deploy.Interpolated(m.source) {
			if out.serves(m.target) || out.under(m.target) {
				return out, "the mount at " + m.target
			}
			continue
		}
		if _, isFile := sources[from]; !isFile && !holds(sources, from) {
			if out.serves(m.target) || out.under(m.target) {
				return out, "the mount at " + m.target
			}
			continue
		}
		var kept []servedCopy
		for _, c := range out.copies {
			if c.to != m.target && !strings.HasPrefix(c.to, m.target+"/") {
				kept = append(kept, c)
			}
		}
		if (imageRead{copies: kept}).serves(m.target) {
			// A mount inside a copied folder hides part of it.
			return out, "the mount at " + m.target
		}
		out.copies = append(kept, servedCopy{from, m.target})
	}
	return out, ""
}

// under reports a copy that lies at or below a container path.
func (i imageRead) under(p string) bool {
	for _, c := range i.copies {
		if c.to == p || strings.HasPrefix(c.to, strings.TrimSuffix(p, "/")+"/") {
			return true
		}
	}
	return false
}

// finalStage returns the instructions of the last stage, after its FROM.
// A last stage built from an earlier one has that stage's instructions,
// then its own.
func finalStage(lines []string) []string {
	stages := map[string][]string{}
	var cur []string
	name := ""
	for _, l := range lines {
		instruction, rest, _ := strings.Cut(l, " ")
		if !strings.EqualFold(instruction, "FROM") {
			cur = append(cur, l)
			continue
		}
		stages[name] = cur
		var base string
		base, name = stageNames(rest)
		cur = append([]string{}, stages[base]...)
	}
	return cur
}

func ignoreFiles(cs *composeService) []string {
	return []string{path.Join(cs.context, ".dockerignore"), cs.dockerfile + ".dockerignore"}
}

func holds(sources map[string][]byte, dir string) bool {
	for p := range sources {
		if dir == "." || strings.HasPrefix(p, dir+"/") {
			return true
		}
	}
	return false
}

// unreadPages names what keeps an nginx service's pages from being known
// (row NG-SU) with the files and folders of the repository it may hold: the
// ones it copies and mounts where the image is read, else its build context
// and mounts. nil when it holds none outside its configuration.
func unreadPages(cs *composeService, spec *gwSpec, reason string, sources map[string][]byte) map[string]any {
	var from []string
	add := func(p, to string) {
		if !within(to, "/etc/nginx") {
			from = appendUnique(from, p)
		}
	}
	image, unread := readImage(cs, spec, sources)
	if unread != "" {
		if cs.dockerfile != "" {
			add(cs.context, "/")
		}
		for _, m := range spec.volumes {
			if p, ok := deploy.ResolvePath(cs.group.dir, m.source); ok && m.bind {
				add(p, m.target)
			}
		}
	} else {
		for _, c := range image.copies {
			add(c.from, c.to)
		}
	}
	if len(from) == 0 {
		return nil
	}
	tag("NG-SU")
	sort.Strings(from)
	return map[string]any{"unread": reason, "from": anyStrings(from)}
}

// servedFiles states the static side of an nginx service (rows NG-S1 to
// NG-S4): nil when none of its locations serves a folder the repository's
// files are copied or mounted to.
func servedFiles(cs *composeService, spec *gwSpec, cf containerFiles, n nginxRead, f *files, sources map[string][]byte) map[string]any {
	if n.static.Unread != "" {
		return unreadPages(cs, spec, n.static.Unread, sources)
	}
	if len(n.static.Locations) == 0 {
		return nil
	}
	for _, p := range ignoreFiles(cs) {
		if f.read[p] == "" {
			f.read[p] = "config"
		}
	}
	image, reason := readImage(cs, spec, sources)
	if reason == "" && f.local != nil && cs.dockerfile != "" {
		for _, p := range ignoreFiles(cs) {
			if _, ok := f.local(p); ok {
				reason = p
			}
		}
	}
	var locations, copies, written []any
	roots := map[string]bool{}
	for _, l := range n.static.Locations {
		under := image
		if reason != "" {
			// What stops the reading is named only for a service whose
			// folder the repository fills.
			under = imageRead{}
			for cp, rp := range cf.files {
				under.copies = append(under.copies, servedCopy{rp, cp})
			}
		}
		if !under.under(l.Root) && !under.serves(l.Root) {
			continue
		}
		roots[l.Root] = true
		locations = append(locations, map[string]any{"location": l.Location, "config": l.Config, "root": l.Root, "index": anyStrings(l.Index)})
	}
	if len(locations) == 0 {
		return nil
	}
	tag("NG-S1")
	if reason != "" {
		return unreadPages(cs, spec, reason, sources)
	}
	tag("NG-S2")
	tag("NG-S3")
	inRoots := imageRead{}
	for r := range roots {
		inRoots.copies = append(inRoots.copies, servedCopy{"", r})
	}
	for _, c := range image.copies {
		if !inRoots.serves(c.to) && !inRoots.under(c.to) {
			continue
		}
		copies = append(copies, map[string]any{"from": c.from, "to": c.to})
	}
	var paths []string
	for p := range n.written {
		if inRoots.serves(p) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		tag("NG-S4")
		w := n.written[p]
		var from []string
		for _, o := range w.From {
			if rp, ok := cf.files[o]; ok {
				from = append(from, rp)
			} else {
				w.Unknown = true
			}
		}
		written = append(written, map[string]any{"path": p, "from": anyStrings(from), "unknown": w.Unknown})
	}
	if written == nil {
		written = []any{}
	}
	port, _ := strconv.Atoi(n.static.Port)
	published, unread := spec.publishes(n.static.Port, cs.pe)
	return map[string]any{"port": strconv.Itoa(port), "published": published, "port_unread": unread, "locations": locations, "copies": copies, "written": written}
}
