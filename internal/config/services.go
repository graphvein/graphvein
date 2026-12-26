package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// This file holds services.folders (ADR 0116): the service the user names
// for a repository folder whose service Graphvein does not know. It is read
// at request time by the views, the generated documents and try-it. Only
// its addresses (service_addresses.go) make it an index input that links
// calls.

// ServiceFoldersKey is the declaration's key in graphvein.yaml.
const ServiceFoldersKey = "services.folders"

// ServiceFolder is one services.folders entry.
type ServiceFolder struct {
	// Folder is a clean, relative, slash-separated folder ("." for the
	// repository root).
	Folder string `json:"folder"`
	// Service is what was chosen: compose:<service> or
	// kubernetes:<namespace>/<name>, the references clients.service_bases
	// takes, or a free name.
	Service string `json:"service"`
	// Addresses are the hosts and ports at which other code reaches the
	// service, each host:port (row RS-18).
	Addresses []string `json:"addresses,omitempty"`
	Line      int      `json:"line"`
}

// Name is the service's name: the reference's last part, or the free name.
func (s ServiceFolder) Name() string { return ServiceRefName(s.Service) }

// ServiceRefName is the name a services.folders value shows.
func ServiceRefName(v string) string {
	for i := len(v) - 1; i >= 0; i-- {
		if v[i] == ':' || v[i] == '/' {
			return v[i+1:]
		}
	}
	return v
}

// ServiceNameProblem says why s is not a free service name, or "". The
// characters are Compose's, so a name is safe in a file name, a link and a
// key of base_urls.
func ServiceNameProblem(s string) string {
	if s == "" || len(s) > 63 {
		return "must be 1 to 63 characters"
	}
	for i, c := range s {
		alnum := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
		if !alnum && (i == 0 || c != '.' && c != '_' && c != '-') {
			return "may contain only letters, digits, '.', '_' and '-', and starts with a letter or digit"
		}
	}
	return ""
}

// ServiceFolderProblem says why (folder, service) is not a valid entry, or
// "".
func ServiceFolderProblem(folder, service string) string {
	if folder != "." && !scopePathValid(folder) {
		return fmt.Sprintf("folder %q must be a folder inside the repository, written with / and without a leading or trailing /, . or .. (the repository root is .)", folder)
	}
	if len(folder) > 1000 {
		return "folder must be at most 1000 bytes"
	}
	// Each part after the prefix is one name: "compose:a:b" names nothing.
	parts := []string{service}
	if rest, ok := strings.CutPrefix(service, ServiceCompose); ok {
		parts = []string{rest}
	} else if rest, ok := strings.CutPrefix(service, ServiceKubernetes); ok {
		parts = strings.Split(rest, "/")
		if len(parts) != 2 {
			return fmt.Sprintf("service %q must be a name, compose:<service> or kubernetes:<namespace>/<name>", service)
		}
	}
	for _, part := range parts {
		if p := ServiceNameProblem(part); p != "" {
			if strings.ContainsAny(part, ":/") {
				p = "must be a name, compose:<service> or kubernetes:<namespace>/<name>"
			}
			return fmt.Sprintf("service %q %s", service, p)
		}
	}
	return ""
}

// WithoutServicesHash names graphvein.yaml's text without its services
// section: comments kept, layout normalised, "" for a file that does not
// parse. What an index run stores depends on that section only through
// the index input ST-52 records, so a file that differs in nothing else
// is not a changed one (row ST-51).
func WithoutServicesHash(data []byte) string {
	next, err := editConfig(data, func(root *yaml.Node) error {
		removeKey(root, "services")
		return nil
	})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(next)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// RewritesLayout reports that writing graphvein.yaml changes the layout of
// text that no edit touched.
func RewritesLayout(data []byte) bool {
	if len(data) == 0 {
		return false
	}
	next, err := editConfig(data, func(*yaml.Node) error { return nil })
	return err == nil && !bytes.Equal(next, data)
}

// decodeServices reads the services section.
func decodeServices(n *yaml.Node) ([]ServiceFolder, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("services must be a mapping")
	}
	out := []ServiceFolder{}
	seenKey := false
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value != "folders" {
			return nil, fmt.Errorf("line %d: unknown services key %s", k.Line, k.Value)
		}
		if seenKey {
			return nil, fmt.Errorf("line %d: duplicate services key folders", k.Line)
		}
		seenKey = true
		if v.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("line %d: %s must be a list", v.Line, ServiceFoldersKey)
		}
		if len(v.Content) > maxDeclarations {
			return nil, fmt.Errorf("line %d: %s holds at most %d entries", v.Line, ServiceFoldersKey, maxDeclarations)
		}
		seen := map[string]int{}
		for _, item := range v.Content {
			entry, addressNode := withoutKey(item, "addresses")
			f, err := stringFields(entry, ServiceFoldersKey, []string{"folder", "service"}, nil)
			if err != nil {
				return nil, err
			}
			if p := ServiceFolderProblem(f["folder"], f["service"]); p != "" {
				return nil, fmt.Errorf("line %d: %s %s", item.Line, ServiceFoldersKey, p)
			}
			if at, dup := seen[f["folder"]]; dup {
				return nil, fmt.Errorf("line %d: %s declares %s again (first at line %d)", item.Line, ServiceFoldersKey, f["folder"], at)
			}
			seen[f["folder"]] = item.Line
			s := ServiceFolder{Folder: f["folder"], Service: f["service"], Line: item.Line}
			if addressNode != nil {
				if s.Addresses, err = decodeAddresses(addressNode); err != nil {
					return nil, err
				}
			}
			for _, a := range s.Addresses {
				if by, dup := AddressOwner(out, a, s.Folder); dup {
					return nil, fmt.Errorf("line %d: %s", item.Line, addressTaken(a, by))
				}
			}
			out = append(out, s)
		}
	}
	return out, nil
}

// SetServiceFolder declares the service of a folder. An entry of the same
// folder keeps everything but its service and the addresses that change, the
// comments between them included; an entry that says the same already is no
// edit.
func SetServiceFolder(data []byte, s ServiceFolder) ([]byte, error) {
	if c, err := Parse(File, data); err == nil {
		for _, have := range c.ServiceFolders {
			if have.Folder == s.Folder && have.Service == s.Service && slices.Equal(have.Addresses, s.Addresses) {
				return data, nil
			}
		}
	}
	return editConfig(data, func(root *yaml.Node) error {
		list, err := declarationList(root, "services", "folders")
		if err != nil {
			return err
		}
		item := mappingNode("folder", str(s.Folder), "service", str(s.Service))
		for _, n := range list.Content {
			if scalarField(n, "folder") == s.Folder {
				item = n
				if v := mappingValue(n, "service"); v != nil && v.Value != s.Service {
					v.Value, v.Style, v.Tag = s.Service, 0, "!!str"
				}
			}
		}
		setAddresses(item, s.Addresses)
		replaceOrAppend(list, item, func(n *yaml.Node) bool { return n == item })
		return nil
	})
}

// setAddresses writes the addresses of an entry, keeping the lines of those
// it has already.
func setAddresses(item *yaml.Node, addresses []string) {
	list := mappingValue(item, "addresses")
	if len(addresses) == 0 {
		removeKey(item, "addresses")
		return
	}
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		item.Content = append(item.Content, str("addresses"), list)
	}
	old := list.Content
	list.Content = nil
	for _, a := range addresses {
		line := str(a)
		for _, n := range old {
			if ReadServiceAddress(n.Value).Address == a {
				line = n
			}
		}
		list.Content = append(list.Content, line)
	}
}

// RemoveServiceFolder removes the entry of a folder.
func RemoveServiceFolder(data []byte, folder string) ([]byte, error) {
	return RemoveDeclaration(data, ServiceFoldersKey, func(n *yaml.Node) bool { return scalarField(n, "folder") == folder })
}

// addressTaken says that an address is another entry's.
func addressTaken(address string, by ServiceFolder) string {
	return fmt.Sprintf("%s already belongs to %s (%s:%d)", address, by.Name(), File, by.Line)
}

// withoutKey is a mapping without one key, and that key's value (nil when
// it has none).
func withoutKey(n *yaml.Node, key string) (*yaml.Node, *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return n, nil
	}
	rest := *n
	rest.Content = nil
	var value *yaml.Node
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key && value == nil {
			value = n.Content[i+1]
			continue
		}
		rest.Content = append(rest.Content, n.Content[i], n.Content[i+1])
	}
	return &rest, value
}
