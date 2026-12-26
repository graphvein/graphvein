package identity

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/gateway"
	"github.com/graphvein/graphvein/internal/extract/outbound"
)

// PageServer is a gateway service that serves files of the repository
// (rows NG-S of docs/extract/service-identity.md).
type PageServer struct {
	ComposeFile string `json:"-"`
	Service     string `json:"-"`
	// Port is the port its one server listens on, Published whether the
	// Compose service publishes it to the host. PortUnread is a `ports`
	// entry whose container port is not read.
	Port       string         `json:"port"`
	Published  bool           `json:"published"`
	PortUnread string         `json:"port_unread"`
	Locations  []PageLocation `json:"locations"`
	Copies     []PageCopy     `json:"copies"`
	Written    []PageWritten  `json:"written"`
	// Unread names what keeps the served files from being known, From the
	// repository's files and folders the service may hold then.
	Unread string   `json:"unread"`
	From   []string `json:"from"`
	view   *gatewayView
}

// PageLocation is a location that answers with the files under Root.
type PageLocation struct {
	Location string   `json:"location"`
	Config   string   `json:"config"`
	Root     string   `json:"root"`
	Index    []string `json:"index"`
}

// PageCopy is a file or folder of the repository at a container path. A
// later copy replaces the files of an earlier one.
type PageCopy struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// PageWritten is a served file the entrypoint wrote, from the repository
// files named or, when Unknown, from something else.
type PageWritten struct {
	Path    string   `json:"path"`
	From    []string `json:"from"`
	Unknown bool     `json:"unknown"`
}

func readPageServer(a map[string]any) *PageServer {
	if a["static"] == nil {
		return nil
	}
	data, err := json.Marshal(a["static"])
	if err != nil {
		return nil
	}
	s := &PageServer{}
	if json.Unmarshal(data, s) != nil {
		return nil
	}
	return s
}

// PageServers are the gateway services that serve files of the
// repository, in order.
func (m *Model) PageServers() []PageServer {
	var keys []string
	for k, g := range m.gateways {
		if g.static != nil {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var out []PageServer
	for _, k := range keys {
		s := *m.gateways[k].static
		s.view = m.gateways[k]
		s.ComposeFile, s.Service, _ = strings.Cut(k, "\x00")
		if c := m.named(s.ComposeFile, s.Service); c != nil {
			s.Published = s.Published || c.networkMode == "host"
		}
		out = append(out, s)
	}
	return out
}

// UnreadPages names the first nginx service whose configuration is not
// read, with the form that stops it: a page may be served by it. "" when
// there is none.
func (m *Model) UnreadPages() string {
	out := ""
	for k, g := range m.gateways {
		if g.family != gateway.Nginx || g.table == nil || g.table.Unread == "" {
			continue
		}
		file, service, _ := strings.Cut(k, "\x00")
		if text := "service " + service + " of " + file + ": " + g.table.Unread; out == "" || text < out {
			out = text
		}
	}
	return out
}

// MayHold reports a file that an unread service may hold.
func (s PageServer) MayHold(file string) bool {
	for _, f := range s.From {
		if within(file, f) {
			return true
		}
	}
	return false
}

// Answers returns the static location that answers a path-absolute URL of
// the page's server, by nginx's own location matching. unread is the form
// that keeps the location from being known.
func (s PageServer) Answers(url string) (location PageLocation, unread string, ok bool) {
	res := s.view.table.Route(gateway.Request{Port: s.Port, Scheme: "http", Path: url})
	if res.Kind == gateway.NotRead {
		return PageLocation{}, res.Form, false
	}
	if res.Kind != gateway.Answered {
		return PageLocation{}, "", false
	}
	for _, l := range s.Locations {
		if l.Config == res.Config {
			return l, "", true
		}
	}
	return PageLocation{}, "", false
}

// Fronted names another gateway of the same Compose files that may stand
// between the browser and the page's server: one that is not read, or
// whose configuration names the service. "" when there is none.
func (m *Model) Fronted(s PageServer) string {
	name := regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(s.Service) + `($|[^A-Za-z0-9_-])`)
	var out []string
	for _, c := range m.groups[s.ComposeFile] {
		if c.gateway == "" || c.service == s.Service {
			continue
		}
		g := m.gateways[s.ComposeFile+"\x00"+c.service]
		if g == nil || g.table == nil || g.table.Unread != "" {
			out = append(out, c.service)
			continue
		}
		data, err := json.Marshal(g.table)
		if err != nil || name.Match(data) {
			out = append(out, c.service)
		}
	}
	sort.Strings(out)
	if len(out) == 0 {
		return ""
	}
	return out[0]
}

// Page is the placement of a page's path-absolute request on the gateway
// the page is loaded from (row SI-P1, assumption SI-V21): the caller of
// Hop, which names the service the request's path goes to. folder is the
// repository folder the page is served from.
func (m *Model) Page(s PageServer, page, folder string) Placement {
	via := Placement{Status: StatusPlaced, Row: outbound.RowPageGateway, Service: s.Service, ComposeFile: s.ComposeFile}
	text, ok := outbound.AssumptionText("SI-V21", map[string]string{"page": page, "g": s.Service, "folder": folder})
	confidence, band, known := evidenceBand(outbound.RowPageGateway, "SI-V21")
	p := Placement{Status: StatusUnplaced, Row: outbound.RowGatewayNotRead, Reason: outbound.ReasonGatewayNotRead,
		Service: s.Service, ComposeFile: s.ComposeFile, Gateway: gateway.Nginx, Port: s.Port, Scheme: "http"}
	if !ok || !known {
		return p
	}
	via.Assumptions = []AssumptionRef{{ID: "SI-V21", Text: text}}
	via.Confidence, via.Band = confidence, band
	tag(outbound.RowPageGateway)
	p.via = &via
	return p
}

// PageUnplaced is the answer for a request whose page's server is not
// proven, or whose page can change it (row SI-P1).
func PageUnplaced(reason string) outbound.Identity {
	tag(outbound.RowPageGateway + "/" + reason)
	return outbound.Identity{Row: outbound.RowPageGateway, Reason: reason}
}
