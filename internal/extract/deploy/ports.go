package deploy

import (
	"encoding/json"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Where Docker opens a published port (rows SO-12, SO-13 and SO-19 of
// docs/contract/claims/security-overview.md).
const (
	// EveryAddress: the entry names no address, or names 0.0.0.0 or [::],
	// which Address then holds.
	EveryAddress = "every_address"
	// ThisMachine: the entry names a loopback address.
	ThisMachine = "this_machine"
	// NamedAddress: the entry names another address.
	NamedAddress = "named_address"
	// AddressNotKnown: a variable without a default decides it, or the text
	// is no address.
	AddressNotKnown = "not_known"
)

// Port is what one entry of a service's `ports` publishes.
type Port struct {
	// Published and Target are ports or ranges as written, with the defaults
	// of their variables; "" when a variable decides them. Chosen says that
	// the entry names no published port, so that Docker chooses one.
	Published, Target, Protocol string
	Chosen                      bool
	// Opened is one of the constants above, Address the address named.
	Opened, Address string
	// Defaults are the variables whose defaults the answer uses, Unset those
	// without one.
	Defaults, Unset []string
	Line            int
}

// Network is what a service's network_mode does to its ports.
type Network struct {
	// Mode is one of the constants below.
	Mode string
	// Defaults and Unset are as in Port.
	Defaults, Unset []string
}

const (
	// Published: Docker publishes the entries of ports.
	Published = "published"
	// MachineNetwork: the container uses the machine's own network, and
	// Docker drops its ports (row SO-19).
	MachineNetwork = "machine_network"
	// NotPublished: no network, or another container's; Docker publishes
	// nothing for the service (row SO-22).
	NotPublished = "not_published"
	// NetworkNotKnown: a variable without a default decides.
	NetworkNotKnown = "not_known"
)

// ReadNetwork reads a network_mode as written, "" when there is none.
func ReadNetwork(written string) Network {
	var p Port
	mode := p.defaults(strings.TrimSpace(written))
	n := Network{Mode: Published, Defaults: p.Defaults, Unset: p.Unset}
	switch {
	case strings.Contains(mode, notSet):
		n.Mode = NetworkNotKnown
	case mode == "host":
		n.Mode = MachineNetwork
	case mode == "none" || strings.HasPrefix(mode, "service:") || strings.HasPrefix(mode, "container:"):
		n.Mode = NotPublished
	}
	return n
}

var (
	variable     = regexp.MustCompile(`\$(?:([A-Za-z_][A-Za-z0-9_]*)|\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?+])([^{}$]*))?\})`)
	portText     = regexp.MustCompile(`^[0-9]+(?:-[0-9]+)?$`)
	protocolText = regexp.MustCompile(`^(?:tcp|udp|sctp)$`)
)

// notSet stands for a variable without a default inside a text.
const notSet = "\x00"

// defaults puts the defaults of its variables in a text, as Compose does when
// nothing sets them.
func (p *Port) defaults(s string) string {
	if !interpolated(s) {
		return strings.ReplaceAll(s, "$$", "$")
	}
	out := s
	// A default may hold a variable with a default itself.
	for depth := 0; depth < 4 && interpolated(out); depth++ {
		out = variable.ReplaceAllStringFunc(out, func(m string) string {
			g := variable.FindStringSubmatch(m)
			name := g[1] + g[2]
			if strings.HasSuffix(g[3], "-") && g[4] != "" {
				p.Defaults = once(p.Defaults, name)
				return g[4]
			}
			p.Unset = once(p.Unset, name)
			return notSet
		})
	}
	if strings.Contains(out, "$") {
		// A form this reader does not follow.
		return notSet
	}
	return out
}

func once(list []string, name string) []string {
	if slices.Contains(list, name) {
		return list
	}
	return append(list, name)
}

// ReadPort reads a stored entry of `ports`; ok is false for an entry that
// publishes nothing it can name.
func ReadPort(entry map[string]any) (Port, bool) {
	p := Port{Protocol: "tcp"}
	switch l := entry["line"].(type) {
	case int:
		p.Line = l
	case json.Number: // as a store reads it
		if n, err := l.Int64(); err == nil {
			p.Line = int(n)
		}
	}
	text := func(key string) (string, bool) {
		s, ok := entry[key].(string)
		return s, ok
	}
	if short, ok := text("as_written"); ok {
		return p.short(strings.TrimSpace(short))
	}
	target, ok := text("target")
	if !ok {
		return p, false
	}
	p.Target = p.port(p.defaults(target))
	if published, ok := text("published"); ok && published != "" && published != "0" {
		p.Published = p.port(p.defaults(published))
	} else {
		p.Chosen = true
	}
	if protocol, ok := text("protocol"); ok && protocol != "" {
		p.Protocol = p.protocol(p.defaults(protocol))
	}
	address, _ := text("host_ip")
	p.open(p.defaults(address))
	return p, true
}

// short reads [address:][published:]target[/protocol].
func (p Port) short(written string) (Port, bool) {
	if written == "" {
		return p, false
	}
	s := p.defaults(written)
	if s, p.Protocol = cutProtocol(s); p.Protocol != "tcp" {
		p.Protocol = p.protocol(p.Protocol)
	}
	k := strings.LastIndexByte(s, ':')
	if k < 0 {
		p.Target, p.Chosen = p.port(s), true
		if strings.Contains(s, notSet) {
			// The variable may hold a whole entry.
			p.Chosen = false
			p.Opened = AddressNotKnown
			return p, true
		}
		p.open("")
		return p, true
	}
	p.Target = p.port(s[k+1:])
	rest := s[:k]
	address, published, named := "", rest, false
	if k = strings.LastIndexByte(rest, ':'); k >= 0 {
		address, published, named = rest[:k], rest[k+1:], true
	}
	if published == "0" {
		published = "" // Docker chooses a port, as without one
	}
	p.Published = p.port(published)
	p.Chosen = published == ""
	if !named && strings.Contains(published, notSet) && !sameVariable(written) {
		// PORT may be set to 127.0.0.1:8080.
		p.Opened = AddressNotKnown
		return p, true
	}
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "[") {
		// Compose refuses an IPv6 address without brackets here.
		p.Opened = AddressNotKnown
		return p, true
	}
	p.open(address)
	return p, true
}

// bothSides is an entry of two variables: ${PORT}:${PORT}, with a protocol or
// without one.
var bothSides = regexp.MustCompile(`^(` + variable.String() + `):(` + variable.String() + `)(?:/[A-Za-z]+)?$`)

// sameVariable reports an entry with the same variable on both sides, however
// each is written. Compose accepts no address behind the last colon, so the
// variable can hold a port or a range only.
func sameVariable(written string) bool {
	m := bothSides.FindStringSubmatch(written)
	return m != nil && m[2]+m[3] == m[7]+m[8]
}

func cutProtocol(s string) (rest, protocol string) {
	if k := strings.LastIndexByte(s, '/'); k >= 0 {
		return s[:k], s[k+1:]
	}
	return s, "tcp"
}

func (p *Port) protocol(s string) string {
	if s = strings.ToLower(s); protocolText.MatchString(s) {
		return s
	}
	return ""
}

// port keeps a port or a range, and drops every other text.
func (p *Port) port(s string) string {
	if !portText.MatchString(s) {
		return ""
	}
	for _, n := range strings.Split(s, "-") {
		if v, err := strconv.Atoi(n); err != nil || v > 65535 {
			return ""
		}
	}
	return s
}

func (p *Port) open(address string) {
	if address == "" {
		p.Opened = EveryAddress
		return
	}
	a, err := netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(address, "["), "]"))
	switch {
	case err != nil:
		// A name such as localhost: Compose refuses the file.
		p.Opened = AddressNotKnown
	case a.IsUnspecified():
		p.Opened, p.Address = EveryAddress, a.String()
	case a.IsLoopback() || a.Unmap().IsLoopback():
		p.Opened, p.Address = ThisMachine, a.String()
	default:
		p.Opened, p.Address = NamedAddress, a.String()
	}
}

// databases is the closed list of row SO-14: the last part of an image's
// name, and the name to show.
var databases = map[string]string{
	"postgres": "PostgreSQL", "postgresql": "PostgreSQL", "postgis": "PostgreSQL", "pgvector": "PostgreSQL", "timescaledb": "PostgreSQL", "timescaledb-ha": "PostgreSQL",
	"mysql": "MySQL", "mysql-server": "MySQL", "percona": "MySQL", "mariadb": "MariaDB", "mongo": "MongoDB", "mongodb": "MongoDB", "mongodb-community-server": "MongoDB",
	"redis": "Redis", "redis-stack": "Redis", "redis-stack-server": "Redis", "valkey": "Valkey", "keydb": "KeyDB", "dragonfly": "Dragonfly",
	"clickhouse-server": "ClickHouse", "clickhouse": "ClickHouse", "elasticsearch": "Elasticsearch", "opensearch": "OpenSearch", "cassandra": "Cassandra", "scylla": "ScyllaDB",
	"couchdb": "CouchDB", "couchbase": "Couchbase", "influxdb": "InfluxDB", "neo4j": "Neo4j", "memcached": "Memcached", "cockroach": "CockroachDB", "etcd": "etcd", "rethinkdb": "RethinkDB", "arangodb": "ArangoDB",
	"questdb": "QuestDB", "surrealdb": "SurrealDB", "qdrant": "Qdrant", "weaviate": "Weaviate", "mssql": "SQL Server", "azure-sql-edge": "SQL Server",
}

// Database names the database an image holds (row SO-14), "" for any other
// image. name is an image's name without tag and digest.
func Database(name string) string {
	if strings.HasSuffix(name, "mssql/server") {
		return databases["mssql"]
	}
	if d, ok := databases[name[strings.LastIndexByte(name, '/')+1:]]; ok {
		return d
	}
	return ""
}
