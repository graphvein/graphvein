package routes

import (
	"bytes"
	"encoding/xml"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Servlet evidence, the names an entry of the frameworks-not-read list
// carries (rows FN-E1 to FN-E3 of docs/extract/frameworks-not-read.md).
const servletMapping = "web.xml servlet-mapping"

// servletFrontControllers start the names of the servlets through which a
// framework serves its own routes (row FN-E4): a class that extends one is
// that framework's, not a servlet of the repository.
var servletFrontControllers = []string{"org.springframework.", "org.apache.struts", "javax.faces.", "jakarta.faces.", "org.apache.myfaces.", "com.sun.faces.",
	"org.glassfish.jersey.", "com.sun.jersey.", "org.jboss.resteasy.", "org.apache.cxf.", "org.apache.axis", "com.vaadin.", "org.apache.wicket.", "org.apache.tapestry"}

// Servlets finds the servlets the repository's Java classes are, per file:
// each value is the evidence, sorted. It claims no route.
func Servlets(files map[string]facts.Facts, sources map[string][]byte) map[string][]string {
	l, all := newJavaTypes(files, sources, testscope.Rules{})
	if len(all) == 0 {
		return nil
	}
	mapped := map[*springType]bool{}
	for file, source := range sources {
		if path.Base(file) != "web.xml" || path.Base(path.Dir(file)) != "WEB-INF" {
			continue
		}
		for _, class := range mappedServlets(source) {
			if d, ok := l.declared(file, strings.ReplaceAll(class, "$", ".")); ok && d.typ != nil {
				mapped[d.typ] = true
			}
		}
	}
	out := map[string][]string{}
	for _, t := range all {
		if t.Kind != "class" || t.Abstract {
			continue // a base class serves nothing itself
		}
		base, front := l.servletBase(t, map[*springType]bool{})
		if front {
			springTag("FN-E4")
			continue
		}
		var evidence []string
		if base != "" {
			springTag("FN-E1")
			evidence = append(evidence, base)
		}
		for _, a := range t.Annotations {
			switch fqn := l.resolve(t, a.Name).fqn; fqn {
			case "javax.servlet.annotation.WebServlet", "jakarta.servlet.annotation.WebServlet":
				springTag("FN-E2")
				evidence = append(evidence, "@"+fqn)
			}
		}
		if mapped[t] {
			springTag("FN-E3")
			evidence = append(evidence, servletMapping)
		}
		for _, e := range evidence {
			if !slices.Contains(out[t.file], e) {
				out[t.file] = append(out[t.file], e)
			}
		}
	}
	for file := range out {
		slices.Sort(out[file])
	}
	return out
}

// servletBase follows the types a class extends to the Servlet API's base
// class, through classes of the repository. front reports a framework's
// front controller on the way.
func (l *springLinker) servletBase(t *springType, seen map[*springType]bool) (base string, front bool) {
	if seen[t] {
		return "", false
	}
	seen[t] = true
	for _, name := range t.Supers {
		s := l.resolve(t, name)
		if s.typ != nil {
			b, f := l.servletBase(s.typ, seen)
			if f {
				return "", true
			}
			if b != "" {
				base = b
			}
			continue
		}
		switch s.fqn {
		case "javax.servlet.http.HttpServlet", "jakarta.servlet.http.HttpServlet", "javax.servlet.GenericServlet", "jakarta.servlet.GenericServlet":
			base = s.fqn
			continue
		}
		// An interface such as Spring's InitializingBean is no front
		// controller: only the framework's servlet classes are.
		short := s.fqn[strings.LastIndexByte(s.fqn, '.')+1:]
		if strings.Contains(short, "Servlet") && slices.ContainsFunc(servletFrontControllers, func(p string) bool { return strings.HasPrefix(s.fqn, p) }) {
			return "", true
		}
	}
	return base, false
}

// mappedServlets are the classes of the servlets a web.xml maps to a path;
// nil for a file that does not parse.
func mappedServlets(source []byte) []string {
	var doc struct {
		XMLName  xml.Name
		Servlets []struct {
			Name  string `xml:"servlet-name"`
			Class string `xml:"servlet-class"`
		} `xml:"servlet"`
		Mappings []struct {
			Name string `xml:"servlet-name"`
		} `xml:"servlet-mapping"`
	}
	d := xml.NewDecoder(bytes.NewReader(source))
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil } // names are ASCII
	if d.Decode(&doc) != nil || doc.XMLName.Local != "web-app" {
		return nil
	}
	names := map[string]bool{}
	for _, m := range doc.Mappings {
		names[strings.TrimSpace(m.Name)] = true
	}
	var out []string
	for _, s := range doc.Servlets {
		if class := strings.TrimSpace(s.Class); class != "" && names[strings.TrimSpace(s.Name)] {
			out = append(out, class)
		}
	}
	return out
}
