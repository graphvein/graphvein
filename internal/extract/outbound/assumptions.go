package outbound

import (
	"regexp"
	"strings"
)

// Assumption is a named assumption an outbound link rests on. Text holds
// placeholders written <name>; Fill replaces them.
type Assumption struct {
	ID      string
	Version string
	Text    string
}

// Assumptions is the one table of the SI assumption texts (SI-V1 to
// SI-V10, SI-V13, SI-V14 to SI-V17 and SI-V19 given or approved by the
// developer on 2026-12-13, SI-V18, the local listener join, approved on
// 2026-12-14; SI-V11 and SI-V12 are proposed, derived from the approved
// texts; SI-V20, a gateway configuration rendered from a template, is
// approved on 2026-12-14, as SI-V1's <subject>: "this call", or "gateway
// <g>'s request" when SI-V1 places a gateway hop's upstream; SI-V21, the
// server of a browser page, approved on 2026-12-22; SI-V22, a gateway's
// login check, approved on 2026-12-23; the user_declared_* texts are
// proposed). The claim document
// copies it, and TestOutboundContract keeps both equal, so a rewording is one
// edit here and its copy. SI-V4's <value> is filled with the resolved
// service or host only, never the raw value.
var Assumptions = []Assumption{
	{"SI-V1", VersionFirst, "<subject> runs in a container of the Compose project <compose file>, where host <h> is service <s> (built from <folder>)"},
	{"SI-V2", VersionFirst, "port <p> is the port service <s> listens on (the Compose file declares no port for it)"},
	{"SI-V3", VersionFirst, "the environment variable <X> is unset where <caller service> runs, so the default <d> names service <s>"},
	{"SI-V4", VersionFirst, "the environment variable <X> has the value Compose file <f> sets for service <caller> (<value>), naming service <s>"},
	{"SI-V5", VersionFirst, "the environment variable <X> names Kubernetes Service <s> as <manifest> configures it, served by the Deployment built from <folder>"},
	{"SI-V6", VersionLater, "this client's endpoint is this repository's own server"},
	{"SI-V7", VersionFirst, "service <s> is built from the folder of its Dockerfile <path> (its build context <context> is shared with other services)"},
	{"SI-V8", VersionFirst, "the shell that runs Compose does not set <X>, so the value of <X> in <.env file> applies"},
	{"SI-V9", VersionFirst, "gateway <g> routes <path> to service <s> as <config> configures it"},
	{"SI-V10", VersionFirst, "the value of <X> in your local <file> applies where <service> runs"},
	{"SI-V11", VersionFirst, "the value of <X> in <file> applies where <service> runs"},
	{"SI-V12", VersionFirst, "the environment variable <X> has the value <source> gives it, naming external host <host>"},
	{"SI-V13", VersionFirst, "the value of <X> where <service> runs matches the example in <template> (<host>)"},
	{"SI-V14", VersionFirst, "the environment variable <X> has the value Dockerfile <path> sets for service <caller> (<value>), naming service <s>, as Compose sets none"},
	{"SI-V15", VersionFirst, "the caller runs in the namespace of Kubernetes Service <s> (<namespace>), so its bare name resolves to it"},
	{"SI-V16", VersionFirst, "Kubernetes Service <s> existed when the caller's Pod started, so Kubernetes set <X>"},
	{"SI-V17", VersionFirst, "the image <image> that Kubernetes workload <w> runs is the one <source> builds from <folder>"},
	{"SI-V18", VersionFirst, "port <p> on <host> is served by service <s>, which listens on it per <source>, and no other program on that machine uses it"},
	{"SI-V19", VersionFirst, "the branch at <file:line> that picks <target> runs on some executions"},
	{"SI-V20", VersionFirst, "the template <template> is rendered with <values> before gateway <g> starts"},
	{"SI-V21", VersionFirst, "the browser loads <page> from gateway <g>, which serves it from <folder>, and no script outside this repository changes the page's requests"},
	{"SI-V22", VersionFirst, "the request passes the login check that <config file:line> sets for gateway <g>"},
	{AssumeDeclaredAddress, VersionFirst, "<address> is the address of <s>, as you declared in graphvein.yaml"},
	{AssumeDeclaredFolder, VersionFirst, "the code in <folder>/ runs as the service <s>, as you declared in graphvein.yaml"},
}

var placeholder = regexp.MustCompile(`<[^<>]+>`)

// Placeholders returns the placeholder names of a text, in order of first
// appearance.
func Placeholders(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range placeholder.FindAllString(text, -1) {
		name := m[1 : len(m)-1]
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// AssumptionText returns the text of assumption id with its placeholders
// replaced by values, and false when id is not in the table or a
// placeholder has no value (an assumption is never shown half filled).
func AssumptionText(id string, values map[string]string) (string, bool) {
	for _, a := range Assumptions {
		if a.ID != id {
			continue
		}
		for _, name := range Placeholders(a.Text) {
			if _, ok := values[name]; !ok {
				return "", false
			}
		}
		return placeholder.ReplaceAllStringFunc(a.Text, func(m string) string {
			name := m[1 : len(m)-1]
			if name == "subject" || strings.HasPrefix(id, "user_declared_") {
				// SI-V1's <subject> is a phrase of the text ("this call",
				// "gateway `g`'s request"), not a quoted value; what the
				// user declared reads as a plain sentence.
				return values[name]
			}
			return "`" + strings.ReplaceAll(values[name], "`", "'") + "`"
		}), true
	}
	return "", false
}
