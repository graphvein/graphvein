package identity

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/shellcmd"
)

// TestNormalizeImage checks row KS-21 on the image reference grammar's
// own examples.
func TestNormalizeImage(t *testing.T) {
	cases := []struct {
		in         string
		repository string
		tag        string
		ok         bool
	}{
		{"nginx", "docker.io/library/nginx", "latest", true},
		{"nginx:1.27", "docker.io/library/nginx", "1.27", true},
		{"docker.io/library/nginx", "docker.io/library/nginx", "latest", true},
		{"index.docker.io/shopco/app:2", "docker.io/shopco/app", "2", true},
		{"shopco/app", "docker.io/shopco/app", "latest", true},
		{"localhost/app", "localhost/app", "latest", true},
		{"localhost:5000/team/app:v1", "localhost:5000/team/app", "v1", true},
		{"registry.example.internal/a/b/c", "registry.example.internal/a/b/c", "latest", true},
		{"Registry/app", "Registry/app", "latest", true},
		{"ghcr.io/org/app_name.x-y:1.0-rc", "ghcr.io/org/app_name.x-y", "1.0-rc", true},
		{"shopco/App", "", "", false},
		{"nginx@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "", "", false},
		{"shopco/app:$TAG", "", "", false},
		{"shopco//app", "", "", false},
		{"shopco/app:", "", "", false},
		{"", "", "", false},
		{"-app", "", "", false},
	}
	for _, c := range cases {
		r, ok := NormalizeImage(c.in)
		if ok != c.ok || r.Repository != c.repository || r.Tag != c.tag {
			t.Errorf("%q: %+v %v, want %s %s %v", c.in, r, ok, c.repository, c.tag, c.ok)
		}
	}
}

// TestDockerBuildForms checks the option and context forms of row KS-20.
func TestDockerBuildForms(t *testing.T) {
	dirs := map[string]bool{".": true, "svc": true, "deploy": true, "deploy/svc": true}
	cases := []struct {
		name, text string
		images     []string
		folder     string
		unread     string
	}{
		{"plain", "docker build -t team/svc:1 svc", []string{"team/svc:1"}, "svc", ""},
		{"tag forms", "docker build --tag=team/a -tteam/b --tag team/c -t=team/d svc", []string{"team/a", "team/b", "team/c", "team/d"}, "svc", ""},
		{"value options before the context", "docker build -f svc/Dockerfile --build-arg X=1 --platform linux/amd64 -t team/svc svc", []string{"team/svc"}, "svc", ""},
		{"buildx", "docker buildx build --push -t team/svc svc", []string{"team/svc"}, "svc", ""},
		{"image build", "docker image build -t team/svc svc", []string{"team/svc"}, "svc", ""},
		{"assignment prefix", "DOCKER_BUILDKIT=1 docker build -t team/svc svc", []string{"team/svc"}, "svc", ""},
		{"cd followed", "cd svc && docker build -t team/svc .", []string{"team/svc"}, "svc", ""},
		{"unknown option", "docker build --frob -t team/svc svc", []string{"team/svc"}, "", "option --frob is not read"},
		{"two contexts", "docker build -t team/svc svc deploy", []string{"team/svc"}, "", "not one context argument"},
		{"URL context", "docker build -t team/svc https://example.com/repo.git", []string{"team/svc"}, "", "context https://example.com/repo.git is not a folder"},
		{"stdin context", "docker build -t team/svc -", []string{"team/svc"}, "", "context - is not a folder"},
		{"expanded context", "docker build -t team/svc $DIR", []string{"team/svc"}, "", "a context the shell expands"},
		{"expanded tag", "docker build -t team/svc:$V svc", []string{"team/svc:$V"}, "", "a tag the shell expands"},
		{"lost cd", "cd \"$X\"; docker build -t team/svc svc", []string{"team/svc"}, "", "the working folder is not known (a directory change the reading cannot follow)"},
		{"missing folder", "docker build -t team/svc nowhere", []string{"team/svc"}, "", "context nowhere names no folder of the repository"},
		{"leaves the repository", "docker build -t team/svc ../x", []string{"team/svc"}, "", "context ../x leaves the repository"},
		{"Dockerfile beside the context's services", "docker build -f svc/Dockerfile -t team/svc .", []string{"team/svc"}, "", "the Dockerfile svc/Dockerfile is not in the top folder of the context ."},
		{"Dockerfile in a subfolder of the context", "docker build -f deploy/svc/Dockerfile -t team/svc deploy", []string{"team/svc"}, "", "the Dockerfile deploy/svc/Dockerfile is not in the top folder of the context deploy"},
		{"Dockerfile from the working folder", "cd svc && docker build --file=Dockerfile.prod -t team/svc .", []string{"team/svc"}, "svc", ""},
		{"Dockerfile from standard input", "docker build -f - -t team/svc svc", []string{"team/svc"}, "", "a Dockerfile read from standard input"},
		{"Dockerfile the shell expands", "docker build -f \"$DF\" -t team/svc svc", []string{"team/svc"}, "", "a Dockerfile the shell expands"},
		{"absolute Dockerfile", "docker build -f /src/Dockerfile -t team/svc svc", []string{"team/svc"}, "", "the Dockerfile /src/Dockerfile is an absolute path"},
		{"no tag", "docker build svc", nil, "", ""},
		{"not docker build", "docker run -t team/svc svc", nil, "", ""},
	}
	for _, c := range cases {
		cmds := shellcmd.Commands("build.sh", []string{"."}, c.text)
		var got []imageBuild
		for _, cmd := range cmds {
			got = append(got, dockerBuilds(cmd, dirs)...)
		}
		var images []string
		for _, b := range got {
			images = append(images, b.image)
			if b.folder != c.folder || b.unread != c.unread {
				t.Errorf("%s: %s folder %q unread %q, want %q %q", c.name, b.image, b.folder, b.unread, c.folder, c.unread)
			}
		}
		if strings.Join(images, ",") != strings.Join(c.images, ",") {
			t.Errorf("%s: images %v, want %v", c.name, images, c.images)
		}
	}
	// The script's folder and the repository root must name one folder.
	cmds := shellcmd.Commands("deploy/build.sh", []string{"deploy", "."}, "docker build -t team/svc svc")
	if b := dockerBuilds(cmds[0], dirs); len(b) != 1 || b[0].unread == "" {
		t.Errorf("two working folders naming two folders: %+v", b)
	}
}

// TestShellCommandLines checks the line of each command.
func TestShellCommandLines(t *testing.T) {
	cmds := shellcmd.Commands("b.sh", []string{"."}, "# c\necho a\n\n  docker build \\\n  -t x .\necho b; echo c")
	var lines []int
	for _, c := range cmds {
		lines = append(lines, c.Line)
	}
	if want := []int{2, 4, 6, 6}; !equalInts(lines, want) {
		t.Errorf("lines %v, want %v", lines, want)
	}
	mk := shellcmd.MakefileCommands("Makefile", []string{"."}, "all:\n\techo a\n\n.PHONY: x\nx:\n\t@docker build -t y .")
	lines = nil
	for _, c := range mk {
		lines = append(lines, c.Line)
	}
	if want := []int{2, 6}; !equalInts(lines, want) {
		t.Errorf("Makefile lines %v, want %v", lines, want)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestImageBuildAudits keeps the audited lists of rows KS-19 and KS-20 in
// docs/extract/service-identity.md and the code 1:1.
func TestImageBuildAudits(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/service-identity.md")
	if err != nil {
		t.Fatal(err)
	}
	row := func(id string) string {
		for _, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(line, "| "+id+" |") {
				return line
			}
		}
		t.Fatalf("row %s not found", id)
		return ""
	}
	ticks := regexp.MustCompile("`([^`]+)`")
	// KS-19: the apiVersion ranges and the builders.
	ks19 := row("KS-19")
	var versions []string
	for _, m := range regexp.MustCompile("`skaffold/(v[0-9a-z]+)` to `(v[0-9a-z]+)`|`(v[0-9a-z]+)` to `(v[0-9a-z]+)`|`(v1|v3|v3alpha1)`").FindAllStringSubmatch(ks19, -1) {
		lo, hi := m[1]+m[3], m[2]+m[4]
		if m[5] != "" {
			versions = append(versions, "skaffold/"+m[5])
			continue
		}
		prefix := strings.TrimRight(lo, "0123456789")
		a, _ := strconv.Atoi(lo[len(prefix):])
		b, _ := strconv.Atoi(hi[len(prefix):])
		for i := a; i <= b; i++ {
			versions = append(versions, "skaffold/"+prefix+strconv.Itoa(i))
		}
	}
	sort.Strings(versions)
	if got := SkaffoldVersions(); strings.Join(got, ",") != strings.Join(versions, ",") {
		t.Errorf("KS-19 versions\n code %v\n doc  %v", got, versions)
	}
	var builders []string
	for _, m := range ticks.FindAllStringSubmatch(ks19[strings.Index(ks19, "another builder"):strings.Index(ks19, "a profile")], -1) {
		builders = append(builders, m[1])
	}
	builders = append(builders, "docker")
	sort.Strings(builders)
	code := SkaffoldBuilders()
	sort.Strings(code)
	if strings.Join(code, ",") != strings.Join(builders, ",") {
		t.Errorf("KS-19 builders\n code %v\n doc  %v", code, builders)
	}
	// KS-20: the options.
	ks20 := row("KS-20")
	values, flags := DockerBuildOptions()
	section := func(from, to string) []string {
		part := ks20[strings.Index(ks20, from):strings.Index(ks20, to)]
		var out []string
		for _, m := range ticks.FindAllStringSubmatch(part, -1) {
			for _, o := range strings.Split(m[1], "`/`") {
				out = append(out, o)
			}
		}
		sort.Strings(out)
		return out
	}
	docValues := section("the value options", "; the flags")
	docFlags := section("; the flags", "), a tag")
	if strings.Join(values, ",") != strings.Join(docValues, ",") {
		t.Errorf("KS-20 value options\n code %v\n doc  %v", values, docValues)
	}
	if strings.Join(flags, ",") != strings.Join(docFlags, ",") {
		t.Errorf("KS-20 flags\n code %v\n doc  %v", flags, docFlags)
	}
}

// TestImageBuildFolders checks which build folder an image joins (rows
// KS-6, KS-19, KS-20, KS-22), one build at a time: a folder that is the
// repository root or holds another service's folder joins nothing, nor
// does a build whose Dockerfile is outside the context's top folder; a
// Makefile `.ONESHELL` recipe follows its `cd` to the later lines.
func TestImageBuildFolders(t *testing.T) {
	skaffold := func(artifact string) []byte {
		return []byte("apiVersion: skaffold/v4beta2\nkind: Config\nbuild:\n  artifacts:\n    - image: team/app\n" + artifact)
	}
	cases := []struct {
		name, file string
		src        []byte
		folder     string
	}{
		{"the folder of one service", "build.sh", []byte("docker build -t team/app services/a\n"), "services/a"},
		{"the repository root", "build.sh", []byte("docker build -t team/app .\n"), ""},
		{"a folder holding a Compose service's folder", "build.sh", []byte("docker build -t team/app services\n"), ""},
		{"a folder holding a listener's folder", "build.sh", []byte("docker build -t team/app web\n"), ""},
		{"a folder holding another image build's folder", "build.sh", []byte("docker build -t team/app lib\ndocker build -t team/other lib/build\n"), ""},
		{"-f in another folder, root context", "build.sh", []byte("docker build -f services/a/Dockerfile -t team/app .\n"), ""},
		{"-f relative to the working folder", "build.sh", []byte("cd services/e && docker build -f ../e/Dockerfile.prod -t team/app .\n"), "services/e"},
		{"skaffold Dockerfile in the context", "skaffold.yaml", skaffold("      context: services/c\n      docker:\n        dockerfile: Dockerfile\n"), "services/c"},
		{"skaffold context . with a service's Dockerfile", "skaffold.yaml", skaffold("      context: .\n      docker:\n        dockerfile: services/c/Dockerfile\n"), ""},
		{"skaffold Dockerfile in a subfolder of the context", "skaffold.yaml", skaffold("      context: lib\n      docker:\n        dockerfile: build/Dockerfile\n"), ""},
		{"Makefile .ONESHELL cd", "Makefile", []byte(".ONESHELL:\nimages:\n\tcd services/d\n\tdocker build -t team/app .\n"), "services/d"},
		{"Makefile one shell per line", "deploy/Makefile", []byte("images:\n\tcd ../services/d\n\tdocker build -t team/app ../services/d\n"), "services/d"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sources := map[string][]byte{
				"k8s/app.yaml": []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: app\nspec:\n  selector:\n    matchLabels:\n      app: app\n" +
					"  template:\n    metadata:\n      labels:\n        app: app\n    spec:\n      containers:\n        - name: app\n          image: team/app:latest\n"),
				"compose.yml":          []byte("services:\n  b:\n    build: services/b\n"),
				"services/a/index.js":  []byte("x"),
				"services/b/index.js":  []byte("x"),
				"services/c/main.go":   []byte("x"),
				"services/d/main.go":   []byte("x"),
				"services/e/main.go":   []byte("x"),
				"web/index.js":         []byte("x"),
				"web/worker/Procfile":  []byte("web: http-server -p 8080\n"),
				"lib/x.go":             []byte("x"),
				"lib/build/Dockerfile": []byte("FROM scratch\n"),
				"deploy/x.yaml":        []byte("x: 1\n"),
				c.file:                 c.src,
			}
			f := &files{sources: sources, local: func(string) ([]byte, bool) { return nil, false }, cache: map[string]*envFile{}, read: map[string]string{}}
			nodes, _ := link(sources, f)
			m := NewModel(nodes)
			got := ""
			for _, w := range m.workloads {
				for _, ct := range w.containers {
					if cs, _, ok := m.imageFolder(ct); ok {
						got = cs.folder
					}
				}
			}
			if got != c.folder {
				t.Errorf("folder %q, want %q", got, c.folder)
			}
		})
	}
}
