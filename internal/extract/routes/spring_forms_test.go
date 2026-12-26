package routes_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// springTree writes files to a temporary tree and indexes it.
func springTree(t *testing.T, files map[string]string) store.Snapshot {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return indexSpring(t, root)
}

// springPaths lists "METHOD path [assumptions]" of the Spring routes,
// "METHOD …path" for one below an unknown prefix.
func springPaths(s store.Snapshot) string {
	var out []string
	for _, n := range s.Nodes {
		if n.Kind != "route" {
			continue
		}
		method := n.Attributes["method"].(string)
		for _, p := range n.Attributes["paths"].([]any) {
			e := p.(map[string]any)
			line := method + " " + e["template"].(string)
			if e["trailing_slash"] == true {
				line += "/"
			}
			if list, ok := e["assumptions"].([]any); ok {
				for _, a := range list {
					line += " " + a.(string)
				}
			}
			out = append(out, line)
		}
		if list, ok := n.Attributes["unresolved_prefix_paths"].([]any); ok {
			for _, p := range list {
				out = append(out, method+" …"+p.(map[string]any)["template"].(string))
			}
		}
	}
	sort.Strings(out)
	return strings.Join(out, "; ")
}

const springImports = "import org.springframework.web.bind.annotation.*;\nimport org.springframework.boot.autoconfigure.SpringBootApplication;\nimport org.springframework.context.annotation.ComponentScan;\n"

// TestSpringForms checks forms that need a repository of their own: where
// names, constants, applications and configuration are looked up.
func TestSpringForms(t *testing.T) {
	const app = "package a;\n" + springImports + "@SpringBootApplication class App {}\n"
	const controller = "package a;\n" + springImports + "@RestController class C { @GetMapping(\"/x\") String x() { return \"\"; } }\n"
	src := func(module, name string) string { return module + "src/main/java/a/" + name + ".java" }
	const config = "src/main/resources/application"
	pom := func(name string, uses ...string) string {
		text := "<project><groupId>g</groupId><artifactId>" + name + "</artifactId><version>1</version><dependencies>"
		for _, u := range uses {
			text += "<dependency><groupId>g</groupId><artifactId>" + u + "</artifactId><version>1</version></dependency>"
		}
		return text + "</dependencies></project>"
	}
	boot := func(version string) string {
		return "<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId><version>" + version + "</version></parent><artifactId>app</artifactId></project>"
	}
	// one is an application with one controller and the given files.
	one := func(files ...string) map[string]string {
		out := map[string]string{src("", "App"): app, src("", "C"): controller, "pom.xml": boot("3.5.7")}
		for i := 0; i+1 < len(files); i += 2 {
			out[files[i]] = files[i+1]
		}
		return out
	}
	const path = "server.servlet.context-path"
	// two is an application that depends on the module of the controller.
	two := func(_ string, files ...string) map[string]string {
		out := map[string]string{src("app/", "App"): app, src("lib/", "C"): controller, "lib/pom.xml": pom("lib"),
			"app/pom.xml": strings.Replace(boot("3.5.7"), "</project>", "<dependencies><dependency><groupId>g</groupId><artifactId>lib</artifactId><version>1</version></dependency></dependencies></project>", 1)}
		for i := 0; i+1 < len(files); i += 2 {
			name := files[i]
			if strings.HasPrefix(name, "src/") {
				name = "app/" + name
			}
			out[name] = files[i+1]
		}
		return out
	}
	// compose is an application built by the Compose service app.
	compose := func(service string, files ...string) map[string]string {
		out := map[string]string{src("app/", "App"): app, src("app/", "C"): controller, "app/pom.xml": boot("3.5.7"), "app/Dockerfile": "FROM eclipse-temurin:21\n",
			"docker-compose.yml": "services:\n  app:\n    build: ./app\n" + service}
		for i := 0; i+1 < len(files); i += 2 {
			out[files[i]] = files[i+1]
		}
		return out
	}
	// served is an application whose configuration server is in the
	// repository.
	served := func(name, text string) map[string]string {
		return map[string]string{src("app/", "App"): app, src("app/", "C"): controller, "app/pom.xml": boot("3.5.7"), "app/" + config + ".yml": "spring.application.name: shop\nspring.config.import: 'configserver:'\n",
			"server/pom.xml": pom("server"), "server/" + config + ".yml": "spring.cloud.config.server.native.search-locations: classpath:/shared\n", "server/src/main/resources/shared/" + name: text}
	}
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"application", map[string]string{src("", "App"): app, src("", "C"): controller}, "GET /x"},
		{"no application", map[string]string{src("", "C"): controller}, "GET /x SM-V5"},
		{"application in the tests only", map[string]string{"src/test/java/a/App.java": app, src("", "C"): controller}, "GET /x SM-V5"},
		{"another package is scanned", map[string]string{src("", "App"): strings.Replace(app, "@SpringBootApplication", "@SpringBootApplication(scanBasePackages = \"b\")", 1), src("", "C"): controller}, "GET /x SM-V5"},
		{"the package is scanned by name", map[string]string{"app/src/main/java/z/App.java": strings.Replace(strings.Replace(app, "package a", "package z", 1), "@SpringBootApplication", "@SpringBootApplication(scanBasePackages = {\"b\", \"a\"})", 1), src("lib/", "C"): controller, "app/pom.xml": pom("app", "lib"), "lib/pom.xml": pom("lib")}, "GET /x"},
		{"component scan replaces the default", map[string]string{src("", "App"): strings.Replace(app, "@SpringBootApplication", "@SpringBootApplication @ComponentScan(\"b\")", 1), src("", "C"): controller}, "GET /x SM-V5"},
		{"properties win over YAML", map[string]string{"pom.xml": boot("3.5.7"), src("", "App"): app, src("", "C"): controller, config + ".yml": "server:\n  servlet:\n    context-path: /yaml\n", config + ".properties": "server.servlet.contextPath = /props/\n"}, "GET /props/x SM-V1"},
		{"context and servlet path", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".properties": "server.servlet.context-path=/a\nspring.mvc.servlet.path=/b\n"}, "GET /a/b/x SM-V1"},
		{"a profile document is not the default", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".properties": "server.port=1\n#---\nspring.config.activate.on-profile=dev\nserver.servlet.context-path=/dev\n"}, "GET /x SM-V7"},
		{"a profile file is not the default", map[string]string{src("", "App"): app, src("", "C"): controller, config + "-dev.yml": "server.servlet.context-path: /dev\n"}, "GET /x SM-V7"},
		{"a placeholder context path", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".yml": "server.servlet.context-path: ${BASE:/api}\n"}, "GET /api/x SM-V1"},
		{"a placeholder without a default", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".yml": "server.servlet.context-path: ${BASE}\n"}, "GET …/x"},
		{"a filtered context path", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".yml": "server.servlet.context-path: @base@\n"}, "GET …/x"},
		{"a file that is not YAML names one", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".yml": "a: [\nserver.servlet.context-path: /x\n"}, "GET …/x"},
		{"a file that is not YAML names none", map[string]string{src("", "App"): app, src("", "C"): controller, config + ".yml": "a: [\n"}, "GET /x"},
		{"applications with two context paths", map[string]string{src("one/", "App"): app, src("two/", "App"): app, "one/" + config + ".properties": "server.servlet.context-path=/one\n", src("lib/", "C"): controller, "one/pom.xml": pom("one", "lib"), "two/pom.xml": pom("two", "lib"), "lib/pom.xml": pom("lib")}, "GET …/x"},
		{"the module's own application first", map[string]string{src("one/", "App"): app, src("two/", "App"): app, "one/" + config + ".properties": "server.servlet.context-path=/one\n", src("two/", "C"): controller}, "GET /x"},
		{"a path hook in a library module", map[string]string{src("one/", "App"): app, src("one/", "C"): controller, "lib/src/main/java/a/web/Paths.java": "package a.web;\nclass Paths { void f(P p) { p.addPathPrefix(\"/v1\", null); } }\n"}, "GET …/x"},
		{"a path hook another application scans", map[string]string{src("one/", "App"): app, src("one/", "C"): controller, "two/src/main/java/b/App.java": strings.Replace(app, "package a", "package b", 1), "two/src/main/java/b/Paths.java": "package b;\nclass Paths { void f(P p) { p.addPathPrefix(\"/v1\", null); } }\n"}, "GET /x"},
		{"an inherited constant", map[string]string{src("", "App"): app, src("", "K"): "package a;\ninterface K { String P = \"/k\"; }\n", src("", "C"): "package a;\n" + springImports + "@RestController class C implements K { @GetMapping(P) String x() { return \"\"; } }\n"}, "GET /k"},
		{"a constant a missing supertype may hide", map[string]string{src("", "App"): app, src("", "C"): "package a;\nimport static a.K.P;\n" + springImports + "@RestController class C extends gone.Base { @GetMapping(P) String x() { return \"\"; } @GetMapping(\"/y\") String y() { return \"\"; } }\n", src("", "K"): "package a;\nclass K { static final String P = \"/k\"; }\n"}, "GET /y SM-V4"},
		{"a constant two modules declare", map[string]string{src("one/", "App"): app, src("one/", "K"): "package a;\nclass K { static final String P = \"/one\"; }\n", src("two/", "K"): "package a;\nclass K { static final String P = \"/two\"; }\n", src("one/", "C"): "package a;\n" + springImports + "@RestController class C { @GetMapping(K.P) String x() { return \"\"; } }\n"}, "GET /one"},
		{"constants that name each other", map[string]string{src("", "App"): app, src("", "C"): "package a;\n" + springImports + "@RestController class C { static final String A = B; static final String B = A; @GetMapping(A) String x() { return \"\"; } }\n"}, ""},
		{"a text block and an escape", map[string]string{src("", "App"): app, src("", "C"): "package a;\n" + springImports + "@RestController class C { @GetMapping(\"\"\"\n/block\"\"\") String x() { return \"\"; } @GetMapping(\"/\\u0061\\142\") String y() { return \"\"; } @GetMapping(\"/\\u0061b\") String z() { return \"\"; } }\n"}, "GET /ab; GET /block"},
		{"both kinds of import", map[string]string{src("", "App"): app, src("", "C"): "package a;\nimport b.*;\n" + springImports + "@RestController class C { @GetMapping(\"/x\") String x() { return \"\"; } }\n", "src/main/java/b/GetMapping.java": "package b;\npublic @interface GetMapping { String value(); }\n"}, ""},
		{"a refused file may declare the name", map[string]string{src("", "App"): "package a;\n@org.springframework.boot.autoconfigure.SpringBootApplication class App {}\n", src("", "C"): controller, src("", "Broken"): "package a;\nclass {{{ @interface GetMapping {}\n"}, ""},
		{"a refused file that cannot declare the name", map[string]string{src("", "App"): "package a;\n@org.springframework.boot.autoconfigure.SpringBootApplication class App {}\n", src("", "C"): controller, src("", "Broken"): "package a;\nclass {{{ \n"}, "GET /x"},
		// The configuration findings of the review and their neighbours.
		{"the default document activates a profile", one(config+".yml", "spring.profiles.active: dev\n", config+"-dev.yml", path+": /dev-api\n"), "GET /dev-api/x SM-V1"},
		{"an activated profile replaces the default prefix", one(config+".yml", "spring:\n  profiles:\n    active: [dev]\n"+path+": /base\n", config+"-dev.yml", path+": /dev\n"), "GET /dev/x SM-V1"},
		{"a placeholder with a default activates", one(config+".yml", "spring.profiles.active: ${ENV:dev}\n", config+"-dev.yml", path+": /dev\n"), "GET /dev/x SM-V1"},
		{"the build fills in the active profile", one(config+".yml", "spring.profiles.active: @env@\n", config+"-dev.yml", path+": /dev\n"), "GET /x SM-V7"},
		{"a profile group", one(config+".properties", "spring.profiles.active=prod\nspring.profiles.group.prod=eu,web\n", config+"-web.properties", path+"=/web\n"), "GET /web/x SM-V1"},
		{"the profile default", one(config+"-default.properties", path+"=/d\n"), "GET /d/x SM-V1"},
		{"two active profiles disagree", one(config+".properties", "spring.profiles.active=a,b\n", config+"-a.properties", path+"=/a\n", config+"-b.properties", path+"=/b\n"), "GET …/x"},
		{"an import", one(config+".properties", "spring.config.import=classpath:web.properties\n", "src/main/resources/web.properties", path+"=/imported\n"), "GET /imported/x SM-V1"},
		{"an import that is not in the repository", one(config+".properties", "spring.config.import=optional:configserver:\n"), "GET /x SM-V8"},
		{"an import beside a prefix", one(config+".properties", "spring.config.import=optional:configserver:\n"+path+"=/p\n"), "GET /p/x SM-V1 SM-V8"},
		{"a production profile only", one(config+"-prod.properties", path+"=/api\n"), "GET /x SM-V7"},
		{"a profile that sets the same prefix", one(config+".properties", path+"=/api\n", config+"-prod.properties", path+"=/api/\n"), "GET /api/x SM-V1"},
		{"a profile that removes the prefix", one(config+".properties", path+"=/api\n", config+"-prod.properties", path+"=\n"), "GET /api/x SM-V1"},
		{"a cloud platform document", one(config+".yml", path+": /k\n---\nspring.config.activate.on-cloud-platform: kubernetes\n"+path+": /k8s\n"), "GET /k/x SM-V1"},
		{"a cloud platform document alone", one(config+".yml", "a: 1\n---\nspring.config.activate.on-cloud-platform: kubernetes\n"+path+": /k8s\n"), "GET …/x"},
		{"a negated profile", one(config+".yml", "spring.config.activate.on-profile: '!prod'\n"+path+": /np\n"), "GET /np/x SM-V1"},
		{"a condition that is not read", one(config+".yml", "spring.config.activate.on-profile: 'a & b | c'\n"+path+": /np\n"), "GET …/x"},
		{"old names on Spring Boot 3", one(config+".properties", "server.context-path=/old\nserver.servlet-path=/s\nserver.servlet.path=/t\n"), "GET /x"},
		{"old names on Spring Boot 1", one("pom.xml", boot("1.5.22.RELEASE"), config+".properties", "server.context-path=/old\nserver.servlet-path=/s\n"), "GET /old/s/x SM-V1"},
		{"new names on Spring Boot 1", one("pom.xml", boot("1.5.22.RELEASE"), config+".properties", path+"=/new\n"), "GET /x"},
		{"old names and no version", one("pom.xml", pom("app"), config+".properties", "server.context-path=/old\n"), "GET …/x"},
		{"new names and no version", one("pom.xml", pom("app"), config+".properties", path+"=/new\n"), "GET /new/x SM-V1"},
		{"a prefix without a slash", one(config+".properties", path+"=api\n"), "GET …/x"},
		{"configuration beside the sources", one("config/application.properties", path+"=/outside\n"), "GET …/x"},
		{"a property file added in code", one(src("", "P"), "package a;\n@org.springframework.context.annotation.PropertySource(\"classpath:extra.properties\") class P {}\n", "src/main/resources/extra.properties", path+"=/extra\n"), "GET /extra/x SM-V1"},
		{"the context path set in code", one(src("", "W"), "package a;\nclass W { void customize(F f) { f.setContextPath(\"/customized\"); } }\n"), "GET …/x"},
		{"the setting written in code", one(src("", "W"), "package a;\nclass W { void m() { System.setProperty(\"server.servlet.context-path\", \"/p\"); } }\n"), "GET …/x"},
		{"the setting read in code", one(src("", "W"), "package a;\nclass W { void m(E e) { e.getProperty(\"server.servlet.context-path\"); } }\n"), "GET /x"},
		// Which applications register a controller.
		{"scan filters", map[string]string{src("", "App"): strings.Replace(app, "@SpringBootApplication", "@SpringBootApplication @ComponentScan(excludeFilters = @ComponentScan.Filter(X.class))", 1), src("", "C"): controller}, "GET /x SM-V5"},
		{"scan classes", map[string]string{src("", "App"): strings.Replace(app, "@SpringBootApplication", "@SpringBootApplication(scanBasePackageClasses = App.class)", 1), src("", "C"): controller}, "GET /x SM-V5"},
		{"a module the application does not depend on", map[string]string{src("gw/", "App"): app, "gw/" + config + ".properties": path + "=/gw-ctx\n", src("lib/", "C"): controller, "gw/pom.xml": pom("gw"), "lib/pom.xml": pom("lib")}, "GET /x SM-V5"},
		{"a module it depends on through another", map[string]string{src("gw/", "App"): app, "gw/" + config + ".properties": path + "=/gw-ctx\n", src("lib/", "C"): controller, "gw/pom.xml": pom("gw", "mid"), "mid/pom.xml": pom("mid", "lib"), "lib/pom.xml": pom("lib")}, "GET /gw-ctx/x SM-V1"},
		// The second review: configuration that reaches the application from
		// elsewhere (R1 to R6, R8, R12) and the neighbours that do not.
		{"an included profile in a module it depends on", two("app-common.yml", config+".yml", "spring.profiles.include: common\n", "lib/"+config+"-common.yml", path+": /common\n"), "GET /common/x SM-V1"},
		{"the default file in a module it depends on", two("", "lib/"+config+".yml", path+": /fromlib\n"), "GET /fromlib/x SM-V1"},
		{"its own default file hides the module's", two("", "app/"+config+".yml", "a: 1\n", "lib/"+config+".yml", path+": /fromlib\n"), "GET /x"},
		{"a property source of a scanned class of the module", two("", "lib/src/main/java/a/P.java", "package a;\n@org.springframework.context.annotation.PropertySource(\"classpath:web.properties\") class P {}\n", "lib/src/main/resources/web.properties", path+"=/ps\n"), "GET /ps/x SM-V1"},
		{"an optional import in the module", two("", "app/"+config+".yml", "spring.config.import: optional:classpath:shared2.yml\n", "lib/src/main/resources/shared2.yml", path+": /shared\n"), "GET /shared/x SM-V1"},
		{"a property source in YAML that sets no path", one(src("", "P"), "package a;\n@org.springframework.context.annotation.PropertySource(\"classpath:gen.yml\") class P {}\n", "src/main/resources/gen.yml", "gen:\n  author: x\n"), "GET /x"},
		{"a property source in YAML that sets a path", one(src("", "P"), "package a;\n@org.springframework.context.annotation.PropertySource(value = \"classpath:gen.yml\", factory = F.class) class P {}\n", "src/main/resources/gen.yml", "server:\n  servlet:\n    context-path: /gen\n"), "GET …/x"},
		{"a file of the module nothing names", two("", "lib/src/main/resources/web.properties", path+"=/ps\n"), "GET …/x"},
		{"a module it does not depend on", two("", "other/pom.xml", pom("other"), "other/"+config+".yml", path+": /other\n"), "GET /x"},
		{"a resource folder of the build", one("pom.xml", strings.Replace(boot("3.5.7"), "</artifactId></project>", "</artifactId><build><resources><resource><directory>src/main/conf</directory></resource></resources></build></project>", 1), "src/main/conf/application.yml", path+": /conf\n"), "GET …/x"},
		{"a resource folder outside the module", map[string]string{src("one/", "App"): app, src("one/", "C"): controller, "one/pom.xml": strings.Replace(pom("one"), "</project>", "<build><resources><resource><directory>../two/conf/${env}</directory></resource></resources></build></project>", 1), "two/pom.xml": pom("two"), "two/conf/dev/application.yml": path + ": /conf\n"}, "GET …/x"},
		{"a folder beside the resources", one("src/main/resources/env/dev/application.yml", path+": /env\n"), "GET …/x"},
		{"the same prefix in another folder", one(config+".yml", path+": /p\n", "src/main/resources/env/dev/application.yml", path+": /p\n"), "GET /p/x SM-V1"},
		{"a server factory with a context path", one(src("", "W"), "package a;\nclass W { Object f() { return new TomcatServletWebServerFactory(\"/ctor\", 0); } }\n"), "GET …/x"},
		{"a server factory with a port", one(src("", "W"), "package a;\nclass W { Object f() { return new TomcatServletWebServerFactory(8080); } }\n"), "GET /x"},
		{"another configuration name", one(src("", "W"), "package a;\nclass W { void f() { System.setProperty(\"spring.config.name\", \"shop\"); } }\n", "src/main/resources/shop.yml", path+": /shop\n"), "GET …/x"},
		{"another configuration name by the builder", one(src("", "W"), "package a;\nclass W { void f(B b) { b.properties(\"spring.config.name:shop8\"); } }\n", "src/main/resources/shop8.yml", path+": /shop\n"), "GET …/x"},
		{"default properties by a constant", one(src("", "W"), "package a;\nclass W { static final String KEY = \"server.servlet.context-path\"; void f(A a) { a.setDefaultProperties(Map.of(KEY, \"/dp\")); } }\n"), "GET …/x"},
		{"an argument in an array", one(src("", "W"), "package a;\nclass W { void f() { String[] args = {\"--server.servlet.context-path=/arr\"}; } }\n"), "GET …/x"},
		{"default properties that set no path", one(src("", "W"), "package a;\nclass W { void f(A a) { a.setDefaultProperties(Map.of(\"spring.profiles.default\", \"dev\")); } }\n"), "GET /x"},
		{"the environment of its Dockerfile", one("Dockerfile", "FROM eclipse-temurin:21\nENV SERVER_SERVLET_CONTEXT_PATH=/env\n"), "GET /env/x SM-V1"},
		{"the environment of a build stage", one("Dockerfile", "FROM a AS b\nENV SERVER_SERVLET_CONTEXT_PATH=/env\nFROM c\n"), "GET …/x"},
		{"an argument of its Dockerfile", one("Dockerfile", "FROM eclipse-temurin:21\nENV SERVER_SERVLET_CONTEXT_PATH=/env\nCMD [\"java\", \"-jar\", \"app.jar\", \"--server.servlet.context-path=/arg\"]\n"), "GET /arg/x SM-V1"},
		{"the environment of its Compose service", compose("    environment:\n      SERVER_SERVLET_CONTEXT_PATH: /over\n", "app/"+config+".yml", path+": /base\n"), "GET /over/x SM-V1"},
		{"the env file of its Compose service", compose("    env_file: app.env\n", "app.env", "SERVER_SERVLET_CONTEXT_PATH=/envfile\n"), "GET /envfile/x SM-V1"},
		{"a variable in Compose", compose("    environment:\n      - SERVER_SERVLET_CONTEXT_PATH=${CTX}\n"), "GET …/x"},
		{"the environment of another Compose service", compose("  other:\n    build: ./other\n    environment:\n      SERVER_SERVLET_CONTEXT_PATH: /other\n", "other/index.js", "1\n"), "GET /x"},
		{"a Kubernetes manifest", one("k8s/app.yaml", "kind: Deployment\nspec:\n  template:\n    spec:\n      containers:\n        - env:\n            - name: SERVER_SERVLET_CONTEXT_PATH\n              value: /k\n"), "GET …/x"},
		{"a ConfigMap that holds a file", one("k8s/map.yaml", "kind: ConfigMap\ndata:\n  application.yml: |\n    server:\n      servlet:\n        context-path: /map\n"), "GET …/x"},
		{"a script that starts the application", one("run.sh", "java -Dserver.servlet.context-path=/s -jar app.jar\n"), "GET …/x"},
		{"prose that names the setting", one("README.md", "Run with --server.servlet.context-path=/s\n"), "GET /x"},
		{"a comment that names the setting", one("run.sh", "# java -Dserver.servlet.context-path=/s\n"), "GET /x"},
		{"a file that reads the setting", one("src/main/resources/log.yml", "url: http://localhost${server.servlet.context-path}\n"), "GET /x"},
		{"a context path of the management server", one(config+".yml", "management:\n  server:\n    base-path: /m\n"), "GET /x"},
		{"JSON in the environment", one("run.sh", "export SPRING_APPLICATION_JSON='{\"server\":{\"servlet\":{\"context-path\":\"/j\"}}}'\n"), "GET …/x"},
		{"another configuration location", one("run.sh", "java -jar app.jar --spring.config.location=file:/etc/app/\n"), "GET …/x"},
		{"a WebFlux prefix behind a gateway starter", one("pom.xml", strings.Replace(boot("3.5.7"), "</project>", "<dependencies><dependency><groupId>org.springframework.cloud</groupId><artifactId>spring-cloud-starter-gateway</artifactId></dependency></dependencies></project>", 1), config+".yml", "spring.webflux.base-path: /base\n"), "GET …/x"},
		{"a WebFlux prefix of a servlet application", one("pom.xml", strings.Replace(boot("3.5.7"), "</project>", "<dependencies><dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-web</artifactId></dependency></dependencies></project>", 1), config+".yml", "spring.webflux.base-path: /base\n"), "GET /x"},
		{"an optional module", map[string]string{src("app/", "App"): app, src("lib/", "C"): controller, "app/" + config + ".yml": path + ": /p\n", "app/pom.xml": pom("app", "mid"), "mid/pom.xml": strings.Replace(pom("mid", "lib"), "<version>1</version></dependency>", "<version>1</version><optional>true</optional></dependency>", 1), "lib/pom.xml": pom("lib")}, "GET /x SM-V5"},
		{"a provided module", map[string]string{src("app/", "App"): app, src("lib/", "C"): controller, "app/" + config + ".yml": path + ": /p\n", "app/pom.xml": strings.Replace(pom("app", "lib"), "<version>1</version></dependency>", "<version>1</version><scope>provided</scope></dependency>", 1), "lib/pom.xml": pom("lib")}, "GET /x SM-V5"},
		{"a compileOnly project", map[string]string{"settings.gradle": "include 'app', 'lib'\n", src("app/", "App"): app, src("lib/", "C"): controller, "app/build.gradle": "dependencies {\n  compileOnly project(':lib')\n}\n", "lib/build.gradle": ""}, "GET /x SM-V5"},
		{"the builder runs a profile", one(src("", "W"), "package a;\nclass W { void f(B b) { b.profiles(\"prod\"); } }\n", config+"-prod.yml", path+": /prod\n"), "GET …/x"},
		{"additional profiles", one(src("", "W"), "package a;\nclass W { void f(B b) { b.setAdditionalProfiles(\"prod\"); } }\n", config+"-prod.yml", path+": /prod\n"), "GET …/x"},
		{"a Dockerfile runs a profile", one("Dockerfile", "FROM a\nENV SPRING_PROFILES_ACTIVE=prod\n", config+"-prod.yml", path+": /prod\n"), "GET …/x"},
		{"a Dockerfile runs another profile", one("Dockerfile", "FROM a\nENV SPRING_PROFILES_ACTIVE=test\n", config+"-prod.yml", path+": /prod\n"), "GET /x SM-V7"},
		{"a bootstrap file names a server", one("src/main/resources/bootstrap.yml", "spring:\n  cloud:\n    config:\n      uri: http://localhost:8888\n"), "GET /x SM-V8"},
		{"a bootstrap file turns the server off", one("src/main/resources/bootstrap.yml", "spring.cloud.config.enabled: false\n"), "GET /x"},
		{"the starter of a server", one("pom.xml", strings.Replace(boot("3.5.7"), "</project>", "<dependencies><dependency><groupId>org.springframework.cloud</groupId><artifactId>spring-cloud-starter-config</artifactId></dependency></dependencies></project>", 1)), "GET /x SM-V8"},
		{"an import of a profile that is not the repository's", one(config+".yml", "spring.config.import: 'optional:configserver:'\n---\nspring:\n  config:\n    activate:\n      on-profile: k8s\n    import: optional:file:/config/app.yml\n"), "GET /x SM-V8 SM-V9"},
		{"an import that is not in the repository", one(config+".yml", "spring.config.import: file:/config/app.yml\n"), "GET /x SM-V9"},
		{"such an import beside the application's prefix", one(config+".yml", "spring.config.import: optional:file:/config/app.yml\n"+path+": /p\n"), "GET …/x"},
		{"such an import beside a prefix elsewhere in the repository", one(config+".yml", "spring.config.import: optional:file:/config/app.yml\n", "other/pom.xml", pom("other"), "other/conf/app.yml", path+": /p\n"), "GET …/x"},
		{"such an import beside another application's own prefix", one(config+".yml", "spring.config.import: optional:file:/config/app.yml\n", "other/pom.xml", pom("other"), "other/src/main/java/b/App.java", strings.Replace(app, "package a", "package b", 1), "other/"+config+".yml", path+": /p\n"), "GET /x SM-V9"},
		{"such an import beside an empty prefix", one(config+".yml", "spring.config.import: optional:file:/config/app.yml\n"+path+": /\n"), "GET /x SM-V9"},
		{"an import by a placeholder that the repository may hold", one(config+".yml", "spring.config.import: classpath:app-${env}.yml\n", "src/main/resources/app-dev.yml", "a: 1\n"), "GET …/x"},
		{"an import by a placeholder that the repository doesn't hold", one(config+".yml", "spring.config.import: classpath:app-${env}.yml\n"), "GET /x SM-V9"},
		{"a body on the interface method, without @Override", one(src("", "C"), "package a;\n"+springImports+"import org.springframework.stereotype.Controller;\n@Controller class C implements I { @GetMapping(\"/x\") public String x() { return \"\"; } }\n", src("", "I"), "package a;\n"+springImports+"interface I { @ResponseBody String x(); }\n"), "GET /x"},
		{"a body on another interface method", one(src("", "C"), "package a;\n"+springImports+"import org.springframework.stereotype.Controller;\n@Controller class C implements I { @GetMapping(\"/x\") public String x() { return \"\"; } }\n", src("", "I"), "package a;\n"+springImports+"interface I { @ResponseBody String y(); }\n"), ""},
		{"a view of Spring's own", one(src("", "C"), "package a;\n"+springImports+"import org.springframework.web.servlet.view.InternalResourceView;\n@RestController class C { @GetMapping(\"/x\") InternalResourceView x() { return null; } }\n"), ""},
		{"a server whose files are in the repository", served("shop.yml", "a: 1\n"), "GET /x"},
		{"a server whose files set a prefix", served("shop.yml", path+": /remote\n"), "GET /remote/x SM-V1"},
		{"a server whose files set one for a profile", served("shop-prod.yml", path+": /remote\n"), "GET …/x"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := springPaths(springTree(t, c.files)); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
		})
	}
}

// TestSpringOrderAcrossApplications: Spring's order between patterns decides
// inside one application, and says nothing between two (row SM-L4).
func TestSpringOrderAcrossApplications(t *testing.T) {
	links := func(second string) int {
		files := map[string]string{"web/package.json": "{\"name\": \"web\"}\n", "web/calls.ts": "export const c = () => fetch(\"/pair/1/x\");\n",
			"one/pom.xml": springBootPOM("3.5.7"), "two/pom.xml": springBootPOM("3.5.7")}
		for module, pattern := range map[string]string{"one": "/pair/*/x", second: "/pair/{id}/x"} {
			class := "Star"
			if pattern == "/pair/{id}/x" {
				class = "Id"
			}
			files[module+"/src/main/java/a/App.java"] = "package a;\n" + springImports + "@SpringBootApplication class App {}\n"
			files[module+"/src/main/java/a/"+class+".java"] = "package a;\n" + springImports + "@RestController class " + class + " { @GetMapping(\"" + pattern + "\") String x() { return \"\"; } }\n"
		}
		if second == "one" {
			files["one/src/main/java/a/Star.java"] = "package a;\n" + springImports + "@RestController class Star { @GetMapping(\"/pair/*/x\") String x() { return \"\"; } }\n"
		}
		n := 0
		for _, e := range springTree(t, files).Edges {
			if e.Kind == "calls_route" {
				n++
			}
		}
		return n
	}
	if n := links("one"); n != 1 {
		t.Errorf("one application: %d links, want 1", n)
	}
	if n := links("two"); n != 0 {
		t.Errorf("two applications: %d links, want none", n)
	}
}
