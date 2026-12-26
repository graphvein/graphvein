package routes_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
)

func springOraclePhase(t *testing.T) (phase, dir string) {
	t.Helper()
	phase, dir = os.Getenv("GRAPHVEIN_SPRING_ORACLE_PHASE"), os.Getenv("GRAPHVEIN_SPRING_ORACLE_DIR")
	if phase == "" || dir == "" {
		t.Skip("run by scripts/oracle/spring_mvc.sh")
	}
	return phase, dir
}

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func springBootPOM(version string) string {
	return "<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId><version>" + version + "</version></parent><artifactId>generated</artifactId></project>"
}

var springOracleVersions = []struct{ spring, boot, servlet string }{{"5.3.39", "2.7.18", "javax"}, {"6.2.12", "3.5.7", "jakarta"}}

// readTable reads the tab-separated answers of a Java harness.
func readTable(t *testing.T, file string) map[string]string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		key, value, _ := strings.Cut(line, "\t")
		out[key] = value
	}
	return out
}

// answerFiles generates one method for every combination of a return type,
// a parameter and a method annotation, on controllers of every class form.
func answerFiles(servlet, boot string, problem bool) (files map[string]string, paths []string) {
	returns := []struct{ name, typ, value string }{
		{"string", "String", `"v"`}, {"nothing", "void", ""}, {"object", "Object", `"v"`}, {"map", "java.util.Map<String, String>", "new java.util.HashMap<>()"},
		{"model", "Model", "new ExtendedModelMap()"}, {"modelmap", "ModelMap", "new ModelMap()"}, {"mav", "ModelAndView", `new ModelAndView("v")`}, {"redirect", "RedirectView", `new RedirectView("/r")`},
		{"view", "View", `new RedirectView("/r")`}, {"entity", "ResponseEntity<String>", `ResponseEntity.ok("v")`}, {"httpentity", "HttpEntity<String>", `new HttpEntity<>("v")`},
		{"headers", "HttpHeaders", "new HttpHeaders()"}, {"sse", "SseEmitter", "new SseEmitter()"}, {"emitter", "ResponseBodyEmitter", "new ResponseBodyEmitter()"}, {"stream", "StreamingResponseBody", "out -> { }"},
		{"callable", "Callable<String>", `() -> "v"`}, {"callableentity", "Callable<ResponseEntity<String>>", `() -> ResponseEntity.ok("v")`},
		{"future", "CompletableFuture<String>", `CompletableFuture.completedFuture("v")`}, {"futureentity", "CompletableFuture<ResponseEntity<String>>", `CompletableFuture.completedFuture(ResponseEntity.ok("v"))`},
		{"deferred", "DeferredResult<ResponseEntity<String>>", "deferred()"}, {"futuremav", "CompletableFuture<ModelAndView>", `CompletableFuture.completedFuture(new ModelAndView("v"))`},
		{"list", "java.util.List<String>", "java.util.List.of()"}, {"number", "int", "1"}, {"array", "String[]", "new String[0]"}, {"custom", "Special", "new Special()"},
	}
	if problem {
		returns = append(returns, struct{ name, typ, value string }{"problem", "ProblemDetail", "ProblemDetail.forStatus(400)"})
	}
	params := []struct{ name, text string }{{"none", ""}, {"response", "HttpServletResponse r"}, {"request", "HttpServletRequest r"}, {"output", "OutputStream r"}, {"writer", "Writer r"}, {"text", "String r"}}
	annotations := []struct{ name, text string }{{"plain", ""}, {"body", "@ResponseBody "}, {"status", "@ResponseStatus(HttpStatus.ACCEPTED) "}}
	classes := []struct{ name, before, after string }{
		{"Plain", "@Controller", ""}, {"Body", "@Controller @ResponseBody", ""}, {"Inherited", "@Controller", " extends BodyBase"}, {"InheritedInterface", "@Controller", " implements BodyContract"},
		{"Rest", "@RestController", ""}, {"Status", "@Controller @ResponseStatus(HttpStatus.ACCEPTED)", ""},
	}
	imports := "package gen;\n\nimport java.io.OutputStream;\nimport java.io.Writer;\nimport java.util.concurrent.Callable;\nimport java.util.concurrent.CompletableFuture;\nimport " + servlet + ".servlet.http.HttpServletRequest;\nimport " + servlet + ".servlet.http.HttpServletResponse;\n" +
		"import org.springframework.http.*;\nimport org.springframework.stereotype.Controller;\nimport org.springframework.ui.*;\nimport org.springframework.web.bind.annotation.*;\nimport org.springframework.web.context.request.async.DeferredResult;\nimport org.springframework.web.servlet.*;\nimport org.springframework.web.servlet.view.RedirectView;\nimport org.springframework.web.servlet.mvc.method.annotation.*;\n\n"
	files = map[string]string{"pom.xml": springBootPOM(boot),
		"src/main/java/gen/BodyBase.java":     "package gen;\n@org.springframework.web.bind.annotation.ResponseBody\nabstract class BodyBase {\n}\n",
		"src/main/java/gen/BodyContract.java": "package gen;\n@org.springframework.web.bind.annotation.ResponseBody\ninterface BodyContract {\n}\n",
		"src/main/java/gen/Special.java":      "package gen;\nclass Special extends org.springframework.web.servlet.ModelAndView {\n    Special() {\n        super(\"v\");\n    }\n}\n",
		"src/main/java/gen/App.java":          "package gen;\n@org.springframework.boot.autoconfigure.SpringBootApplication\nclass App {\n}\n",
	}
	for _, c := range classes {
		var b strings.Builder
		b.WriteString(imports + c.before + "\n@RequestMapping(\"/" + c.name + "\")\nclass " + c.name + c.after + " {\n")
		b.WriteString("    static DeferredResult<ResponseEntity<String>> deferred() {\n        DeferredResult<ResponseEntity<String>> d = new DeferredResult<>();\n        d.setResult(ResponseEntity.ok(\"v\"));\n        return d;\n    }\n")
		for _, r := range returns {
			for _, p := range params {
				for _, a := range annotations {
					path := "/" + c.name + "/" + r.name + "/" + p.name + "/" + a.name
					paths = append(paths, path)
					body := "return " + r.value + ";"
					if r.typ == "void" {
						body = ""
					}
					fmt.Fprintf(&b, "    @GetMapping(\"/%s/%s/%s\") %s%s %s_%s_%s(%s) { %s }\n", r.name, p.name, a.name, a.text, r.typ, r.name, p.name, a.name, p.text, body)
				}
			}
		}
		b.WriteString("}\n")
		files["src/main/java/gen/"+c.name+".java"] = b.String()
	}
	return files, paths
}

// TestSpringAnswerOracle compares, for every combination, "route", "web
// page" and "not known" with what Spring does with the method.
func TestSpringAnswerOracle(t *testing.T) {
	phase, dir := springOraclePhase(t)
	for _, v := range springOracleVersions {
		files, paths := answerFiles(v.servlet, v.boot, v.spring[0] == '6')
		root := filepath.Join(dir, "answers-"+v.spring)
		if phase == "probes" {
			writeTree(t, root, files)
			if err := os.WriteFile(root+".paths", []byte(strings.Join(paths, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		snapshot := indexSpring(t, root)
		read := map[string]string{}
		for _, n := range snapshot.Nodes {
			if n.Kind == "route" {
				read[n.Attributes["pattern"].(string)] = "body"
			}
		}
		for _, d := range snapshot.Diagnostics {
			class := strings.TrimSuffix(filepath.Base(d.File), ".java")
			if _, rest, ok := strings.Cut(d.Message, `("`); ok && d.Code == "route_registration_unread" {
				path, _, _ := strings.Cut(rest, `"`)
				read["/"+class+path] = "unknown"
				if strings.Contains(d.Message, "returns a web page, not") {
					read["/"+class+path] = "page"
				}
			}
		}
		answers := readTable(t, root+".out")
		counts, wrong := map[string]int{}, 0
		for _, path := range paths {
			switch got := answers[path]; {
			case got == "" || got == "none" || read[path] == "":
				t.Fatalf("%s: Spring %q, read %q", path, got, read[path])
			case strings.HasPrefix(got, "!"):
				counts["failed in Spring"]++
				if wrong < 3 && counts["failed in Spring"] < 4 {
					t.Logf("%s %s", path, got)
				}
			case read[path] == "unknown":
				counts["not known"]++
			case read[path] != got:
				if wrong++; wrong <= 20 {
					t.Errorf("%s: read as %s, Spring gives %s", path, read[path], got)
				}
			default:
				counts[got]++
			}
		}
		t.Logf("spring_oracle: answers, Spring %s: %d methods: %v, %d disagreements", v.spring, len(paths), counts, wrong)
	}
}

type scanCase struct {
	name, annotation string
	depends          bool
}

func scanCases() []scanCase {
	annotations := []string{
		"@SpringBootApplication", `@SpringBootApplication(scanBasePackages = "PKG.web")`, `@SpringBootApplication(scanBasePackages = {"PKG.lib", "PKG.web"})`, `@SpringBootApplication(scanBasePackages = "other")`,
		`@SpringBootApplication(scanBasePackages = App.PACKAGES)`, "@SpringBootApplication(scanBasePackageClasses = App.class)", `@SpringBootApplication @ComponentScan("PKG.lib")`, "@SpringBootApplication @ComponentScan",
		`@SpringBootApplication @ComponentScan(excludeFilters = @ComponentScan.Filter(type = FilterType.REGEX, pattern = ".*Web.*"))`,
		`@SpringBootApplication @ComponentScan(basePackages = "PKG", useDefaultFilters = false)`,
		`@SpringBootApplication @ComponentScan(basePackages = "PKG", useDefaultFilters = false, includeFilters = @ComponentScan.Filter(type = FilterType.REGEX, pattern = ".*Lib.*"))`,
		`@SpringBootApplication @ComponentScan("PKG.web") @ComponentScan("PKG.lib")`, `@SpringBootApplication @ComponentScan({"PKG.web", "PKG.lib"})`, `@SpringBootApplication @ComponentScan(basePackages = "PKG.*")`,
		`@SpringBootApplication @ComponentScan(basePackages = "PKG", resourcePattern = "**/Lib*.class")`,
	}
	var out []scanCase
	for _, depends := range []bool{true, false} {
		for _, a := range annotations {
			name := fmt.Sprintf("s%02d", len(out))
			out = append(out, scanCase{name, strings.ReplaceAll(a, "PKG", name), depends})
		}
	}
	return out
}

// TestSpringScanOracle compares which controllers an application registers:
// a path without SM-V5 must be one of a controller Spring registers.
func TestSpringScanOracle(t *testing.T) {
	phase, dir := springOraclePhase(t)
	root := filepath.Join(dir, "scan")
	controller := func(pkg, name string) string {
		return "package " + pkg + ";\n\nimport org.springframework.web.bind.annotation.*;\n\n@RestController\npublic class " + name + " {\n    @GetMapping(\"/" + name + "\")\n    public String get() {\n        return \"\";\n    }\n}\n"
	}
	files := map[string]string{}
	for _, c := range scanCases() {
		uses := ""
		if c.depends {
			uses = "<dependencies><dependency><groupId>g</groupId><artifactId>" + c.name + "-lib</artifactId><version>1</version></dependency></dependencies>"
		}
		files[c.name+"/app/pom.xml"] = "<project><groupId>g</groupId><artifactId>" + c.name + "-app</artifactId><version>1</version>" + uses + "</project>"
		files[c.name+"/lib/pom.xml"] = "<project><groupId>g</groupId><artifactId>" + c.name + "-lib</artifactId><version>1</version></project>"
		files[c.name+"/app/src/main/java/"+c.name+"/App.java"] = "package " + c.name + ";\n\nimport org.springframework.boot.autoconfigure.SpringBootApplication;\nimport org.springframework.context.annotation.*;\n\n" + c.annotation + "\npublic class App {\n    static final String PACKAGES = \"" + c.name + ".web\";\n}\n"
		files[c.name+"/app/src/main/java/"+c.name+"/web/Web.java"] = controller(c.name+".web", "Web")
		files[c.name+"/lib/src/main/java/"+c.name+"/lib/Lib.java"] = controller(c.name+".lib", "Lib")
	}
	if phase == "probes" {
		writeTree(t, root, files)
		var with []string
		for _, c := range scanCases() {
			if c.depends {
				with = append(with, c.name)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "scan.depends"), []byte(strings.Join(with, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	answers := readTable(t, filepath.Join(dir, "scan.out"))
	proven, assumed, registered := 0, 0, 0
	for _, n := range indexSpring(t, root).Nodes {
		if n.Kind != "route" {
			continue
		}
		name, _, _ := strings.Cut(n.File, "/")
		class := strings.TrimSuffix(filepath.Base(n.File), ".java")
		spring, ok := answers[name]
		if !ok {
			t.Fatalf("no answer for %s", name)
		}
		has := strings.Contains(","+spring+",", ","+class+",")
		if has {
			registered++
		}
		if n.Attributes["paths"].([]any)[0].(map[string]any)["assumptions"] != nil {
			assumed++
			continue
		}
		proven++
		if !has {
			t.Errorf("%s: %s is read as registered, Spring registers %q", name, class, spring)
		}
	}
	t.Logf("spring_oracle: component scan: %d applications: %d controllers read as registered, all are; %d rest on SM-V5; Spring registers %d", len(scanCases()), proven, assumed, registered)
}

// choiceFiles generates controllers whose patterns overlap, and calls.
func choiceFiles(boot string, seed int64) (files map[string]string, calls []string) {
	r := rand.New(rand.NewSource(seed))
	pick := func(list ...string) string { return list[r.Intn(len(list))] }
	files = map[string]string{"pom.xml": springBootPOM(boot), "src/main/java/gen/App.java": "package gen;\n@org.springframework.boot.autoconfigure.SpringBootApplication\nclass App {\n}\n"}
	var script strings.Builder
	for g := 0; g < 120; g++ {
		n := 1 + r.Intn(3)
		seen := map[string]bool{}
		var b strings.Builder
		fmt.Fprintf(&b, "package gen;\n\nimport org.springframework.web.bind.annotation.*;\n\n@RestController\n@RequestMapping(\"/g%d\")\nclass G%d {\n", g, g)
		for m := 0; m < 2+r.Intn(4); m++ {
			pattern := ""
			for i := 0; i < n; i++ {
				pattern += "/" + strings.ReplaceAll(pick("a", "b", "7", "long", "{x}", "{y}", "*", "{n:[0-9]+}", "{w:[a-z]{2,}}", "{o:a|b}"), "x}", fmt.Sprintf("x%d}", i))
			}
			for _, v := range []string{"{y}", "{n:", "{w:", "{o:"} {
				if strings.Count(pattern, v) > 1 {
					pattern = strings.Replace(pattern, v, strings.Replace(v, "{", "{z", 1), 1)
				}
			}
			if r.Intn(5) == 0 {
				pattern = pattern[:strings.LastIndexByte(pattern, '/')] + "/**"
			} else if r.Intn(8) == 0 {
				pattern += "/"
			}
			if strings.Contains(pattern, "{zy}") && strings.Count(pattern, "{zy}") > 1 || seen[pattern] {
				continue
			}
			seen[pattern] = true
			fmt.Fprintf(&b, "    @%sMapping(\"%s\")\n    String m%d() {\n        return \"\";\n    }\n", pick("Get", "Get", "Get", "Post"), pattern, m)
		}
		b.WriteString("}\n")
		files[fmt.Sprintf("src/main/java/gen/G%d.java", g)] = b.String()
		for i := 0; i < 8; i++ {
			call := fmt.Sprintf("/g%d", g)
			for j := 0; j < n; j++ {
				call += "/" + pick("a", "b", "7", "42", "long", "zz", "Q1")
			}
			if r.Intn(4) == 0 {
				call += "/"
			}
			calls = append(calls, call)
			fmt.Fprintf(&script, "export const c%d = () => fetch(%q);\n", len(calls), call)
		}
	}
	files["web/package.json"] = "{\"name\": \"web\"}\n"
	files["web/calls.ts"] = script.String()
	return files, calls
}

// TestSpringChoiceOracle compares which route a call reaches with the
// method Spring calls, over overlapping patterns.
func TestSpringChoiceOracle(t *testing.T) {
	phase, dir := springOraclePhase(t)
	for _, v := range springOracleVersions {
		for seed := int64(1); seed <= 3; seed++ {
			name := fmt.Sprintf("choice-%s-%d", v.spring, seed)
			root := filepath.Join(dir, name)
			files, calls := choiceFiles(v.boot, seed)
			if phase == "probes" {
				writeTree(t, root, files)
				var probes []string
				for _, c := range calls {
					probes = append(probes, "GET "+c)
				}
				if err := os.WriteFile(root+".probes", []byte(strings.Join(probes, "\n")+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			snapshot := indexSpring(t, root)
			for _, matcher := range []string{"ant", "pattern"} {
				if v.spring[0] == '6' && matcher == "ant" {
					continue
				}
				compareChoices(t, snapshot, root+"."+matcher+".out", v.spring+" "+matcher+" seed "+fmt.Sprint(seed), calls)
			}
		}
	}
}

func compareChoices(t *testing.T, snapshot store.Snapshot, file, name string, calls []string) {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	answers := map[string][2]string{}
	for _, line := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
		if f := strings.Split(line, "\t"); f[0] == "P" {
			answers[f[2]] = [2]string{f[3], f[4]}
		} else if f[0] == "F" {
			t.Fatal(line)
		}
	}
	nodes := map[string]contract.Node{}
	links := map[string]string{}
	for _, n := range snapshot.Nodes {
		nodes[n.Identity] = n
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			links[e.Source] = e.Target
		}
	}
	counts, wrong := map[string]int{}, 0
	var ids []string
	for id, n := range nodes {
		if n.Kind == "client_call" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := nodes[id]
		_, call, _ := strings.Cut(n.Name, `"`)
		call = strings.TrimSuffix(call, `"`)
		answer, ok := answers[call]
		if !ok {
			t.Fatalf("no answer for %s", call)
		}
		status, _ := n.Attributes["status"].(string)
		problem := ""
		switch {
		case status == "linked":
			handler, _ := nodes[links[id]].Attributes["handler"].(string)
			_, handler, _ = strings.Cut(handler, "#")
			if want := "gen." + strings.Replace(handler, ".", "#", 1); want != answer[1] {
				problem = "linked to " + want
			}
		case status == "unmatched":
			if answer[1] != "-" || strings.HasPrefix(answer[0], "!") {
				problem = "unmatched"
			}
		default:
			if answer[1] != "-" {
				status += ", Spring chooses"
			}
		}
		counts[status]++
		if problem != "" {
			if wrong++; wrong <= 6 {
				t.Errorf("%s: %s %s, Spring answers with %v", name, call, problem, answer)
			}
		}
	}
	t.Logf("spring_oracle: choice, Spring %s: %d calls: %v, %d disagreements", name, len(ids), counts, wrong)
}
