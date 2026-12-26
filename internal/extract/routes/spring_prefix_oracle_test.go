package routes_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// prefixCase is one application and how it is started.
type prefixCase struct {
	files     map[string]string
	env       []string
	jvm, args []string
}

// prefixCases combines the ways of setting a path prefix with the places
// they can stand in and with a prefix in the application's own file.
func prefixCases(boot string) map[string]prefixCase {
	const key = "server.servlet.context-path"
	app := func(main, more string) string {
		constant := ""
		if strings.Contains(main, "KEY") {
			// Only where it is used: the name alone is a mention.
			constant = "    static final String KEY = \"server.servlet.context-path\";\n\n"
		}
		return "package app;\n\nimport java.util.Map;\nimport org.springframework.boot.SpringApplication;\nimport org.springframework.boot.autoconfigure.SpringBootApplication;\nimport org.springframework.boot.builder.SpringApplicationBuilder;\n\n" +
			"@SpringBootApplication\npublic class App {\n" + constant + "    public static void main(String[] args) {\n        " + main + "\n    }\n}\n" + more
	}
	const plain = "SpringApplication.run(App.class, args);"
	const controller = "package app;\n\nimport org.springframework.web.bind.annotation.GetMapping;\nimport org.springframework.web.bind.annotation.RestController;\n\n@RestController\nclass C {\n    @GetMapping(\"/x\")\n    String x() {\n        return \"\";\n    }\n}\n"
	pom := "<project><parent><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-parent</artifactId><version>" + boot + "</version></parent><groupId>g</groupId><artifactId>app</artifactId><dependencies>" +
		"<dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter-web</artifactId></dependency><dependency><groupId>g</groupId><artifactId>lib</artifactId><version>1</version></dependency></dependencies></project>"
	out := map[string]prefixCase{}
	add := func(name string, c prefixCase) {
		for _, base := range []string{"", "/base"} {
			files := map[string]string{"app/pom.xml": pom, "lib/pom.xml": "<project><groupId>g</groupId><artifactId>lib</artifactId><version>1</version></project>",
				"app/src/main/java/app/App.java": app(plain, ""), "app/src/main/java/app/C.java": controller, "app/Dockerfile": "FROM eclipse-temurin:21\nCMD [\"java\", \"-jar\", \"app.jar\"]\n"}
			for n, text := range c.files {
				files[n] = text
			}
			full := name
			if base != "" {
				const own = "app/src/main/resources/application.properties"
				files[own] = files[own] + "\n" + key + "=" + base + "\n"
				full += "-base"
			}
			out[full] = prefixCase{files, c.env, c.jvm, c.args}
		}
	}
	one := func(name, text string) map[string]string { return map[string]string{name: text} }
	add("nothing", prefixCase{})
	spellings := map[string]string{"dashed": key + ": /p\n", "camel": "server.servlet.contextPath: /p\n", "underscore": "server.servlet.context_path: /p\n", "nested": "server:\n  servlet:\n    context-path: /p\n", "servlet": "spring.mvc.servlet.path: /s\n", "mixed": "server:\n  servlet.contextPath: /p\n"}
	for spelling, text := range spellings {
		for place, folder := range map[string]string{"own": "app/src/main/resources/", "ownconfig": "app/src/main/resources/config/", "lib": "lib/src/main/resources/", "libconfig": "lib/src/main/resources/config/"} {
			add("file-"+spelling+"-"+place, prefixCase{files: one(folder+"application.yml", text)})
		}
	}
	for place, folder := range map[string]string{"own": "app/src/main/resources/", "lib": "lib/src/main/resources/"} {
		include := "app/src/main/resources/application.yml"
		add("include-"+place, prefixCase{files: map[string]string{include: "spring.profiles.include: common\n", folder + "application-common.yml": key + ": /p\n"}})
		add("active-"+place, prefixCase{files: map[string]string{include: "spring.profiles.active: dev\n", folder + "application-dev.yml": key + ": /p\n"}})
		add("import-"+place, prefixCase{files: map[string]string{include: "spring.config.import: optional:classpath:web.yml\n", folder + "web.yml": key + ": /p\n"}})
		add("source-"+place, prefixCase{files: map[string]string{"app/src/main/java/app/P.java": "package app;\n\n@org.springframework.context.annotation.Configuration\n@org.springframework.context.annotation.PropertySource(\"classpath:web.properties\")\nclass P {\n}\n", folder + "web.properties": key + "=/p\n"}})
		add("unused-"+place, prefixCase{files: one(folder+"web.yml", key+": /p\n")})
		add("name-"+place, prefixCase{files: map[string]string{"app/src/main/java/app/App.java": app("System.setProperty(\"spring.config.name\", \"shop\");\n        "+plain, ""), folder + "shop.yml": key + ": /p\n"}})
		add("profile-env-"+place, prefixCase{files: map[string]string{"app/Dockerfile": "FROM eclipse-temurin:21\nENV SPRING_PROFILES_ACTIVE=prod\n", folder + "application-prod.yml": key + ": /p\n"}, env: []string{"SPRING_PROFILES_ACTIVE=prod"}})
		add("profile-code-"+place, prefixCase{files: map[string]string{"app/src/main/java/app/App.java": app("new SpringApplicationBuilder(App.class).profiles(\"prod\").run(args);", ""), folder + "application-prod.yml": key + ": /p\n"}})
	}
	for name, main := range map[string]string{
		"property":   "System.setProperty(\"" + key + "\", \"/p\");\n        " + plain,
		"constant":   "System.setProperty(KEY, \"/p\");\n        " + plain,
		"defaults":   "SpringApplication a = new SpringApplication(App.class);\n        a.setDefaultProperties(Map.of(KEY, \"/p\"));\n        a.run(args);",
		"array":      "String[] more = {\"--" + key + "=/p\"};\n        SpringApplication.run(App.class, more);",
		"builder":    "new SpringApplicationBuilder(App.class).properties(\"" + key + ":/p\").run(args);",
		"additional": "SpringApplication a = new SpringApplication(App.class);\n        a.setAdditionalProfiles(\"none\");\n        a.run(args);",
	} {
		add("code-"+name, prefixCase{files: one("app/src/main/java/app/App.java", app(main, ""))})
	}
	bean := func(body string) map[string]string {
		return one("app/src/main/java/app/W.java", "package app;\n\nimport org.springframework.boot.web.embedded.tomcat.TomcatServletWebServerFactory;\nimport org.springframework.boot.web.server.WebServerFactoryCustomizer;\nimport org.springframework.boot.web.servlet.server.ConfigurableServletWebServerFactory;\nimport org.springframework.context.annotation.Bean;\nimport org.springframework.context.annotation.Configuration;\nimport org.springframework.web.servlet.config.annotation.PathMatchConfigurer;\nimport org.springframework.web.servlet.config.annotation.WebMvcConfigurer;\n\n"+body)
	}
	add("bean-factory", prefixCase{files: bean("@Configuration\nclass W {\n    @Bean\n    TomcatServletWebServerFactory f() {\n        return new TomcatServletWebServerFactory(\"/p\", 0);\n    }\n}\n")})
	add("bean-customizer", prefixCase{files: bean("@Configuration\nclass W implements WebServerFactoryCustomizer<ConfigurableServletWebServerFactory> {\n    @Override\n    public void customize(ConfigurableServletWebServerFactory f) {\n        f.setContextPath(\"/p\");\n    }\n}\n")})
	add("bean-prefix", prefixCase{files: bean("@Configuration\nclass W implements WebMvcConfigurer {\n    @Override\n    public void configurePathMatch(PathMatchConfigurer c) {\n        c.addPathPrefix(\"/p\", t -> true);\n    }\n}\n")})
	add("docker-env", prefixCase{files: one("app/Dockerfile", "FROM eclipse-temurin:21\nENV SERVER_SERVLET_CONTEXT_PATH=/p\n"), env: []string{"SERVER_SERVLET_CONTEXT_PATH=/p"}})
	add("docker-env-short", prefixCase{files: one("app/Dockerfile", "FROM eclipse-temurin:21\nENV SERVER_SERVLET_CONTEXTPATH /p\n"), env: []string{"SERVER_SERVLET_CONTEXTPATH=/p"}})
	add("docker-argument", prefixCase{files: one("app/Dockerfile", "FROM eclipse-temurin:21\nENTRYPOINT [\"java\", \"-jar\", \"app.jar\", \"--"+key+"=/p\"]\n"), args: []string{"--" + key + "=/p"}})
	add("docker-java-option", prefixCase{files: one("app/Dockerfile", "FROM eclipse-temurin:21\nENV JAVA_TOOL_OPTIONS=\"-D"+key+"=/p\"\n"), jvm: []string{"-D" + key + "=/p"}})
	add("docker-both", prefixCase{files: one("app/Dockerfile", "FROM eclipse-temurin:21\nENV SERVER_SERVLET_CONTEXT_PATH=/base\nCMD java -jar app.jar --"+key+"=/p\n"), env: []string{"SERVER_SERVLET_CONTEXT_PATH=/base"}, args: []string{"--" + key + "=/p"}})
	const own = "app/src/main/resources/application.yml"
	add("missing-default", prefixCase{files: one(own, "spring.config.import: optional:file:/graphvein-none/app.yml\n")})
	add("missing-profile", prefixCase{files: one(own, "a: 1\n---\nspring:\n  config:\n    activate:\n      on-profile: k8s\n    import: optional:file:/graphvein-none/app.yml\n")})
	add("missing-profile-active", prefixCase{files: map[string]string{own: "a: 1\n---\nspring:\n  config:\n    activate:\n      on-profile: k8s\n    import: optional:file:/graphvein-none/app.yml\n", "app/Dockerfile": "FROM eclipse-temurin:21\nENV SPRING_PROFILES_ACTIVE=k8s\n"}, env: []string{"SPRING_PROFILES_ACTIVE=k8s"}})
	// The file that is mounted there stands elsewhere in the repository.
	add("missing-mounted", prefixCase{files: map[string]string{own: "spring.config.import: optional:file:${CONF:/config}/app.yml\n", "deploy/app.yml": key + ": /p\n"}, env: []string{"CONF=../../../cases/missing-mounted/tree/deploy"}})
	const service = "services:\n  app:\n    build: ./app\n"
	add("compose-env", prefixCase{files: one("docker-compose.yml", service+"    environment:\n      SERVER_SERVLET_CONTEXT_PATH: /p\n"), env: []string{"SERVER_SERVLET_CONTEXT_PATH=/p"}})
	add("compose-list", prefixCase{files: one("docker-compose.yml", service+"    environment:\n      - SPRING_MVC_SERVLET_PATH=/s\n"), env: []string{"SPRING_MVC_SERVLET_PATH=/s"}})
	add("compose-env-file", prefixCase{files: map[string]string{"docker-compose.yml": service + "    env_file: app.env\n", "app.env": "SERVER_SERVLET_CONTEXT_PATH=/p\n"}, env: []string{"SERVER_SERVLET_CONTEXT_PATH=/p"}})
	add("compose-command", prefixCase{files: one("docker-compose.yml", service+"    command: java -jar app.jar --"+key+"=/p\n"), args: []string{"--" + key + "=/p"}})
	add("compose-profile", prefixCase{files: map[string]string{"docker-compose.yml": service + "    environment:\n      SPRING_PROFILES_ACTIVE: prod\n", "app/src/main/resources/application-prod.yml": key + ": /p\n"}, env: []string{"SPRING_PROFILES_ACTIVE=prod"}})
	add("compose-json", prefixCase{files: one("docker-compose.yml", service+"    environment:\n      SPRING_APPLICATION_JSON: '{\"server\":{\"servlet\":{\"context-path\":\"/p\"}}}'\n"), env: []string{"SPRING_APPLICATION_JSON={\"server\":{\"servlet\":{\"context-path\":\"/p\"}}}"}})
	add("kubernetes", prefixCase{files: one("deploy/app.yaml", "kind: Deployment\nspec:\n  template:\n    spec:\n      containers:\n        - name: app\n          env:\n            - name: SERVER_SERVLET_CONTEXT_PATH\n              value: /p\n"), env: []string{"SERVER_SERVLET_CONTEXT_PATH=/p"}})
	add("script-option", prefixCase{files: one("run.sh", "java -D"+key+"=/p -jar app.jar\n"), jvm: []string{"-D" + key + "=/p"}})
	add("script-argument", prefixCase{files: one("app/run.sh", "java -jar app.jar --"+key+"=/p\n"), args: []string{"--" + key + "=/p"}})
	add("script-location", prefixCase{files: map[string]string{"run.sh": "java -jar app.jar --spring.config.additional-location=classpath:/more/\n", "app/src/main/resources/more/application.yml": key + ": /p\n"}, args: []string{"--spring.config.additional-location=classpath:/more/"}})
	return out
}

// TestSpringPrefixOracle is the Go half of scripts/oracle/spring_prefix.sh:
// whatever sets a prefix and wherever it stands, a path the reader states
// is the one the started application answers.
func TestSpringPrefixOracle(t *testing.T) {
	phase, dir := os.Getenv("GRAPHVEIN_SPRING_PREFIX_PHASE"), os.Getenv("GRAPHVEIN_SPRING_ORACLE_DIR")
	if phase == "" || dir == "" {
		t.Skip("run by scripts/oracle/spring_prefix.sh")
	}
	for _, version := range []string{"2.7.18", "3.5.7"} {
		cases := prefixCases(version)
		names := make([]string, 0, len(cases))
		for name := range cases {
			names = append(names, name)
		}
		sort.Strings(names)
		if phase == "probes" {
			files := map[string]string{}
			for name, c := range cases {
				for file, text := range c.files {
					files[name+"/tree/"+file] = text
				}
				files[name+"/env"], files[name+"/jvm"], files[name+"/args"] = strings.Join(c.env, "\n")+"\n", strings.Join(c.jvm, "\n")+"\n", strings.Join(c.args, "\n")+"\n"
			}
			writeTree(t, filepath.Join(dir, "cases"), files)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "prefix-"+version+".out"))
		if err != nil {
			t.Fatal(err)
		}
		answers := map[string]string{}
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			name, answer, _ := strings.Cut(line, " ")
			answers[name] = answer
		}
		facts, assumed, unknown, wrong := 0, 0, 0, 0
		for _, name := range names {
			answer, ok := answers[name]
			if !ok || strings.HasPrefix(answer, "!") || answer == "none" {
				t.Errorf("%s %s: no answer (%s)", version, name, answer)
				continue
			}
			got := springPaths(springTree(t, cases[name].files))
			// Cases that must be decided: a reader that knows nothing agrees
			// with everything.
			if want := map[string]string{"nothing": "GET /x", "nothing-base": "GET /base/x SM-V1", "file-dashed-lib": "GET /p/x SM-V1", "compose-env-base": "GET /p/x SM-V1", "docker-argument": "GET /p/x SM-V1", "missing-default": "GET /x SM-V9", "missing-profile": "GET /x SM-V9", "missing-default-base": "GET …/x", "missing-mounted": "GET …/x"}[name]; want != "" && got != want {
				t.Errorf("%s %s: read %s, want %s", version, name, got, want)
			}
			path, assumes, _ := strings.Cut(strings.TrimPrefix(got, "GET "), " ")
			switch {
			case strings.HasPrefix(path, "…"):
				unknown++
				continue
			case assumes == "":
				facts++
			default:
				assumed++
			}
			t.Logf("%s %s: %s", version, name, got)
			if want := strings.TrimPrefix(answer, "at:") + "/x"; path != want {
				wrong++
				t.Errorf("%s %s: read %s, the application answers at %s", version, name, got, want)
			}
		}
		t.Logf("spring_prefix: Spring Boot %s: %d applications: %d facts, %d with a prefix or an assumption, %d not known, %d disagreements", version, len(names), facts, assumed, unknown, wrong)
	}
}
