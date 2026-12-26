package routes_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routes"
)

// springConfigCase is one generated configuration: files below the class
// path root.
type springConfigCase map[string]string

// springConfigCases generates configurations that mix the places, file
// types, documents, profile conditions, activation settings, imports and
// setting names Spring Boot reads. legacy uses the document key of Spring
// Boot before 2.4.
func springConfigCases(seed int64, n int, legacy bool) []springConfigCase {
	r := rand.New(rand.NewSource(seed))
	pick := func(list ...string) string { return list[r.Intn(len(list))] }
	set := func(lines *[]string) {
		if r.Intn(3) > 0 {
			*lines = append(*lines, pick("server.servlet.context-path", "server.servlet.contextPath", "server.servlet.context_path")+"="+pick("/a", "/b", "/a/", "/", "", "/c/d"))
		}
		if r.Intn(6) == 0 {
			*lines = append(*lines, "spring.mvc.servlet.path="+pick("/s", "/", "/s/"))
		}
		if r.Intn(6) == 0 {
			*lines = append(*lines, pick("server.context-path", "server.servlet-path", "server.servlet.path")+"=/old")
		}
	}
	condition := func(lines *[]string) {
		if legacy {
			*lines = append(*lines, "spring.profiles="+pick("dev", "prod", "!prod", "dev,eu", "default"))
			return
		}
		if r.Intn(8) == 0 {
			*lines = append(*lines, "spring.config.activate.on-cloud-platform=kubernetes")
			return
		}
		*lines = append(*lines, "spring.config.activate.on-profile="+pick("dev", "prod", "!prod", "dev | eu", "dev & eu", "!(dev | prod)", "default", "prod,eu"))
	}
	file := func(ext string, documents [][]string) string {
		var parts []string
		for _, lines := range documents {
			if ext == ".properties" {
				parts = append(parts, strings.Join(lines, "\n")+"\n")
				continue
			}
			text := ""
			for _, line := range lines {
				name, value, _ := strings.Cut(line, "=")
				text += name + ": \"" + value + "\"\n"
			}
			parts = append(parts, text)
		}
		if ext == ".properties" {
			return strings.Join(parts, "#---\n")
		}
		return strings.Join(parts, "---\n")
	}
	var out []springConfigCase
	for len(out) < n {
		c := springConfigCase{}
		for i := 1 + r.Intn(2); i > 0; i-- {
			ext := pick(".yml", ".properties", ".yaml")
			first := []string{"x=1"}
			if r.Intn(2) == 0 {
				set(&first)
			}
			switch r.Intn(6) {
			case 0, 1:
				first = append(first, "spring.profiles.active="+pick("dev", "prod", "eu", "dev,eu"))
			case 2:
				first = append(first, "spring.profiles.include="+pick("dev", "eu"))
			case 3:
				first = append(first, "spring.profiles.default="+pick("dev", "eu"))
			}
			if !legacy && r.Intn(5) == 0 {
				first = append(first, "spring.profiles.group."+pick("dev", "prod")+"="+pick("eu", "web"))
			}
			if !legacy && r.Intn(4) == 0 {
				first = append(first, "spring.config.import="+pick("classpath:web.properties", "optional:classpath:none.yml", "classpath:/web.properties"))
				lines := []string{"y=1"}
				set(&lines)
				c["web.properties"] = file(".properties", [][]string{lines})
			}
			documents := [][]string{first}
			// Before 2.4 a .properties file has one document.
			for j := r.Intn(3); j > 0 && !(legacy && ext == ".properties"); j-- {
				lines := []string{"z=1"}
				if r.Intn(4) > 0 {
					condition(&lines)
				}
				set(&lines)
				documents = append(documents, lines)
			}
			c[pick("", "", "config/")+"application"+ext] = file(ext, documents)
		}
		for i := r.Intn(3); i > 0; i-- {
			ext := pick(".yml", ".properties")
			lines := []string{"w=1"}
			set(&lines)
			c[pick("", "", "config/")+"application-"+pick("dev", "prod", "eu", "web", "default")+ext] = file(ext, [][]string{lines})
		}
		if r.Intn(8) == 0 {
			lines := []string{"v=1"}
			set(&lines)
			c["extra.properties"] = file(".properties", [][]string{lines})
		}
		out = append(out, c)
	}
	return out
}

var springScenarios = []string{"-", "dev", "prod", "eu", "web", "default", "dev,eu", "prod,eu", "dev,prod"}

// TestSpringConfigOracle is the Go half of the configuration part of
// scripts/oracle/spring_mvc.sh.
func TestSpringConfigOracle(t *testing.T) {
	phase, dir := os.Getenv("GRAPHVEIN_SPRING_ORACLE_PHASE"), os.Getenv("GRAPHVEIN_SPRING_ORACLE_DIR")
	if phase == "" || dir == "" {
		t.Skip("run by scripts/oracle/spring_mvc.sh")
	}
	for _, version := range []string{"2.3.12.RELEASE", "2.7.18", "3.5.7"} {
		legacy := strings.HasPrefix(version, "2.3")
		cases := springConfigCases(20261224, 500, legacy)
		root := filepath.Join(dir, "config-"+version)
		if phase == "probes" {
			if err := os.RemoveAll(root); err != nil {
				t.Fatal(err)
			}
			for i, c := range cases {
				c["scenarios"] = strings.Join(springScenarios, "\n") + "\n"
				for name, text := range c {
					full := filepath.Join(root, fmt.Sprintf("%04d", i), name)
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			continue
		}
		data, err := os.ReadFile(root + ".out")
		if err != nil {
			t.Fatal(err)
		}
		answers := map[string]string{}
		for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			f := strings.SplitN(line, "\t", 3)
			answers[f[0]+" "+f[1]] = f[2]
		}
		facts, inferred, unknown, failed, others, wrong := 0, 0, 0, 0, 0, 0
		for i, c := range cases {
			key := fmt.Sprintf("%04d", i)
			sources := map[string][]byte{}
			var extra []string
			for name, text := range c {
				sources["src/main/resources/"+name] = []byte(text)
				if name == "extra.properties" {
					extra = []string{"classpath:extra.properties"}
				}
			}
			p := routes.SpringPlaceOf(sources, version, extra)
			run, ok := answers[key+" -"]
			if !ok {
				t.Fatalf("%s %s: no answer", version, key)
			}
			problem := ""
			switch {
			case strings.HasPrefix(run, "!"):
				failed++ // the application does not start
				continue
			case p.Unknown != "":
				unknown++
				continue
			case p.Prefix != run:
				problem = fmt.Sprintf("read %q, Spring Boot binds %q", p.Prefix, run)
			case p.Fact:
				facts++
				for _, s := range springScenarios {
					if a := answers[key+" "+s]; a != run && !strings.HasPrefix(a, "!") {
						problem = fmt.Sprintf("a fact %q, but the profiles %s give %q", p.Prefix, s, a)
					}
				}
			default:
				inferred++
			}
			for _, o := range p.Others {
				scenario := strings.ReplaceAll(o[0], " and ", ",")
				a, asked := answers[key+" "+scenario]
				if !asked || strings.HasPrefix(a, "!") {
					continue
				}
				others++
				if want := strings.TrimSuffix(strings.ReplaceAll(o[1], "//", "/"), "/"); a != want && problem == "" {
					problem = fmt.Sprintf("the profile %s is said to give %q, Spring Boot binds %q", o[0], o[1], a)
				}
			}
			if problem != "" {
				wrong++
				if wrong <= 5 {
					t.Errorf("%s case %s: %s\n%v", version, key, problem, c)
				}
			}
		}
		t.Logf("spring_oracle: configuration, Spring Boot %s: %d cases: %d facts, %d inferred, %d not known, %d do not start; %d other profiles; %d disagreements", version, len(cases), facts, inferred, unknown, failed, others, wrong)
	}
}
