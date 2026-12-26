package javabuild

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"
)

// pomDocument is the part of a Maven POM the rows JB-M* read. Element
// names match in any XML namespace (POM 4.0.0 declares one).
type pomDocument struct {
	XMLName    xml.Name `xml:"project"`
	GroupID    string   `xml:"groupId"`
	ArtifactID string   `xml:"artifactId"`
	Version    string   `xml:"version"`
	Packaging  string   `xml:"packaging"`
	Parent     *struct {
		GroupID      string  `xml:"groupId"`
		ArtifactID   string  `xml:"artifactId"`
		Version      string  `xml:"version"`
		RelativePath *string `xml:"relativePath"`
	} `xml:"parent"`
	Properties pomProperties     `xml:"properties"`
	Modules    []string          `xml:"modules>module"`
	Deps       []pomDependency   `xml:"dependencies>dependency"`
	Managed    []pomDependency   `xml:"dependencyManagement>dependencies>dependency"`
	Profiles   []pomProfileBlock `xml:"profiles>profile"`
}

type pomDependency struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
	Scope      string `xml:"scope"`
	Type       string `xml:"type"`
	Classifier string `xml:"classifier"`
	Optional   string `xml:"optional"`
	Exclusions []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
	} `xml:"exclusions>exclusion"`
}

type pomProfileBlock struct {
	Properties pomProperties   `xml:"properties"`
	Deps       []pomDependency `xml:"dependencies>dependency"`
	Managed    []pomDependency `xml:"dependencyManagement>dependencies>dependency"`
}

// pomProperties reads the free-form children of a properties element.
type pomProperties map[string]string

// UnmarshalXML implements xml.Unmarshaler.
func (p *pomProperties) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	*p = pomProperties{}
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			var text string
			if err := d.DecodeElement(&text, &t); err != nil {
				return err
			}
			(*p)[t.Name.Local] = strings.TrimSpace(text)
		case xml.EndElement:
			return nil
		}
	}
}

// charsetReader reads the single-byte encodings a POM may declare besides
// UTF-8: ASCII, ISO-8859-1 (and -15, whose letters differ in no coordinate)
// and windows-1252.
func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf8", "utf-8":
		return input, nil
	case "us-ascii", "ascii", "iso-8859-1", "iso-8859-15", "latin1", "windows-1252", "cp1252":
		data, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		text := make([]rune, len(data))
		for i, b := range data {
			text[i] = rune(b)
		}
		return strings.NewReader(string(text)), nil
	}
	return nil, fmt.Errorf("encoding %q is not read", charset)
}

func readMaven(model *Model, sources map[string][]byte) {
	docs := map[string]*pomDocument{}
	var files []string
	for file := range sources {
		if path.Base(file) == "pom.xml" {
			files = append(files, file)
		}
	}
	sort.Strings(files)
	for _, file := range files {
		doc := &pomDocument{}
		d := xml.NewDecoder(bytes.NewReader(sources[file]))
		d.CharsetReader = charsetReader
		if err := d.Decode(doc); err != nil {
			m := &Module{File: file, Dir: path.Dir(file), Ecosystem: "maven", Malformed: true}
			m.unread(FormMalformed, 0)
			model.Modules[file] = m
			continue
		}
		docs[file] = doc
	}
	for _, file := range files {
		if docs[file] != nil {
			model.Modules[file] = mavenModule(file, docs)
		}
	}
}

// pomChain is a POM followed by its parents in the repository, the names
// their profiles set and what the remote end of the chain is.
type pomChain struct {
	files []string
	docs  []*pomDocument
	// profiled are the properties some profile of the chain sets: their
	// value depends on the active profiles, so it is unknown (JB-M7).
	profiled map[string]bool
	// managedInProfile are the coordinates a profile manages.
	managedInProfile map[string]bool
}

// parentFile returns the repository file a POM's parent element resolves
// to (row JB-M4): relativePath (default ../pom.xml, a directory means its
// pom.xml) when the POM there has the group, artifact and version the
// parent element names, as Maven checks before it uses the file.
func parentFile(file string, docs map[string]*pomDocument) string {
	doc := docs[file]
	if doc.Parent == nil {
		return ""
	}
	rel := "../pom.xml"
	if doc.Parent.RelativePath != nil {
		rel = strings.TrimSpace(*doc.Parent.RelativePath)
		if rel == "" {
			return ""
		}
	}
	target := path.Join(path.Dir(file), rel)
	if strings.HasPrefix(target, "..") {
		return ""
	}
	if docs[target] == nil {
		target = path.Join(target, "pom.xml")
	}
	parent := docs[target]
	if parent == nil || target == file {
		return ""
	}
	group, version := strings.TrimSpace(parent.GroupID), strings.TrimSpace(parent.Version)
	if parent.Parent != nil {
		if group == "" {
			group = strings.TrimSpace(parent.Parent.GroupID)
		}
		if version == "" {
			version = strings.TrimSpace(parent.Parent.Version)
		}
	}
	if group != strings.TrimSpace(doc.Parent.GroupID) || strings.TrimSpace(parent.ArtifactID) != strings.TrimSpace(doc.Parent.ArtifactID) || version != strings.TrimSpace(doc.Parent.Version) {
		return ""
	}
	return target
}

func newPomChain(file string, docs map[string]*pomDocument) *pomChain {
	c := &pomChain{profiled: map[string]bool{}, managedInProfile: map[string]bool{}}
	seen := map[string]bool{}
	for at := file; at != "" && !seen[at]; at = parentFile(at, docs) {
		seen[at] = true
		doc := docs[at]
		c.files, c.docs = append(c.files, at), append(c.docs, doc)
		for _, p := range doc.Profiles {
			for name := range p.Properties {
				c.profiled[name] = true
			}
			for _, d := range p.Managed {
				c.managedInProfile[strings.TrimSpace(d.GroupID)+":"+strings.TrimSpace(d.ArtifactID)] = true
			}
		}
	}
	return c
}

var pomReference = regexp.MustCompile(`\$\{([^${}]+)\}`)

// value interpolates the ${...} references of text from the properties
// the chain writes (row JB-M3); ok is false when one is not written in
// the repository or a profile may change it.
func (c *pomChain) value(text string) (string, bool) { return c.resolve(text, 0) }

func (c *pomChain) resolve(text string, depth int) (string, bool) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "${") {
		return text, true
	}
	if depth > 8 {
		return "", false
	}
	ok := true
	out := pomReference.ReplaceAllStringFunc(text, func(ref string) string {
		v, found := c.property(ref[2:len(ref)-1], depth+1)
		ok = ok && found
		return v
	})
	return out, ok && !strings.Contains(out, "${")
}

func (c *pomChain) property(name string, depth int) (string, bool) {
	if key, builtin := cutAny(name, "project.", "pom."); builtin {
		top := c.docs[0]
		v := ""
		switch {
		case key == "groupId":
			v = own(top.GroupID, top, func(d *pomDocument) string { return d.Parent.GroupID })
		case key == "version":
			v = own(top.Version, top, func(d *pomDocument) string { return d.Parent.Version })
		case key == "artifactId":
			v = top.ArtifactID
		case top.Parent != nil && key == "parent.groupId":
			v = top.Parent.GroupID
		case top.Parent != nil && key == "parent.artifactId":
			v = top.Parent.ArtifactID
		case top.Parent != nil && key == "parent.version":
			v = top.Parent.Version
		}
		if strings.TrimSpace(v) != "" {
			return c.resolve(v, depth)
		}
	}
	if c.profiled[name] {
		tag("JB-M7")
		return "", false
	}
	for _, doc := range c.docs {
		if v, ok := doc.Properties[name]; ok {
			tag("JB-M3")
			return c.resolve(v, depth)
		}
	}
	return "", false
}

func cutAny(s string, prefixes ...string) (string, bool) {
	for _, p := range prefixes {
		if rest, ok := strings.CutPrefix(s, p); ok {
			return rest, true
		}
	}
	return s, false
}

// own is a project's value, or its parent element's when it writes none.
func own(v string, doc *pomDocument, parent func(*pomDocument) string) string {
	if strings.TrimSpace(v) == "" && doc.Parent != nil {
		return parent(doc)
	}
	return v
}

func mavenModule(file string, docs map[string]*pomDocument) *Module {
	doc := docs[file]
	c := newPomChain(file, docs)
	m := &Module{File: file, Dir: path.Dir(file), Ecosystem: "maven"}
	group, okGroup := c.value(own(doc.GroupID, doc, func(d *pomDocument) string { return d.Parent.GroupID }))
	artifact, okArtifact := c.value(doc.ArtifactID)
	if okGroup && okArtifact && group != "" && artifact != "" {
		tag("JB-M1")
		m.Name = group + ":" + artifact
	}
	if v, ok := c.value(own(doc.Version, doc, func(d *pomDocument) string { return d.Parent.Version })); ok {
		m.Version = v
	}
	if doc.Parent != nil {
		m.Parent = strings.TrimSpace(doc.Parent.GroupID) + ":" + strings.TrimSpace(doc.Parent.ArtifactID) + ":" + strings.TrimSpace(doc.Parent.Version)
	}
	if len(c.files) > 1 {
		tag("JB-M4")
		m.ParentFile = c.files[1]
	}
	for _, name := range doc.Modules {
		name = strings.TrimSpace(name)
		if name == "" || strings.Contains(name, "${") {
			tag("JB-D")
			continue
		}
		tag("JB-M6")
		dir := path.Join(m.Dir, name)
		if strings.HasSuffix(name, ".xml") {
			dir = path.Dir(dir)
		}
		m.Modules = append(m.Modules, dir)
	}
	m.Aggregator = strings.TrimSpace(doc.Packaging) == "pom" && len(doc.Modules) > 0
	seen := map[string]bool{}
	for i, d := range c.docs {
		for _, dep := range c.last(d.Deps) {
			g, okG := c.value(dep.GroupID)
			a, okA := c.value(dep.ArtifactID)
			if !okG || !okA {
				if i == 0 {
					m.unread(FormProperty, 1)
				}
				continue
			}
			if g == "" || a == "" {
				if i == 0 {
					m.unread(FormIncomplete, 1)
				}
				continue
			}
			key := g + ":" + a + ":" + dep.kind()
			if seen[key] {
				continue // the child's declaration replaces its parent's
			}
			seen[key] = true
			tag("JB-M2")
			out := Dependency{Group: g, Artifact: a, Scope: strings.TrimSpace(dep.Scope), Own: true, From: FromUnread}
			out.plainJar = dep.kind() == "jar:"
			out.optional = strings.TrimSpace(dep.Optional) != "" && strings.TrimSpace(dep.Optional) != "false"
			for _, x := range dep.Exclusions {
				eg, okG := c.value(x.GroupID)
				ea, okA := c.value(x.ArtifactID)
				if !okG || !okA {
					eg, ea = "*", "*"
				}
				out.excludes = append(out.excludes, eg+":"+ea)
			}
			if out.Scope == "" {
				out.Scope = c.managedScope(g, a, dep.kind())
			}
			c.version(&out, dep)
			m.Dependencies = append(m.Dependencies, out)
			if i == 0 {
				m.Declared++
			}
		}
	}
	for _, p := range doc.Profiles {
		if n := len(p.Deps); n > 0 {
			tag("JB-M7")
			m.unread(FormProfile, n)
		}
	}
	c.spring(m)
	return m
}

// version fills a dependency's version: its own, else the first managed
// one of the chain (row JB-M5). A version a profile may manage or a BOM or
// remote parent gives stays unread.
func (c *pomChain) version(d *Dependency, dep pomDependency) {
	if written := strings.TrimSpace(dep.Version); written != "" {
		if v, ok := c.value(written); ok {
			from := FromLiteral
			if strings.Contains(written, "${") {
				from = FromProperty
			}
			d.setVersion(v, from)
		} else {
			d.Written = written
		}
		return
	}
	if c.managedInProfile[d.Name()] {
		return
	}
	for _, doc := range c.docs {
		for _, managed := range c.last(doc.Managed) {
			g, okG := c.value(managed.GroupID)
			a, okA := c.value(managed.ArtifactID)
			if !okG || !okA || g != d.Group || a != d.Artifact || managed.kind() != dep.kind() || strings.TrimSpace(managed.Scope) == "import" {
				continue
			}
			if v, ok := c.value(managed.Version); ok && v != "" {
				tag("JB-M5")
				d.setVersion(v, FromManaged)
			}
			return
		}
	}
}

// managedScope is the scope the chain's dependencyManagement gives a
// dependency that writes none.
func (c *pomChain) managedScope(group, artifact, kind string) string {
	for _, doc := range c.docs {
		for _, m := range c.last(doc.Managed) {
			g, _ := c.value(m.GroupID)
			a, _ := c.value(m.ArtifactID)
			if g == group && a == artifact && m.kind() == kind && strings.TrimSpace(m.Scope) != "import" {
				return strings.TrimSpace(m.Scope)
			}
		}
	}
	return ""
}

// kind is the type and classifier Maven tells two artifacts of one
// coordinate apart by; the type is jar when none is written.
func (d pomDependency) kind() string {
	t := strings.TrimSpace(d.Type)
	if t == "" {
		t = "jar"
	}
	return t + ":" + strings.TrimSpace(d.Classifier)
}

// last drops the declarations of one POM that a later one of the same
// group, artifact, type and classifier replaces, as Maven does. Imported
// BOMs are kept: the first one wins there.
func (c *pomChain) last(list []pomDependency) []pomDependency {
	key := func(d pomDependency) string {
		g, _ := c.value(d.GroupID)
		a, _ := c.value(d.ArtifactID)
		if g == "" || a == "" || strings.TrimSpace(d.Scope) == "import" {
			return ""
		}
		return g + ":" + a + ":" + d.kind()
	}
	at := map[string]int{}
	for i, d := range list {
		if k := key(d); k != "" {
			at[k] = i
		}
	}
	var out []pomDependency
	for i, d := range list {
		if k := key(d); k == "" || at[k] == i {
			out = append(out, d)
		}
	}
	return out
}

// spring reads the Spring majors of a Maven module (rows JB-S1, JB-S2).
func (c *pomChain) spring(m *Module) {
	var boot, framework evidence
	root := c.docs[len(c.docs)-1]
	starterParent := false
	if root.Parent != nil && strings.TrimSpace(root.Parent.GroupID) == bootGroup {
		if a := strings.TrimSpace(root.Parent.ArtifactID); a == bootParent || a == bootBOM {
			starterParent = true
			v := strings.TrimSpace(root.Parent.Version)
			boot.add(v, bootGroup+":"+a+":"+v)
		}
	}
	// The first imported BOM wins in Maven, so a Spring Boot BOM proves the
	// version only when no other BOM stands before it.
	first := true
	for _, doc := range c.docs {
		for _, dep := range c.last(doc.Managed) {
			g, _ := c.value(dep.GroupID)
			a, _ := c.value(dep.ArtifactID)
			imported := strings.TrimSpace(dep.Scope) == "import"
			v, ok := c.value(dep.Version)
			if !ok {
				v = ""
			}
			from := g + ":" + a + ":" + v
			switch {
			case imported && g == bootGroup && a == bootBOM:
				if first || starterParent {
					boot.add(v, from)
				} else {
					boot.mixed = true
				}
			case g == frameworkGroup && (imported && frameworkArtifacts[a] || a == "spring-webmvc" || a == "spring-webflux"):
				// A managed version counts for the artifacts that serve
				// routes only: another one may be managed and not used.
				if imported && !first && !starterParent {
					framework.mixed = true
				} else {
					framework.add(v, from)
				}
			}
			if imported {
				first = false
			}
		}
	}
	for _, d := range m.Dependencies {
		if d.From == FromUnread || d.From == FromManaged {
			continue
		}
		from := d.Name() + ":" + d.Version
		switch {
		case d.Group == bootGroup && strings.HasPrefix(d.Artifact, "spring-boot"):
			boot.add(d.Version, from)
		case d.Group == frameworkGroup && frameworkArtifacts[d.Artifact]:
			framework.add(d.Version, from)
		}
	}
	// spring-boot-starter-parent takes the framework version from a
	// property a child may set.
	override := c.profiled["spring-framework.version"] || c.profiled["spring.version"]
	if starterParent {
		for _, name := range []string{"spring-framework.version", "spring.version"} {
			if name == "spring.version" && Major(strings.TrimSpace(root.Parent.Version)) >= 2 {
				continue // Spring Boot 1's name of the property
			}
			for _, doc := range c.docs {
				if _, ok := doc.Properties[name]; ok {
					if v, ok := c.value("${" + name + "}"); ok {
						framework.add(v, name+" "+v)
					} else {
						override = true
					}
					break
				}
			}
		}
	}
	m.setSpring(boot, framework, override)
}
