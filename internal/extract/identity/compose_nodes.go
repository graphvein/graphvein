package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/deploy"
)

// KindCompose is the node kind of one Compose service's identity facts:
// the files Compose loads together, the service's build folder, ports,
// gateway image, and its environment after Compose's precedence, reduced
// to what the secret classifier keeps.
const KindCompose = "compose_identity"

// gatewayImages are the official images of gateways (row SI-G4); a
// service built from one is a gateway whose routing a later reader reads.
var gatewayImages = map[string]string{"nginx": "nginx", "nginxinc/nginx-unprivileged": "nginx", "envoyproxy/envoy": "envoy", "envoy": "envoy",
	"traefik": "traefik", "haproxy": "haproxy", "caddy": "caddy", "httpd": "httpd"}

// GatewayImage returns the gateway family of an image name, or "".
func GatewayImage(image string) string {
	name, _, ok := deploy.ImageName(image)
	if !ok {
		return ""
	}
	return gatewayImages[deploy.OfficialImage(name)]
}

// composeService is one merged service with everything the node states.
type composeService struct {
	group      composeGroup
	m          *mergedService
	pe         projectEnv
	context    string // resolved build context, "" when none
	dockerfile string // resolved Dockerfile path, "" when none
	dfDotenv   string // the .env the dockerfile path was interpolated from
	dfVars     []string
	folder     string
	folderRule string
	mounts     []string // folders with code its container mounts (codeMounts)
	worksIn    string   // the mounted folder its working_dir is
	ignoredEnv []string // env files the build context's .dockerignore leaves out
}

// composeServices reads every group, resolving build paths.
func composeServices(sources map[string][]byte, named map[string]bool, f *files) []*composeService {
	var out []*composeService
	for _, g := range composeGroups(sources, named) {
		merged, ok := mergeGroup(g, sources)
		if !ok {
			tag("CE-U/refused")
			continue
		}
		pe := readProjectEnv(f, g.dir, false)
		var group []*composeService
		for _, m := range merged {
			cs := &composeService{group: g, m: m, pe: pe}
			if m.buildGiven {
				cv := interpolate(m.context, pe.lookup)
				if len(cv.shell) == 0 && !cv.failed && len(cv.local) == 0 {
					if ctx, ok := deploy.ResolvePath(path.Dir(m.contextFile), cv.text); ok {
						cs.context = ctx
						df := "Dockerfile"
						var dv val
						if m.dockerfileWritten {
							dv = interpolate(m.dockerfile, pe.lookup)
							df = dv.text
						}
						if len(dv.shell) == 0 && !dv.failed && len(dv.local) == 0 {
							if p, ok := deploy.ResolvePath(ctx, df); ok {
								cs.dockerfile = p
								cs.dfDotenv = dv.dotenv
								cs.dfVars = appendUnique(append([]string{}, cv.dotenvVars...), dv.dotenvVars...)
								if cs.dfDotenv == "" {
									cs.dfDotenv = cv.dotenv
								}
							}
						}
					}
				}
			}
			group = append(group, cs)
		}
		// Service folders: the build context when no other service of the
		// group builds from the same context; else the folder of the
		// service's Dockerfile (SI-V7) when that is unique in the group.
		contexts := map[string]int{}
		for _, cs := range group {
			if cs.context != "" {
				contexts[cs.context]++
			}
		}
		dfDirs := map[string]int{}
		for _, cs := range group {
			if cs.context != "" && contexts[cs.context] > 1 && cs.dockerfile != "" {
				dfDirs[path.Dir(cs.dockerfile)]++
			}
		}
		for _, cs := range group {
			switch {
			case cs.context == "":
			case contexts[cs.context] == 1:
				cs.folder, cs.folderRule = cs.context, "context"
				tag("SI-folder/context")
			case cs.dockerfile != "" && dfDirs[path.Dir(cs.dockerfile)] == 1:
				cs.folder, cs.folderRule = path.Dir(cs.dockerfile), "dockerfile"
				tag("SI-folder/dockerfile")
			default:
				tag("SI-folder/none")
			}
		}
		out = append(out, group...)
	}
	return out
}

// composeNode builds a service's compose_identity node.
func composeNode(cs *composeService, f *files, sources map[string][]byte, known map[string]bool) (contract.Node, bool) {
	m := cs.m
	real := evalService(m, cs.pe, f, false)
	peExample := readProjectEnv(f, cs.group.dir, true)
	example := evalService(m, peExample, f, true)
	imageEnv, imageFile, baseImage := dockerfileEnv(cs.dockerfile, sources)
	attrs := map[string]any{
		"service":     m.name,
		"files":       anyStrings(cs.group.files),
		"project_dir": cs.group.dir,
		"image":       nil, "image_name": nil, "image_tag": nil,
		"gateway":          nil,
		"build_context":    nil,
		"build_dockerfile": nil, "build_dockerfile_dotenv": nil,
		"folder": nil, "folder_rule": nil,
		"ports":        anyStrings(m.ports),
		"ports_unread": m.portsUnread,
		// Published ports ("<host>:<container>") and network_mode are read
		// by the local host rows (SI-14, SI-15).
		"published_ports": anyStrings(m.published),
		"network_mode":    nil,
		"dockerfile_env":  nil,
	}
	attrs["image_dotenv"], attrs["image_name_sha256"], attrs["image_tag_sha256"] = nil, nil, nil
	attrs["image_dotenv_vars"] = []any{}
	if m.networkMode != "" {
		attrs["network_mode"] = m.networkMode
	}
	if m.extends != "" {
		// Row CE-U: what the service inherits is not read; that it does is
		// stated, so nobody takes the folder of the extended service for
		// one service's (ADR 0116, row RS-4).
		attrs["extends"] = m.extends
		if m.extendsFile != "" {
			attrs["extends_file"] = m.extendsFile
		}
		if m.extendsUnread {
			attrs["extends_file_unread"] = true
		}
	}
	if m.image != "" {
		attrs["image"] = m.image
		if !deploy.Interpolated(m.image) {
			if name, imageTag, ok := deploy.ImageName(m.image); ok {
				attrs["image_name"] = name
				if imageTag != "" {
					attrs["image_tag"] = imageTag
				}
				if g := gatewayImages[deploy.OfficialImage(name)]; g != "" {
					attrs["gateway"] = g
					tag("SI-G4/image")
				}
			}
		} else {
			// An image interpolated from the committed `.env` is joined
			// to Kubernetes images by digest only: the interpolated name
			// and tag are values of the `.env` and are never stored.
			iv := interpolate(m.image, cs.pe.lookup)
			if name, imageTag, ok := deploy.ImageName(iv.text); ok && len(iv.shell) == 0 && !iv.failed && len(iv.local) == 0 && iv.secretRule == "" {
				attrs["image_name_sha256"] = digest(name)
				if imageTag != "" {
					attrs["image_tag_sha256"] = digest(imageTag)
				}
				if iv.dotenv != "" {
					attrs["image_dotenv"] = iv.dotenv
					attrs["image_dotenv_vars"] = anyStrings(iv.dotenvVars)
				}
				if g := gatewayImages[deploy.OfficialImage(name)]; g != "" {
					attrs["gateway"] = g
					tag("SI-G4/image")
				}
			}
		}
	}
	// A service built from a Dockerfile whose base image is a gateway's
	// official image is a gateway too (robot-shop's web: FROM nginx).
	if attrs["gateway"] == nil && baseImage != "" {
		if name, _, ok := deploy.ImageName(baseImage); ok {
			if g := gatewayImages[deploy.OfficialImage(name)]; g != "" {
				attrs["gateway"] = g
				tag("SI-G4/dockerfile")
			}
		}
	}
	if cs.context != "" {
		attrs["build_context"] = cs.context
	}
	if cs.dockerfile != "" {
		attrs["build_dockerfile"] = cs.dockerfile
		if cs.dfDotenv != "" {
			attrs["build_dockerfile_dotenv"] = cs.dfDotenv
		}
	}
	if cs.folder != "" {
		attrs["folder"], attrs["folder_rule"] = cs.folder, cs.folderRule
	}
	attrs["build_dotenv_vars"] = anyStrings(cs.dfVars)
	// Interpolated ports are read from the committed `.env` (SI-V8 names
	// their variables); one that needs the shell or a local file is unread.
	ports := append([]string{}, m.ports...)
	var portVars []any
	for _, raw := range m.portsInterpolated {
		pv := interpolate(raw, cs.pe.lookup)
		target := deploy.PortTarget(pv.text)
		if len(pv.shell) > 0 || pv.failed || len(pv.local) > 0 || target == "" || deploy.Interpolated(target) {
			attrs["ports_unread"] = true
			continue
		}
		ports = append(ports, target)
		portVars = append(portVars, map[string]any{"port": target, "dotenv": pv.dotenv, "vars": anyStrings(pv.dotenvVars)})
	}
	attrs["ports"] = anyStrings(ports)
	if portVars == nil {
		portVars = []any{}
	}
	if m.publishedUnread {
		attrs["published_ports_unread"] = true
	}
	if len(cs.mounts) > 0 {
		attrs["mounts"] = anyStrings(cs.mounts)
		if cs.worksIn != "" {
			attrs["works_in"] = cs.worksIn
		}
	}
	if len(cs.ignoredEnv) > 0 {
		attrs["ignored_env_files"] = anyStrings(cs.ignoredEnv)
	}
	if m.containerName != "" {
		attrs["container_name"] = m.containerName
	}
	attrs["ports_dotenv"] = portVars
	if imageFile != "" {
		attrs["dockerfile_env"] = imageFile
	}
	dotenv := cs.pe.file
	attrs["dotenv"] = map[string]any{"path": dotenv.path, "state": dotenv.origin, "templates": anyStrings(dotenv.templates)}
	var envFiles []any
	for _, st := range real.files {
		entry := map[string]any{"as_written": st.asWritten, "path": nil, "required": st.required, "state": st.origin, "line": st.line, "file": st.file,
			"templates": anyStrings(st.templates), "format_refused": st.unsupportedFormat, "path_unresolved": st.pathFromShell}
		if st.path != "" {
			entry["path"] = st.path
		}
		switch st.origin {
		case originCommitted:
			tag("CE-3")
		case originLocal:
			tag("CE-19")
		case originAbsent:
			if st.required {
				tag("CE-6")
			} else {
				tag("CE-7")
			}
		}
		if st.unsupportedFormat {
			tag("CE-18")
		}
		envFiles = append(envFiles, entry)
	}
	if envFiles == nil {
		envFiles = []any{}
	}
	attrs["env_files"] = envFiles
	attrs["env_files_unread"] = m.envFileUnread
	attrs["blocked_by"] = anyStrings(real.blocked)

	// The resolved environment: one entry per key, Compose's layers first,
	// then the image's ENV for keys Compose sets nowhere.
	names := make([]string, 0, len(real.entries))
	for k := range real.entries {
		names = append(names, k)
	}
	sort.Strings(names)
	var env []any
	for _, k := range names {
		env = append(env, entryAttrs(real.entries[k], known))
	}
	if len(real.blocked) == 0 {
		for _, e := range imageEnv {
			if _, set := real.entries[e.name]; set {
				continue
			}
			tag("CE-17")
			env = append(env, entryAttrs(e, known))
		}
	}
	if env == nil {
		env = []any{}
	}
	attrs["env"] = env

	// Examples: keys the real files leave unknown that the templates
	// standing for absent files resolve (SI-12).
	var examples []any
	exNames := make([]string, 0, len(example.entries))
	for k := range example.entries {
		exNames = append(exNames, k)
	}
	sort.Strings(exNames)
	for _, k := range exNames {
		ex := example.entries[k]
		if r, ok := real.entries[k]; ok && usable(r) {
			continue
		}
		if !usable(ex) {
			continue
		}
		e := *ex
		if e.layer != layerEnvironment {
			e.v.example = appendUnique(e.v.example, example.usedTemplate...)
		}
		if len(e.v.example) == 0 {
			continue
		}
		tag("SI-12/example")
		examples = append(examples, entryAttrs(&e, known))
	}
	if examples == nil {
		examples = []any{}
	}
	attrs["examples"] = examples

	identity, err := contract.Identity(KindCompose, m.file, m.name)
	if err != nil {
		return contract.Node{}, false
	}
	data, _ := json.Marshal(attrs)
	span := contract.Span{StartLine: m.line, EndLine: m.endLine}
	return contract.Node{Type: "node", Identity: identity, Kind: KindCompose, Level: 3, Name: m.name, QualifiedName: m.name,
		File: m.file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs}, true
}

// usable reports an entry whose value is known: set, from files read,
// not failing Compose and not overridable by a file the reader could not
// read.
func usable(e *envEntry) bool {
	return e.set && len(e.v.shell) == 0 && !e.v.failed && !e.uncertain
}

// entryAttrs states one environment entry: name, layer, source file and
// line, and the classified value; never the raw value.
func entryAttrs(e *envEntry, known map[string]bool) map[string]any {
	out := map[string]any{"name": e.name, "layer": e.layer, "file": e.file, "line": e.line, "bare": e.bare, "set": e.set,
		"value": nil, "withheld": nil, "dotenv": nil, "shell": anyStrings(e.v.shell), "local": anyStrings(e.v.local),
		"example": anyStrings(e.v.example), "failed": e.v.failed, "uncertain": e.uncertain}
	out["dotenv_vars"] = anyStrings(e.v.dotenvVars)
	if e.v.dotenv != "" {
		out["dotenv"] = e.v.dotenv
	}
	switch e.layer {
	case layerEnvironment:
		if e.bare {
			tag("CE-2")
		} else {
			tag("CE-1")
		}
	case layerEnvFile:
		if e.bare {
			tag("CE-8")
		}
	}
	if len(e.v.shell) > 0 {
		tag("CE-13/shell")
	}
	if e.v.failed {
		tag("CE-16/failed")
	}
	if !e.set || e.v.failed {
		return out
	}
	if e.layer == layerImage && e.v.secretRule == withheldSubstitution {
		out["value"], out["withheld"] = map[string]any{"kind": "other"}, withheldSubstitution
		return out
	}
	value, withheld := storedValue(e.name, e.v, known)
	if withheld != nil && withheld != withheldShape && withheld != withheldUnnamed {
		tag("CE-20")
	}
	out["value"], out["withheld"] = value, withheld
	return out
}

// dockerfileEnv reads the ENV instructions that apply to a Dockerfile's
// final stage: those of the final stage and of the earlier stages it
// builds FROM, in order (row CE-17).
func dockerfileEnv(file string, sources map[string][]byte) ([]*envEntry, string, string) {
	src, ok := sources[file]
	if file == "" || !ok {
		return nil, "", ""
	}
	stages, err := deploy.DockerfileEnv(src)
	if err != nil || len(stages) == 0 {
		return nil, "", ""
	}
	chain := []int{len(stages) - 1}
	for {
		cur := stages[chain[0]]
		if cur.FromStage == "" {
			break
		}
		found := -1
		for i := chain[0] - 1; i >= 0; i-- {
			if equalFold(stages[i].Alias, cur.FromStage) {
				found = i
				break
			}
		}
		if found < 0 {
			break
		}
		chain = append([]int{found}, chain...)
	}
	byName := map[string]*envEntry{}
	var order []string
	for _, i := range chain {
		for _, e := range stages[i].Env {
			en := &envEntry{name: e.Key, layer: layerImage, file: file, line: e.Line, set: true, v: val{text: e.Value}}
			if deploy.Interpolated(e.Value) || containsDollar(e.Value) {
				en.v.secretRule = withheldSubstitution
			}
			if _, seen := byName[e.Key]; !seen {
				order = append(order, e.Key)
			}
			byName[e.Key] = en
		}
	}
	sort.Strings(order)
	out := make([]*envEntry, 0, len(order))
	for _, k := range order {
		out = append(out, byName[k])
	}
	return out, file, stages[chain[0]].Image
}

func containsDollar(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '$' {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if 'A' <= x && x <= 'Z' {
			x += 'a' - 'A'
		}
		if 'A' <= y && y <= 'Z' {
			y += 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

// digest is the SHA-256 of a string, hex encoded: how an interpolated
// image reference is stored.
func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
