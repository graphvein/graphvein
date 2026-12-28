package deploy

import (
	"fmt"
	"testing"
)

// TestReadPort checks rows SO-12 and SO-13: published, target, protocol,
// where the port is opened, and the variables it rests on. The forms were
// compared with compose-go v2.4.7 (ParsePortConfig after its interpolation with
// no variable set); an entry that it refuses is not known here.
func TestReadPort(t *testing.T) {
	long := func(kv ...string) map[string]any {
		m := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	short := func(s string) map[string]any { return long("as_written", s) }
	for _, c := range []struct {
		entry map[string]any
		want  string
	}{
		{short("80:80"), "80 80 tcp every_address"},
		{short("8080:80/udp"), "8080 80 udp every_address"},
		{short("0.0.0.0:80:80"), "80 80 tcp every_address 0.0.0.0"},
		{short("[::]:80:80"), "80 80 tcp every_address ::"},
		{short(":::80:80"), "80 80 tcp not_known"},
		{short(":80:80"), "80 80 tcp every_address"},
		{short(":80"), " 80 tcp every_address chosen"},
		{short("localhost:80:80"), "80 80 tcp not_known"},
		{short("127.0.0.1:80:80"), "80 80 tcp this_machine 127.0.0.1"},
		{short("127.1.2.3:80:80"), "80 80 tcp this_machine 127.1.2.3"},
		{short("[::1]:80:80"), "80 80 tcp this_machine ::1"},
		{short("::1:80:80"), "80 80 tcp not_known"},
		{short("[::ffff:127.0.0.1]:80:80"), "80 80 tcp this_machine ::ffff:127.0.0.1"},
		{short("10.0.0.5:80:80"), "80 80 tcp named_address 10.0.0.5"},
		{short("127.0.0.1::80"), " 80 tcp this_machine 127.0.0.1 chosen"},
		{short("80"), " 80 tcp every_address chosen"},
		{short("3000-3005:4000-4005"), "3000-3005 4000-4005 tcp every_address"},
		{short("127.0.0.1:5000-5010:5000-5010"), "5000-5010 5000-5010 tcp this_machine 127.0.0.1"},
		{short("${PORT}:80"), " 80 tcp not_known [] [PORT]"},
		{short("$PORT:80"), " 80 tcp not_known [] [PORT]"},
		{short("${PORT:?set it}:80"), " 80 tcp not_known [] [PORT]"},
		{short("${PORT:-}:80"), " 80 tcp not_known [] [PORT]"},
		{short("${PORT:-8080}:80"), "8080 80 tcp every_address [PORT] []"},
		{short("${PORT:-127.0.0.1:8080}:80"), "8080 80 tcp this_machine 127.0.0.1 [PORT] []"},
		{short("${BIND:-127.0.0.1}:80:80"), "80 80 tcp this_machine 127.0.0.1 [BIND] []"},
		{short("${BIND}:80:80"), "80 80 tcp not_known [] [BIND]"},
		{short("127.0.0.1:${PORT}:80"), " 80 tcp this_machine 127.0.0.1 [] [PORT]"},
		{short("${A:-${B:-81}}:80"), "81 80 tcp every_address [B A] []"},
		{short("${MAPPING}"), "  tcp not_known [] [MAPPING]"},
		{long("target", "80", "published", "8080"), "8080 80 tcp every_address"},
		{long("target", "80", "published", "8080", "host_ip", "127.0.0.1"), "8080 80 tcp this_machine 127.0.0.1"},
		{long("target", "80", "published", "8080", "host_ip", "${IP}"), "8080 80 tcp not_known [] [IP]"},
		{long("target", "80", "published", "8080", "host_ip", "name"), "8080 80 tcp not_known"},
		{short("${P}:${P}"), "  tcp every_address [] [P]"},
		{short("$P:${P}/udp"), "  udp every_address [] [P]"},
		{short("${P:?set it}:$P"), "  tcp every_address [] [P]"},
		{short("${P}:${Q}"), "  tcp not_known [] [P Q]"},
		{short("${P}:${P}0"), "  tcp not_known [] [P]"},
		{short("${P:-81}:${P:-81}"), "81 81 tcp every_address [P] []"},
		{short("0:80"), " 80 tcp every_address chosen"},
		{long("target", "80", "published", "0"), " 80 tcp every_address chosen"},
		{long("target", "80"), " 80 tcp every_address chosen"},
		{long("published", "80"), "none"},
	} {
		p, ok := ReadPort(c.entry)
		got := "none"
		if ok {
			got = fmt.Sprintf("%s %s %s %s", p.Published, p.Target, p.Protocol, p.Opened)
			if p.Address != "" {
				got += " " + p.Address
			}
			if p.Chosen {
				got += " chosen"
			}
			if len(p.Defaults)+len(p.Unset) > 0 {
				got += fmt.Sprintf(" %v %v", p.Defaults, p.Unset)
			}
		}
		if got != c.want {
			t.Errorf("%v: %q, want %q", c.entry, got, c.want)
		}
	}
}

// TestDatabase checks row SO-14's list by an image's own name.
func TestDatabase(t *testing.T) {
	for name, want := range map[string]string{
		"postgres": "PostgreSQL", "docker.io/library/postgres": "PostgreSQL", "bitnami/postgresql": "PostgreSQL", "pgvector/pgvector": "PostgreSQL",
		"mcr.microsoft.com/mssql/server": "SQL Server", "redis": "Redis", "redis/redis-stack": "Redis", "prom/mysqld-exporter": "", "adminer": "", "nginx": "",
	} {
		if got := Database(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestReadNetwork checks rows SO-19 and SO-22.
func TestReadNetwork(t *testing.T) {
	for written, want := range map[string]string{
		"": "published [] []", "bridge": "published [] []", "host": "machine_network [] []", "none": "not_published [] []", "service:web": "not_published [] []", "container:x": "not_published [] []",
		"${M:-host}": "machine_network [M] []", "${M:-bridge}": "published [M] []", "${M}": "not_known [] [M]", "$M": "not_known [] [M]", "service:${M:-web}": "not_published [M] []",
	} {
		n := ReadNetwork(written)
		if got := fmt.Sprintf("%s %v %v", n.Mode, n.Defaults, n.Unset); got != want {
			t.Errorf("%q: %q, want %q", written, got, want)
		}
	}
}
