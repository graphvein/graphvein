package routes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file is the closed rule of row SM-P6: every scanned text file of the
// repository is searched for the names that set, choose or import Spring
// Boot configuration. A path without a prefix is a fact only when no such
// mention can reach the application, or every one is read and placed.

// Kinds of mentions.
const (
	mentionPath     = "path"     // sets a path prefix
	mentionFiles    = "files"    // chooses other configuration files
	mentionProfiles = "profiles" // chooses profiles
	mentionServer   = "server"   // names a configuration server
)

// springMention is one place that names a setting.
type springMention struct {
	file string
	line int
	kind string
	// key is the setting in canonical spelling, "" when only its last part
	// is known.
	key string
	// value is the text it is set to; literal says that it is read whole.
	value   string
	literal bool
	// argument marks a command-line argument, which stands over the
	// environment.
	argument bool
	// text is what follows the name on its line.
	text string
}

func (m springMention) at() string { return m.file + ":" + strconv.Itoa(m.line) }

// springSettingNames are the settings by canonical spelling and kind; the
// environment form of each is matched too.
var springSettingNames = map[string]string{
	"server.servlet.contextpath": mentionPath, "server.contextpath": mentionPath, "server.servletpath": mentionPath,
	"spring.mvc.servlet.path": mentionPath, "spring.webflux.basepath": mentionPath, "spring.application.json": mentionFiles,
	"spring.config.name": mentionFiles, "spring.config.location": mentionFiles, "spring.config.additionallocation": mentionFiles, "spring.config.import": mentionFiles,
	"spring.profiles.active": mentionProfiles, "spring.profiles.include": mentionProfiles, "spring.profiles.default": mentionProfiles,
}

// springServerNames start the settings of a configuration server's client.
var springServerNames = []string{"spring.cloud.config.", "spring.cloud.nacos.config.", "spring.cloud.consul.", "spring.cloud.zookeeper.", "apollo."}

var (
	springNamed = regexp.MustCompile(`(?i)(\$\{)?(?:(--|-D)["']?|\b)(server[._]servlet[._]context[-_]?path|server[._]context[-_]?path|server[._]servlet[-_]?path|spring[._]mvc[._]servlet[._]path|spring[._]webflux[._]base[-_]?path|` +
		`spring[._]application[._]json|spring[._]config[._](?:name|location|additional[-_]?location|import)|spring[._]profiles[._](?:active|include|default)|spring[._]cloud[._](?:config|nacos[._]config|consul|zookeeper)[._][a-z0-9._-]+)\b(.*)$`)
	springNested = regexp.MustCompile(`(?i)^\s*(?:-\s+)?["']?context[-_]?path["']?\s*[:=](.*)$`)
	springQuick  = springPattern{regexp.MustCompile(`(?i)context[-_]?path|servlet|base[-_]?path|spring|apollo`), []string{"contextpath", "context-path", "context_path", "servlet", "basepath", "base-path", "base_path", "spring", "apollo"}}
	springValue  = regexp.MustCompile(`^\s*["']?\s*(?:[:=,]\s*|\s+)?(?:"([^"]*)"|'([^']*)'|([^\s"',;\]}]*))`)
	springCode   = regexp.MustCompile(`\bcontextPath\s*=|\bsetContextPath\b|\baddPathPrefix\b|ServletWebServerFactory\s*\(\s*"|\bgetMappingForMethod\b`)
	springReads  = regexp.MustCompile(`getProperty|@Value|getRequiredProperty|containsProperty`)
)

// springProse are files that describe and configure nothing.
var springProse = map[string]bool{".md": true, ".markdown": true, ".mdx": true, ".adoc": true, ".asciidoc": true, ".rst": true, ".textile": true}

// springSettingOf turns SERVER_SERVLET_CONTEXT_PATH and its spellings
// into the canonical setting; "" for a name that is none.
func springSettingOf(name string) string {
	flat := func(s string) string {
		return strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(s))
	}
	want := flat(name)
	for key := range springSettingNames {
		if flat(key) == want {
			return key
		}
	}
	return ""
}

func springServerKey(name string) bool {
	name = strings.ToLower(strings.NewReplacer("_", ".").Replace(name))
	if strings.HasPrefix(name, "spring.cloud.config.server.") {
		return false // the server itself
	}
	return slices.ContainsFunc(springServerNames, func(p string) bool { return strings.HasPrefix(name, p) })
}

// springMentions searches the repository. Java sources are read from their
// syntax (row SM-P5), tests and prose are left out.
func springMentions(sources map[string][]byte, rules testscope.Rules) []springMention {
	var out []springMention
	files := make([]string, 0, len(sources))
	for file := range sources {
		files = append(files, file)
	}
	sort.Strings(files)
	for _, file := range files {
		ext := strings.ToLower(path.Ext(file))
		if ext == ".java" || springProse[ext] || !springQuick.match(newSpringSearched(sources[file])) || testscope.Classify(file, rules) == testscope.Test {
			continue
		}
		out = append(out, springMentionsIn(file, ext, string(sources[file]))...)
	}
	return out
}

func springMentionsIn(file, ext, text string) []springMention {
	var out []springMention
	code := ext == ".kt" || ext == ".kts" || ext == ".groovy" || ext == ".scala"
	structured := ext == ".yml" || ext == ".yaml" || ext == ".json"
	seen := map[string]bool{}
	add := func(m springMention) {
		m.file = file
		key := strconv.Itoa(m.line) + m.kind + m.key
		if !seen[key] {
			seen[key] = true
			out = append(out, m)
		}
	}
	parsed := false
	if structured {
		parsed = springNodes(text, 0, 0, add)
	}
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "* ") || strings.HasPrefix(trimmed, "<!--") {
			continue
		}
		if code && springReads.MatchString(line) {
			continue
		}
		rest := line
		for rest != "" {
			m := springNamed.FindStringSubmatch(rest)
			if m == nil {
				break
			}
			rest = m[4]
			if m[1] != "" {
				continue // a reference reads the setting
			}
			mention := springMention{line: i + 1, text: m[4], argument: m[2] != ""}
			if springServerKey(m[3]) {
				mention.kind, mention.key = mentionServer, strings.ToLower(m[3])
			} else if mention.key = springSettingOf(m[3]); mention.key != "" {
				mention.kind = springSettingNames[mention.key]
			} else {
				continue
			}
			if v := springValue.FindStringSubmatch(m[4]); v != nil {
				mention.value = v[1] + v[2] + v[3]
				mention.literal = mention.value != "" && !strings.ContainsAny(mention.value, "$@%{<`(")
			}
			add(mention)
		}
		if code && springCode.MatchString(line) {
			add(springMention{line: i + 1, kind: mentionPath, text: line})
		}
		if !parsed && !code && (structured || ext == ".tpl" || ext == ".conf" || ext == ".toml" || ext == ".env" || ext == ".txt" || ext == "") {
			if m := springNested.FindStringSubmatch(line); m != nil {
				add(springMention{line: i + 1, kind: mentionPath, text: m[1]})
			}
		}
	}
	return out
}

// springNodes finds the settings of a YAML or JSON text by their full name,
// also in the texts it holds (the files of a ConfigMap). It reports whether
// the text parses.
func springNodes(text string, base, depth int, add func(springMention)) bool {
	d := yaml.NewDecoder(strings.NewReader(springFilter.ReplaceAllString(text, springFiltered+"$1")))
	for {
		var doc yaml.Node
		if err := d.Decode(&doc); err != nil {
			return err.Error() == "EOF"
		}
		var walk func(n *yaml.Node, name string, level int)
		walk = func(n *yaml.Node, name string, level int) {
			if level > 64 {
				return
			}
			switch n.Kind {
			case yaml.MappingNode:
				for i := 0; i+1 < len(n.Content); i += 2 {
					full := n.Content[i].Value
					if name != "" {
						full = name + "." + full
					}
					springNode(full, n.Content[i+1], n.Content[i].Line+base, add)
					walk(n.Content[i+1], full, level+1)
				}
			case yaml.SequenceNode:
				for _, c := range n.Content {
					walk(c, name, level+1)
				}
			case yaml.ScalarNode:
				if strings.Contains(n.Value, "\n") && depth < 2 {
					springNodes(n.Value, base+n.Line, depth+1, add)
				}
			}
		}
		for _, c := range doc.Content {
			walk(c, "", 0)
		}
	}
}

// springNode records a key whose full name ends with a setting's name.
func springNode(full string, value *yaml.Node, line int, add func(springMention)) {
	canonical := springCanonical(full)
	for key, kind := range springSettingNames {
		if canonical != key && !strings.HasSuffix(canonical, "."+key) {
			continue
		}
		m := springMention{line: line, kind: kind, key: key, text: value.Value}
		if value.Kind == yaml.ScalarNode {
			m.value = value.Value
			m.literal = !strings.ContainsAny(m.value, "$@%{<`(") && !strings.Contains(m.value, springFiltered)
		} else if value.Kind == yaml.SequenceNode {
			var items []string
			for _, c := range value.Content {
				items = append(items, c.Value)
			}
			m.value, m.text, m.literal = strings.Join(items, ","), strings.Join(items, ","), true
		}
		add(m)
		return
	}
	if value.Kind == yaml.ScalarNode {
		for _, p := range springServerNames {
			at := strings.Index(canonical+".", p)
			if (at == 0 || at > 0 && canonical[at-1] == '.') && springServerKey(canonical[at:]) {
				add(springMention{line: line, kind: mentionServer, key: canonical[at:], text: value.Value, value: value.Value})
				return
			}
		}
		if last := canonical[strings.LastIndexByte(canonical, '.')+1:]; last == "contextpath" && !strings.Contains(canonical, "management.") {
			add(springMention{line: line, kind: mentionPath, text: value.Value})
		}
	}
}

// springServerStarters are the artifacts that bring a configuration
// server's client.
var springServerStarters = []string{"spring-cloud-starter-config", "spring-cloud-config-client", "spring-cloud-starter-alibaba-nacos-config", "nacos-config-spring-boot-starter",
	"spring-cloud-starter-consul-config", "spring-cloud-starter-consul-all", "spring-cloud-starter-zookeeper-config", "spring-cloud-starter-zookeeper-all", "apollo-client",
	"spring-cloud-starter-kubernetes-client-config", "spring-cloud-starter-kubernetes-fabric8-config", "spring-cloud-azure-starter-appconfiguration-config", "spring-cloud-starter-aws-parameter-store-config"}

// springServices maps a line of a deployment file to the folders of the
// Compose services whose effective environment it gives (the identity
// pass's reading, ADR 0107).
type springServices struct {
	folders map[string][]string // file:line to service folders
	unknown map[string]bool     // file:line also used by a service without a folder
}

func readSpringServices(nodes []contract.Node) springServices {
	out := springServices{folders: map[string][]string{}, unknown: map[string]bool{}}
	for _, n := range nodes {
		if n.Kind != "compose_identity" {
			continue
		}
		folder, _ := n.Attributes["folder"].(string)
		for _, e := range storedObjects(n.Attributes["env"]) {
			name, _ := e["name"].(string)
			if springSettingOf(name) == "" {
				continue
			}
			file, _ := e["file"].(string)
			at := file + ":" + fmt.Sprint(e["line"])
			uncertain, _ := e["uncertain"].(bool)
			failed, _ := e["failed"].(bool)
			if folder == "" || uncertain || failed {
				out.unknown[at] = true
				continue
			}
			out.folders[at] = append(out.folders[at], folder)
		}
	}
	return out
}
