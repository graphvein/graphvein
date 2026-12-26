package config

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/secretclass"
	"go.yaml.in/yaml/v3"
)

// This file holds the `addresses` of a services.folders entry (ADR 0121,
// rows RS-18 and ST-52, row SI-D5 of the outbound HTTP claim contract): the
// hosts and ports at which other code reaches the service. An index run
// links calls by them; no request is ever sent to one.
//
// What a user types may hold a user name and a password. Only the host and
// the port of it leave this file, and no message repeats the text.

// maxAddresses bounds the addresses of one entry.
const maxAddresses = 100

// addressForm is what an address looks like, for the messages.
const addressForm = "Enter a host and a port, for example billing:8080."

// ServiceAddress is a typed address reduced to what may be kept.
type ServiceAddress struct {
	// Address is host:port, "" when Problem is set and no host was read.
	Address string
	// LeftOut names the parts of the text that were not kept ("user name",
	// "password", "path", "query", "fragment"), never their content.
	LeftOut []string
	// Written is the host as typed when Address names it differently
	// (127.0.0.1 is localhost), "" otherwise.
	Written string
	// Problem says why the text is no address, "" when it is one.
	Problem string
}

// ReadServiceAddress reads the host and the port from what a user typed or
// pasted: host:port, or a URL. `http` without a port is 80, `https` 443.
func ReadServiceAddress(text string) ServiceAddress {
	bad := ServiceAddress{Problem: addressForm}
	rest := strings.TrimSpace(text)
	if rest == "" || len(rest) > 2000 || strings.ContainsAny(rest, " \t\r\n\x00\\") {
		return bad
	}
	port := ""
	if scheme, after, ok := strings.Cut(rest, "://"); ok && !strings.ContainsAny(scheme, "/?#@:") {
		rest = after
		switch strings.ToLower(scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	var out ServiceAddress
	authority, tail := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority, tail = rest[:i], rest[i:]
	}
	if strings.Contains(tail, "@") {
		// A password may hold '/', '?' or '#': what stands before it is
		// then no host.
		return bad
	}
	if i := strings.LastIndex(authority, "@"); i >= 0 {
		out.LeftOut = append(out.LeftOut, "user name")
		if strings.Contains(authority[:i], ":") {
			out.LeftOut = append(out.LeftOut, "password")
		}
		authority = authority[i+1:]
	}
	out.LeftOut = append(out.LeftOut, tailParts(tail)...)
	host := authority
	if i := strings.LastIndex(authority, ":"); i >= 0 && !strings.HasSuffix(authority, "]") {
		host, port = authority[:i], authority[i+1:]
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if !secretclass.ValidHost(host) {
		return bad
	}
	if _, secret := secretclass.ClassifyValue("HOST", host); secret {
		return bad
	}
	if port == "" {
		out.Problem = fmt.Sprintf("Add the port, for example %s:8080.", host)
		return out
	}
	if shape := secretclass.ValueShape("h:" + port); shape.Kind != secretclass.ShapeHostPort {
		return bad
	}
	if same := sameHost(host); same != host {
		out.Written, host = host, same
	}
	out.Address = host + ":" + port
	return out
}

// sameHost is the one name an address has for the machine the caller runs
// on: a loopback or unspecified address is localhost. A name under localhost
// (shop.localhost) keeps its own.
func sameHost(host string) string {
	if secretclass.LoopbackHost(host) && !strings.HasSuffix(host, ".localhost") {
		return "localhost"
	}
	return host
}

// SameMachineAddress reports two addresses that are one port of the machine
// the caller runs on: localhost:3000 and host.docker.internal:3000.
func SameMachineAddress(a, b string) bool {
	x, p := SplitServiceAddress(a)
	y, q := SplitServiceAddress(b)
	return p == q && OwnMachine(x) && OwnMachine(y)
}

// OwnMachine reports a host that means the machine the caller runs on.
func OwnMachine(host string) bool {
	return secretclass.LoopbackHost(host) || secretclass.MachineHost(host)
}

// tailParts names what follows the host and port of a URL.
func tailParts(tail string) []string {
	var out []string
	tail, _, fragment := strings.Cut(tail, "#")
	path, _, query := strings.Cut(tail, "?")
	if len(path) > 1 {
		out = append(out, "path")
	}
	if query {
		out = append(out, "query")
	}
	if fragment {
		out = append(out, "fragment")
	}
	return out
}

// SplitServiceAddress is an address's host (an IPv6 address in brackets, as
// calls store it) and port.
func SplitServiceAddress(address string) (host, port string) {
	i := strings.LastIndex(address, ":")
	if i < 0 {
		return address, ""
	}
	return address[:i], address[i+1:]
}

// decodeAddresses reads the addresses of an entry: each exactly as
// ReadServiceAddress writes it. The messages name the line, never the
// text, which may hold a password.
func decodeAddresses(n *yaml.Node) ([]string, error) {
	const want = "must be host:port, for example billing:8080, without a scheme, user name, password or path"
	if n.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("line %d: %s addresses must be a list", n.Line, ServiceFoldersKey)
	}
	if len(n.Content) > maxAddresses {
		return nil, fmt.Errorf("line %d: %s addresses holds at most %d entries", n.Line, ServiceFoldersKey, maxAddresses)
	}
	var out []string
	for _, v := range n.Content {
		if v.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("line %d: an address of %s %s", v.Line, ServiceFoldersKey, want)
		}
		a := ReadServiceAddress(v.Value)
		typed := a.Address
		if a.Written != "" {
			_, port := SplitServiceAddress(a.Address)
			typed = a.Written + ":" + port
		}
		if a.Problem != "" || len(a.LeftOut) > 0 || !strings.EqualFold(typed, v.Value) {
			return nil, fmt.Errorf("line %d: an address of %s %s", v.Line, ServiceFoldersKey, want)
		}
		if !slices.Contains(out, a.Address) {
			out = append(out, a.Address)
		}
	}
	return out, nil
}

// AddressOwner is the entry that lists address, or another name of the same
// port of the caller's machine, other than folder's; ok is false when none
// does.
func AddressOwner(list []ServiceFolder, address, folder string) (ServiceFolder, bool) {
	for _, s := range list {
		if s.Folder == folder {
			continue
		}
		for _, a := range s.Addresses {
			if a == address || SameMachineAddress(a, address) {
				return s, true
			}
		}
	}
	return ServiceFolder{}, false
}

// LinkingServiceFolders are the services.folders entries an index run links
// by (row ST-52): those with addresses, those a clients.service_bases
// answer needs, and the entries that decide which folders these cover (the
// same service, a folder inside one of theirs) or that an address names. An
// address on localhost also needs the entries that say which folders run as a
// Compose or Kubernetes service: localhost is the container there.
// Empty when nothing links by the section.
func LinkingServiceFolders(c Config) []ServiceFolder {
	needed := map[string]bool{}
	for _, b := range c.Clients.ServiceBases {
		needed[strings.TrimPrefix(b.Service, ServiceNamed)] = true
	}
	hosts, services, local := map[string]bool{}, map[string]bool{}, false
	for _, s := range c.ServiceFolders {
		if len(s.Addresses) > 0 || needed[s.Service] {
			services[s.Service] = true
		}
		for _, a := range s.Addresses {
			host, _ := SplitServiceAddress(a)
			first, _, _ := strings.Cut(host, ".")
			hosts[host], hosts[first] = true, true
			local = local || secretclass.LoopbackHost(host)
		}
	}
	var folders []string
	for _, s := range c.ServiceFolders {
		if services[s.Service] {
			folders = append(folders, s.Folder)
		}
	}
	var out []ServiceFolder
	for _, s := range c.ServiceFolders {
		keep := services[s.Service] || hosts[strings.ToLower(s.Name())] || local && strings.Contains(s.Service, ":")
		for _, f := range folders {
			keep = keep || f == "." || strings.HasPrefix(s.Folder, f+"/")
		}
		if keep && len(services) > 0 {
			out = append(out, s)
		}
	}
	return out
}

// canonicalServiceFolders is LinkingServiceFolders without lines, in an
// order that does not depend on the file's.
func canonicalServiceFolders(c Config) []ServiceFolder {
	out := LinkingServiceFolders(c)
	for i := range out {
		out[i].Line = 0
		out[i].Addresses = append([]string(nil), out[i].Addresses...)
		sort.Strings(out[i].Addresses)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	return out
}

// URLAddress is the host:port a URL's host, port and scheme name, as
// addresses are written; "" without a host.
func URLAddress(host, port, scheme string) string {
	if host == "" {
		return ""
	}
	if port == "" {
		port = "80"
		if strings.EqualFold(scheme, "https") {
			port = "443"
		}
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return sameHost(host) + ":" + port
}
