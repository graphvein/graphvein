package javabuild_test

import (
	"encoding/xml"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/golden"
)

const fixture = "../../../testdata/fixtures/java-builds"

func sources(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	err := fs.WalkDir(os.DirFS(fixture), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(filepath.Join(fixture, p))
		out[p] = data
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestJavaBuildsFixture checks what is read of the fixture's builds
// against the golden, and that the fixture reaches every row.
func TestJavaBuildsFixture(t *testing.T) {
	reached := map[string]bool{}
	javabuild.Tag = func(row string) { reached[row] = true }
	defer func() { javabuild.Tag = nil }()
	model := javabuild.Read(sources(t))
	var modules []*javabuild.Module
	for _, m := range model.Modules {
		modules = append(modules, m)
	}
	sort.Slice(modules, func(i, j int) bool { return modules[i].File < modules[j].File })
	golden.Check(t, fixture+".golden.json", modules)
	for pair, want := range map[[2]string]bool{{"maven/web", "maven/core"}: true, {"maven/latin", "maven/core"}: true, {"maven/core", "maven/web"}: false, {"maven/bom", "maven/core"}: false,
		{"gradle/app", "gradle/lib/inner"}: true, {"gradle/kotlin", "gradle/lib/inner"}: true, {"gradle/lib/inner", "gradle/app"}: false} {
		if got := model.DependsOn(pair[0], pair[1]); got != want {
			t.Errorf("%s depends on %s: %v, want %v", pair[0], pair[1], got, want)
		}
	}
	for _, r := range javabuild.Rows {
		if !reached[r.ID] {
			t.Errorf("row %s is not reached by the fixture", r.ID)
		}
	}
}

// TestJavaBuildsContract keeps docs/lang/java-builds.md and Rows 1:1.
func TestJavaBuildsContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/lang/java-builds.md")
	if err != nil {
		t.Fatal(err)
	}
	var doc, code []string
	for _, m := range regexp.MustCompile(`(?m)^\| (JB-[A-Z0-9]+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
		doc = append(doc, m[1]+" "+strings.TrimSpace(m[2]))
	}
	for _, r := range javabuild.Rows {
		code = append(code, r.ID+" "+r.Form)
	}
	if strings.Join(doc, "\n") != strings.Join(code, "\n") {
		t.Errorf("document rows:\n%s\ncode rows:\n%s", strings.Join(doc, "\n"), strings.Join(code, "\n"))
	}
}

// TestJavaBuildsMajors checks rows JB-S1 and JB-S2 on forms the fixture's
// builds, which a build tool accepts, cannot hold together.
func TestJavaBuildsMajors(t *testing.T) {
	starter := func(boot, rest string) string {
		return "<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId><version>" + boot + "</version></parent><artifactId>a</artifactId>" + rest + "</project>"
	}
	cases := []struct {
		name, file, source string
		boot, framework    int
	}{
		{"boot 2.3", "pom.xml", starter("2.3.3.RELEASE", ""), 2, 5},
		{"boot 4", "pom.xml", starter("4.0.0", ""), 4, 7},
		{"unknown future boot", "pom.xml", starter("9.0.0", ""), 9, 0},
		{"framework property", "pom.xml", starter("2.7.18", "<properties><spring-framework.version>6.1.0</spring-framework.version></properties>"), 2, 0},
		{"framework property in a profile", "pom.xml", starter("2.7.18", "<profiles><profile><properties><spring-framework.version>6.1.0</spring-framework.version></properties></profile></profiles>"), 2, 0},
		{"an unused managed framework artifact", "pom.xml", "<project><artifactId>a</artifactId><dependencyManagement><dependencies><dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-dependencies</artifactId><version>3.5.7</version><type>pom</type><scope>import</scope></dependency><dependency><groupId>org.springframework</groupId><artifactId>spring-web</artifactId><version>5.3.39</version></dependency></dependencies></dependencyManagement></project>", 3, 6},
		{"a dynamic plugin version", "build.gradle", "plugins {\n id 'org.springframework.boot' version '[2.7,4)'\n}\n", 0, 0},
		{"no Spring", "pom.xml", "<project><artifactId>a</artifactId></project>", 0, 0},
		{"plugin and BOM disagree", "build.gradle", "plugins {\n id 'org.springframework.boot' version '3.2.0'\n}\ndependencies {\n implementation platform('org.springframework.boot:spring-boot-dependencies:2.7.0')\n}\n", 0, 0},
		{"plugin not applied", "build.gradle", "plugins {\n id 'org.springframework.boot' version '3.2.0' apply false\n}\n", 0, 0},
		{"buildscript classpath", "build.gradle", "buildscript {\n dependencies {\n  classpath 'org.springframework.boot:spring-boot-gradle-plugin:2.5.0'\n }\n}\napply plugin: 'org.springframework.boot'\n", 2, 5},
		{"dependency management BOM", "build.gradle", "dependencyManagement {\n imports {\n  mavenBom 'org.springframework.boot:spring-boot-dependencies:3.1.0'\n }\n}\n", 3, 6},
		{"computed plugin version", "build.gradle.kts", "plugins {\n id(\"org.springframework.boot\") version springBoot\n}\n", 0, 0},
		{"framework override", "build.gradle", "plugins {\n id 'org.springframework.boot' version '2.7.0'\n}\next['spring-framework.version'] = '6.0.0'\n", 2, 0},
	}
	for _, c := range cases {
		m := javabuild.Read(map[string][]byte{c.file: []byte(c.source)}).Modules[c.file]
		if m.BootMajor != c.boot || m.FrameworkMajor != c.framework {
			t.Errorf("%s: Boot %d, Framework %d, want %d and %d", c.name, m.BootMajor, m.FrameworkMajor, c.boot, c.framework)
		}
	}
}

// TestJavaBuildsOracle is the Go half of scripts/oracle/java_builds.sh.
func TestJavaBuildsOracle(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_JAVA_BUILDS_ORACLE_DIR")
	if dir == "" {
		t.Skip("run by scripts/oracle/java_builds.sh")
	}
	model := javabuild.Read(sources(t))
	compareMaven(t, model, filepath.Join(dir, "effective.xml"))
	compareGradle(t, model, filepath.Join(dir, "gradle.tsv"))
}

type effectiveDependency struct {
	Group    string `xml:"groupId"`
	Artifact string `xml:"artifactId"`
	Version  string `xml:"version"`
}

func compareMaven(t *testing.T, model *javabuild.Model, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Projects []struct {
			Group    string                `xml:"groupId"`
			Artifact string                `xml:"artifactId"`
			Version  string                `xml:"version"`
			Deps     []effectiveDependency `xml:"dependencies>dependency"`
			Managed  []effectiveDependency `xml:"dependencyManagement>dependencies>dependency"`
		} `xml:"project"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	modules := map[string]*javabuild.Module{}
	for _, m := range model.Modules {
		if strings.HasPrefix(m.File, "maven/") {
			modules[m.Name] = m
		}
	}
	names, versions, majors, open := 0, 0, 0, 0
	for _, p := range doc.Projects {
		m := modules[p.Group+":"+p.Artifact]
		if m == nil || m.Version != p.Version {
			t.Errorf("Maven has %s:%s:%s, the reader %+v", p.Group, p.Artifact, p.Version, m)
			continue
		}
		delete(modules, m.Name)
		effective := map[string]string{}
		for _, d := range p.Deps {
			effective[d.Group+":"+d.Artifact] = d.Version
		}
		for _, d := range m.Dependencies {
			v, ok := effective[d.Name()]
			if !ok || d.Version != "" && d.Version != v {
				t.Errorf("%s: %s %q, Maven %q (%v)", m.Name, d.Name(), d.Version, v, ok)
			}
			if d.Version == "" {
				open++
			} else {
				versions++
			}
			names++
			delete(effective, d.Name())
		}
		for name := range effective {
			t.Errorf("%s: Maven also has %s", m.Name, name)
		}
		major := 0
		for _, d := range append(p.Managed, p.Deps...) {
			if d.Group == "org.springframework" && d.Artifact == "spring-webmvc" {
				major = javabuild.Major(d.Version)
			}
		}
		if m.FrameworkMajor != major {
			t.Errorf("%s: Spring Framework %d, Maven %d", m.Name, m.FrameworkMajor, major)
		}
		majors++
	}
	if len(modules) > 0 {
		t.Errorf("modules Maven does not list: %v", modules)
	}
	t.Logf("java_builds oracle: Maven: %d projects, %d dependencies equal, %d versions equal, %d versions not read, %d Spring majors equal", len(doc.Projects), names, versions, open, majors)
}

func compareGradle(t *testing.T, model *javabuild.Model, file string) {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]string{}
	spring := map[string]int{}
	projects, equal, versions := 0, 0, 0
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		f := strings.Split(line, "\t")
		dir := path.Join("gradle", f[1])
		switch f[0] {
		case "project":
			projects++
			if f[2] == "lib" {
				continue // an intermediate project without a script
			}
			if m := model.InDir(dir); m == nil || m.Name != f[2] {
				t.Errorf("Gradle project %s is named %s, the reader has %+v", dir, f[2], m)
			}
		case "dependency":
			declared[dir+" "+f[2]+" "+f[3]] = f[4]
		case "spring":
			spring[dir] = javabuild.Major(f[2])
		}
	}
	for _, m := range model.Modules {
		if !strings.HasPrefix(m.File, "gradle/") {
			continue
		}
		for _, d := range m.Dependencies {
			if !d.Own {
				continue
			}
			key := m.Dir + " " + d.Scope + " " + d.Name()
			v, ok := declared[key]
			if !ok || d.Version != "" && d.Version != v {
				t.Errorf("%s %q, Gradle %q (%v)", key, d.Version, v, ok)
			}
			equal++
			if d.Version != "" {
				versions++
			}
			delete(declared, key)
		}
		if m.FrameworkMajor != spring[m.Dir] {
			t.Errorf("%s: Spring Framework %d, Gradle resolves %d", m.File, m.FrameworkMajor, spring[m.Dir])
		}
	}
	for key := range declared {
		if !strings.HasSuffix(key, " testImplementation junit:junit") {
			t.Errorf("Gradle also declares %s", key)
		}
	}
	t.Logf("java_builds oracle: Gradle: %d projects, %d dependencies equal, %d versions equal, %d declared by the subprojects block", projects, equal, versions, len(declared))
}
