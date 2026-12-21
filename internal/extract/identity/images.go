package identity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/shellcmd"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"go.yaml.in/yaml/v3"
)

// Image to folder joins (rows KS-6 and KS-19 to KS-22 of
// docs/extract/service-identity.md; SI-V17 as widened by the developer on
// 2026-12-15): a Kubernetes workload's image is joined to the folder the
// repository builds it from when one source builds it: a Compose service
// that builds and names it (row KS-6), an artifact of a skaffold.yaml
// (KS-19) or a `docker build` command of a committed shell script or
// Makefile recipe (KS-20). Image references are compared by repository as
// the image reference grammar normalises them (KS-21). A build folder that
// is the repository root or holds another service's folder joins nothing
// (KS-22). Every join names
// its source, and every link through it names SI-V17.

// KindImageBuild is the node kind of one image a skaffold.yaml artifact or
// a docker build command builds from a folder of the repository.
const KindImageBuild = "image_build"

// Image build sources.
const (
	BuildSourceSkaffold = "skaffold"
	BuildSourceScript   = "build_script"
)

// ImageRef is an image reference normalised as the reference grammar
// (distribution/reference) and the container runtime that pulls it read
// it: the repository with its registry ("docker.io/library/nginx") and the
// tag ("latest" when none is written).
type ImageRef struct {
	Repository string
	Tag        string
}

var (
	pathComponent = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	domainPart    = regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?)(?:\.(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?))*(?::[0-9]+)?$`)
	tagPattern    = regexp.MustCompile(`^[\w][\w.-]{0,127}$`)
)

// NormalizeImage reads an image reference (row KS-21). ok is false for a
// reference the grammar refuses, one with a digest (the join compares
// repositories and tags only), and one the shell or Compose would change
// (`$`).
func NormalizeImage(ref string) (ImageRef, bool) {
	if ref == "" || strings.ContainsAny(ref, "$ \t\r\n@") || len(ref) > 255+129 {
		return ImageRef{}, false
	}
	name, tag := ref, ""
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		name, tag = ref[:i], ref[i+1:]
		if !tagPattern.MatchString(tag) {
			return ImageRef{}, false
		}
	}
	if name == "" || len(name) > 255 {
		return ImageRef{}, false
	}
	domain, remote := "docker.io", name
	if i := strings.Index(name, "/"); i >= 0 {
		first := name[:i]
		if strings.ContainsAny(first, ".:") || first == "localhost" || strings.ToLower(first) != first {
			domain, remote = first, name[i+1:]
			if !domainPart.MatchString(domain) {
				return ImageRef{}, false
			}
		}
	}
	if domain == "index.docker.io" {
		domain = "docker.io"
	}
	for _, c := range strings.Split(remote, "/") {
		if !pathComponent.MatchString(c) {
			return ImageRef{}, false
		}
	}
	if domain == "docker.io" && !strings.Contains(remote, "/") {
		remote = "library/" + remote
	}
	if tag == "" {
		tag = "latest"
	}
	return ImageRef{Repository: domain + "/" + remote, Tag: tag}, true
}

// imageBuild is one build the readers found, before it is stored.
type imageBuild struct {
	image, folder, source, file string
	line                        int
	ref                         ImageRef
	// anyTag reports a builder that tags the image itself and rewrites the
	// manifests that name its repository (skaffold).
	anyTag bool
	// unread names the form that stops the join ("" when read).
	unread string
}

// skaffoldVersions are the skaffold.yaml apiVersions whose Artifact has
// `image` and `context` (default ".") with the docker builder (the audit
// of the skaffold schemas, docs/extract/service-identity.md row KS-19).
var skaffoldVersions = func() map[string]bool {
	out := map[string]bool{"skaffold/v1": true, "skaffold/v3alpha1": true, "skaffold/v3": true}
	for i := 5; i <= 17; i++ {
		out[fmt.Sprintf("skaffold/v1beta%d", i)] = true
	}
	for i := 1; i <= 4; i++ {
		out[fmt.Sprintf("skaffold/v2alpha%d", i)] = true
	}
	for i := 1; i <= 29; i++ {
		out[fmt.Sprintf("skaffold/v2beta%d", i)] = true
	}
	for i := 1; i <= 14; i++ {
		out[fmt.Sprintf("skaffold/v4beta%d", i)] = true
	}
	return out
}()

// SkaffoldVersions lists the audited apiVersions (sorted), for the table
// test.
func SkaffoldVersions() []string {
	var out []string
	for v := range skaffoldVersions {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// skaffoldBuilders are the Artifact builder keys of the audited schemas;
// only docker (written, or no builder key: skaffold's default) builds
// from the context folder by a Dockerfile, the others are refused.
var skaffoldBuilders = []string{"bazel", "buildpack", "buildpacks", "custom", "docker", "jib", "jibGradle", "jibMaven", "kaniko", "ko", "plugin"}

// SkaffoldBuilders lists the builder keys the reader knows.
func SkaffoldBuilders() []string { return append([]string(nil), skaffoldBuilders...) }

// skaffoldFile reports the default config names: skaffold runs from the
// folder that holds the file, which is where a relative context starts.
func skaffoldFile(p string) bool {
	b := path.Base(p)
	return b == "skaffold.yaml" || b == "skaffold.yml"
}

// skaffoldBuilds reads the build artifacts of every config document of a
// skaffold.yaml (row KS-19).
func skaffoldBuilds(file string, src []byte, dirs map[string]bool) []imageBuild {
	docs, err := readYAMLDocs(src)
	if err != nil {
		return nil
	}
	var out []imageBuild
	dir := path.Dir(file)
	for _, root := range docs {
		api := str(get(root, "apiVersion"))
		if !strings.HasPrefix(api, "skaffold/") || str(get(root, "kind")) != "Config" {
			continue
		}
		unreadAll := ""
		switch {
		case !skaffoldVersions[api]:
			unreadAll = "apiVersion " + api + " is not read"
		case profilesChangeBuild(get(root, "profiles")):
			unreadAll = "a profile changes the build"
		}
		for _, a := range items(path2(root, "build", "artifacts")) {
			image := str(get(a, "image"))
			b := imageBuild{image: image, source: BuildSourceSkaffold, file: file, line: lineOfNode(a), anyTag: true, unread: unreadAll}
			if image == "" {
				continue
			}
			if b.unread == "" {
				for _, k := range skaffoldBuilders {
					if get(a, k) != nil && k != "docker" {
						b.unread = "builder " + k + " is not read"
						break
					}
				}
			}
			ctx := "."
			if c := get(a, "context"); c != nil {
				ctx = str(c)
			}
			if b.unread == "" {
				b.folder, b.unread = contextFolder(dir, ctx, dirs)
			}
			if b.unread == "" {
				if d := get(a, "docker"); d != nil {
					if df := get(d, "dockerfile"); df != nil {
						// The Dockerfile is relative to the context
						// (DockerArtifact.dockerfile of every audited
						// schema).
						b.unread = dockerfileOutside(path.Join(b.folder, str(df)), str(df), b.folder)
					}
				}
			}
			if b.unread == "" {
				ref, ok := NormalizeImage(image)
				if !ok || strings.Contains(image, ":") && strings.LastIndex(image, ":") > strings.LastIndex(image, "/") {
					// skaffold's artifact image is a repository; a tag
					// there is refused by skaffold.
					b.unread = "image name not read"
				} else {
					b.ref = ref
				}
			}
			out = append(out, b)
		}
	}
	return out
}

// profilesChangeBuild reports a profile that sets `build` or patches a
// path under `/build`: skaffold may activate it on its own (activation by
// environment, context or command), so the artifacts are not known.
func profilesChangeBuild(profiles *yaml.Node) bool {
	for _, p := range items(profiles) {
		if get(p, "build") != nil {
			return true
		}
		for _, patch := range items(get(p, "patches")) {
			if strings.HasPrefix(str(get(patch, "path")), "/build") {
				return true
			}
		}
	}
	return false
}

// contextFolder resolves a relative build context against the working
// folder: "" with a reason when it leaves the repository, expands, is a
// URL or names no folder of the repository.
func contextFolder(dir, ctx string, dirs map[string]bool) (string, string) {
	switch {
	case ctx == "" || ctx == "-" || strings.Contains(ctx, "://") || strings.HasPrefix(ctx, "git@") || strings.ContainsAny(ctx, "$`*?[{~"):
		return "", "context " + ctx + " is not a folder"
	case path.IsAbs(ctx):
		return "", "context " + ctx + " is an absolute path"
	}
	folder := path.Clean(path.Join(dir, ctx))
	if folder == ".." || strings.HasPrefix(folder, "../") {
		return "", "context " + ctx + " leaves the repository"
	}
	if !dirs[folder] {
		return "", "context " + ctx + " names no folder of the repository"
	}
	return folder, ""
}

// dockerfileOutside refuses a Dockerfile (resolved to the repository
// path p, written as written) that is not in the top folder of the build
// context folder: a Dockerfile elsewhere (a subfolder, or beside other
// services' folders) says the context holds more than the one service, and
// which of its folders the image's code comes from needs the Dockerfile's
// COPY sources, which no row reads (rows KS-19, KS-20).
func dockerfileOutside(p, written, folder string) string {
	switch {
	case written == "" || strings.ContainsAny(written, "$`*?[{~"):
		return "a Dockerfile " + written + " that is not a literal path"
	case path.IsAbs(written):
		return "the Dockerfile " + written + " is an absolute path"
	case path.Dir(path.Clean(p)) != folder:
		return "the Dockerfile " + written + " is not in the top folder of the context " + folder
	}
	return ""
}

func lineOfNode(n *yaml.Node) int {
	if n == nil {
		return 0
	}
	return n.Line
}

// readYAMLDocs decodes every document of a YAML stream to its root
// mapping.
func readYAMLDocs(src []byte) ([]*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var out []*yaml.Node
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
		root := resolve(&doc)
		if root.Kind == yaml.DocumentNode && len(root.Content) == 1 {
			root = resolve(root.Content[0])
		}
		if root != nil && root.Kind == yaml.MappingNode {
			out = append(out, root)
		}
	}
}

// dockerBuildValueOptions and dockerBuildFlags are the options of
// `docker build` (docker/cli v29.10.1, cli/command/image/build.go) and
// `docker buildx build` (docker/buildx v0.39.1, commands/build.go, with
// the persistent --builder) that take a value, and the boolean ones; a
// command with any other option is refused (row KS-20).
var dockerBuildValueOptions = map[string]bool{
	"--add-host": true, "--allow": true, "--annotation": true, "--attest": true, "--build-arg": true, "--build-context": true, "--builder": true,
	"--cache-from": true, "--cache-to": true, "--call": true, "--cgroup-parent": true, "--cpu-period": true, "--cpu-quota": true, "--cpu-shares": true, "-c": true,
	"--cpuset-cpus": true, "--cpuset-mems": true, "--file": true, "-f": true, "--iidfile": true, "--isolation": true, "--label": true,
	"--memory": true, "-m": true, "--memory-swap": true, "--metadata-file": true, "--network": true, "--no-cache-filter": true, "--output": true, "-o": true,
	"--platform": true, "--policy": true, "--print": true, "--progress": true, "--provenance": true, "--resource": true, "--sbom": true, "--secret": true,
	"--security-opt": true, "--shm-size": true, "--ssh": true, "--tag": true, "-t": true, "--target": true, "--ulimit": true,
}

var dockerBuildFlags = map[string]bool{
	"--check": true, "--compress": true, "--disable-content-trust": true, "--force-rm": true, "--load": true, "--no-cache": true, "--pull": true,
	"--push": true, "--quiet": true, "-q": true, "--rm": true, "--squash": true,
}

// DockerBuildOptions lists the audited options (value options, then
// flags), for the table test.
func DockerBuildOptions() (values, flags []string) {
	for k := range dockerBuildValueOptions {
		values = append(values, k)
	}
	for k := range dockerBuildFlags {
		flags = append(flags, k)
	}
	sort.Strings(values)
	sort.Strings(flags)
	return values, flags
}

// buildCommand recognises `docker build`, `docker image build`, `docker
// builder build`, `docker buildx build` (and its alias `b`) after shell
// assignments; it returns the words after the subcommand.
func buildCommand(words []shellcmd.Word) ([]shellcmd.Word, bool) {
	for len(words) > 0 && !words[0].Expands && shellAssignment(words[0].Text) {
		words = words[1:]
	}
	if len(words) < 2 || words[0].Expands || words[0].Text != "docker" {
		return nil, false
	}
	switch {
	case words[1].Text == "build" && !words[1].Expands:
		return words[2:], true
	case len(words) >= 3 && (words[1].Text == "image" || words[1].Text == "builder") && words[2].Text == "build":
		return words[3:], true
	case len(words) >= 3 && words[1].Text == "buildx" && (words[2].Text == "build" || words[2].Text == "b"):
		return words[3:], true
	}
	return nil, false
}

func shellAssignment(w string) bool {
	i := strings.IndexByte(w, '=')
	if i <= 0 {
		return false
	}
	for j, c := range w[:i] {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || j > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// dockerBuilds reads one command's `docker build` (row KS-20): the tags
// and the one context argument. A command whose working folder is lost,
// whose candidate working folders disagree, or that uses an option the
// audit does not list gives a refused build per literal tag.
func dockerBuilds(c shellcmd.Command, dirs map[string]bool) []imageBuild {
	args, ok := buildCommand(c.Words)
	if !ok {
		return nil
	}
	var tags, expanded []string
	var positional []shellcmd.Word
	unread := ""
	var dockerfile *shellcmd.Word
	for i := 0; i < len(args); i++ {
		w := args[i]
		if w.Expands && !strings.HasPrefix(w.Text, "-") {
			positional = append(positional, w)
			continue
		}
		text := w.Text
		if !strings.HasPrefix(text, "-") || text == "-" {
			positional = append(positional, w)
			continue
		}
		if text == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		name, value, inline := strings.Cut(text, "=")
		if !inline && !strings.HasPrefix(text, "--") && len(text) > 2 {
			// A short option with its value attached (`-tname`).
			name, value, inline = text[:2], text[2:], true
		}
		switch {
		case dockerBuildValueOptions[name]:
			if !inline {
				if i+1 >= len(args) {
					unread = "option " + name + " has no value"
					continue
				}
				i++
				value = args[i].Text
				if (name == "-t" || name == "--tag") && args[i].Expands {
					expanded = append(expanded, value)
					continue
				}
			}
			if name == "-f" || name == "--file" {
				df := shellcmd.Word{Text: value, Expands: w.Expands}
				if !inline {
					df.Expands = args[i].Expands
				}
				dockerfile = &df
			}
			if name == "-t" || name == "--tag" {
				if inline && w.Expands {
					expanded = append(expanded, value)
					continue
				}
				tags = append(tags, value)
			}
		case dockerBuildFlags[name]:
		default:
			unread = "option " + name + " is not read"
		}
	}
	if len(tags) == 0 && len(expanded) == 0 {
		return nil
	}
	folder := ""
	switch {
	case unread != "":
	case c.Lost:
		unread = "the working folder is not known (a directory change the reading cannot follow)"
	case len(positional) != 1:
		unread = "not one context argument"
	case positional[0].Expands:
		unread = "a context the shell expands"
	default:
		found := map[string]bool{}
		reason := ""
		for _, base := range c.Bases {
			f, why := contextFolder(path.Join(base, c.Cwd), positional[0].Text, dirs)
			if f != "" && dockerfile != nil {
				// docker/cli GetContextFromLocalDir: a -f/--file path is
				// relative to the working folder, not to the context.
				switch {
				case dockerfile.Expands:
					why = "a Dockerfile the shell expands"
				case dockerfile.Text == "-" || dockerfile.Text == "":
					why = "a Dockerfile read from standard input"
				case path.IsAbs(dockerfile.Text):
					why = "the Dockerfile " + dockerfile.Text + " is an absolute path"
				default:
					why = dockerfileOutside(path.Join(base, c.Cwd, dockerfile.Text), dockerfile.Text, f)
				}
				if why != "" {
					f = ""
				}
			}
			if f != "" {
				found[f] = true
			} else {
				reason = why
			}
		}
		switch len(found) {
		case 0:
			unread = reason
		case 1:
			for f := range found {
				folder = f
			}
		default:
			unread = "the context names a different folder from each working folder the script may run in"
		}
	}
	var out []imageBuild
	for _, t := range tags {
		b := imageBuild{image: t, folder: folder, source: BuildSourceScript, file: c.File, line: c.Line, unread: unread}
		if b.unread == "" {
			if ref, ok := NormalizeImage(t); ok {
				b.ref = ref
			} else {
				b.unread = "image name not read"
			}
		}
		out = append(out, b)
	}
	for _, t := range expanded {
		out = append(out, imageBuild{image: t, source: BuildSourceScript, file: c.File, line: c.Line, unread: "a tag the shell expands"})
	}
	return out
}

// repositoryDirs are the folders that hold a retained file.
func repositoryDirs(sources map[string][]byte) map[string]bool {
	dirs := map[string]bool{".": true}
	for p := range sources {
		for d := path.Dir(p); d != "." && d != "/" && !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	return dirs
}

// imageBuildNodes reads the skaffold.yaml artifacts and the docker build
// commands of committed shell scripts and Makefile recipes.
func imageBuildNodes(sources map[string][]byte) []contract.Node {
	var files []string
	for p := range sources {
		files = append(files, p)
	}
	sort.Strings(files)
	var dirs map[string]bool
	var builds []imageBuild
	for _, file := range files {
		base := path.Base(file)
		src := sources[file]
		switch {
		case skaffoldFile(file):
			if dirs == nil {
				dirs = repositoryDirs(sources)
			}
			tag("KS-19")
			builds = append(builds, skaffoldBuilds(file, src, dirs)...)
		case strings.HasSuffix(base, ".sh") || base == "Makefile" || base == "makefile" || base == "GNUmakefile" || strings.HasSuffix(base, ".mk"):
			if !strings.Contains(string(src), "docker") || !strings.Contains(string(src), "build") {
				continue
			}
			if dirs == nil {
				dirs = repositoryDirs(sources)
			}
			text := strings.ReplaceAll(string(src), "\r\n", "\n")
			dir := path.Dir(file)
			var cmds []shellcmd.Command
			if strings.HasSuffix(base, ".sh") {
				cmds = shellcmd.Commands(file, []string{dir, "."}, text)
			} else {
				cmds = shellcmd.MakefileCommands(file, []string{dir}, text)
			}
			for _, c := range cmds {
				found := dockerBuilds(c, dirs)
				if len(found) > 0 {
					tag("KS-20")
				}
				builds = append(builds, found...)
			}
		}
	}
	var out []contract.Node
	seen := map[string]bool{}
	for _, b := range builds {
		attrs := map[string]any{"image": b.image, "repository": nil, "tag": nil, "folder": nil, "source": b.source, "line": b.line, "unread": nil}
		if b.unread != "" {
			attrs["unread"] = b.unread
		} else {
			tag("KS-21")
			attrs["repository"], attrs["folder"] = b.ref.Repository, b.folder
			if !b.anyTag {
				attrs["tag"] = b.ref.Tag
			}
		}
		qualified := fmt.Sprintf("build %s:%d", b.image, b.line)
		if seen[b.file+"\x00"+qualified] {
			continue
		}
		seen[b.file+"\x00"+qualified] = true
		span := contract.Span{StartLine: b.line, EndLine: b.line}
		data, _ := json.Marshal(attrs)
		out = append(out, contract.Node{Type: "node", Kind: KindImageBuild, Level: 3, Identity: facts.ID(KindImageBuild, b.file, qualified),
			Name: "build " + b.image, QualifiedName: qualified, File: b.file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs})
	}
	return out
}

// buildView is one stored, read image_build.
type buildView struct {
	repository, tag, folder, source, file string
	line                                  int
}

// sourceText is the <source> of SI-V17: the file and line of a skaffold
// artifact or a build command.
func (b buildView) sourceText() string {
	return fmt.Sprintf("%s line %d", b.file, b.line)
}
