package config

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"go.yaml.in/yaml/v3"
)

// Clients supplies explicit bases only where source syntax cannot resolve
// them, and the opt-in that links committed bundler output (ADR 0085).
type Clients struct {
	BasePaths map[string]string
	// LinkGeneratedOutput (clients.link_generated_output) links the client
	// calls of committed bundler output, which are not linked by default.
	LinkGeneratedOutput bool
	// Wrappers are the valid clients.wrappers declarations (ADR 0097), in
	// file order; WrapperProblems the entries that are ignored, which the
	// index reports as client_wrapper_invalid diagnostics.
	Wrappers        []ClientWrapper
	WrapperProblems []WrapperProblem
	// EnvBases are the clients.env_bases declarations (ADR 0108), in file
	// order.
	EnvBases []EnvBase
	// ExternalBases are the clients.external_bases declarations (ADR
	// 0108): base keys declared external services.
	ExternalBases []string
	// ExampleBases (clients.example_bases) are base keys declared examples
	// (placeholder hosts), RequestHelpers (clients.request_helpers) helper
	// functions declared to send the request their caller passes them;
	// both are read by the outbound identity pass.
	ExampleBases   []string
	RequestHelpers []string
	// ServiceBases (clients.service_bases) are base keys declared to be
	// one of the project's own services (row SI-D3 of the outbound claim
	// contract): a Compose service or Kubernetes Service of this
	// repository's deployment files, or a project member.
	ServiceBases []ServiceBase
}

func decodeClients(n *yaml.Node) (Clients, error) {
	c := Clients{BasePaths: map[string]string{}}
	if n.Kind != yaml.MappingNode {
		return c, fmt.Errorf("clients must be a mapping")
	}
	seen := map[string]bool{}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode || k.Tag != "!!str" || k.Value != "base_paths" && k.Value != "link_generated_output" && k.Value != "wrappers" && k.Value != "env_bases" && k.Value != "external_bases" && k.Value != "example_bases" && k.Value != "request_helpers" && k.Value != "service_bases" {
			return c, fmt.Errorf("unknown clients key %s", k.Value)
		}
		if seen[k.Value] {
			return c, fmt.Errorf("duplicate clients key %s", k.Value)
		}
		seen[k.Value] = true
		if k.Value == "wrappers" {
			var err error
			if c.Wrappers, c.WrapperProblems, err = decodeWrappers(v); err != nil {
				return c, err
			}
			continue
		}
		if k.Value == "example_bases" || k.Value == "request_helpers" {
			list, err := decodeKeyList(v, "clients."+k.Value)
			if err != nil {
				return c, err
			}
			if k.Value == "example_bases" {
				c.ExampleBases = list
			} else {
				c.RequestHelpers = list
			}
			continue
		}
		if k.Value == "service_bases" {
			var err error
			if c.ServiceBases, err = decodeServiceBases(v); err != nil {
				return c, err
			}
			continue
		}
		if k.Value == "external_bases" {
			var err error
			if c.ExternalBases, err = decodeExternalBases(v); err != nil {
				return c, err
			}
			continue
		}
		if k.Value == "env_bases" {
			var err error
			if c.EnvBases, err = decodeEnvBases(v); err != nil {
				return c, err
			}
			continue
		}
		if k.Value == "link_generated_output" {
			if v.Kind != yaml.ScalarNode || v.Tag != "!!bool" || v.Decode(&c.LinkGeneratedOutput) != nil {
				return c, fmt.Errorf("clients.link_generated_output must be true or false")
			}
			continue
		}
		if v.Kind != yaml.MappingNode {
			return c, fmt.Errorf("clients.base_paths must be a mapping")
		}
		for j := 0; j < len(v.Content); j += 2 {
			dir, base := v.Content[j], v.Content[j+1]
			if dir.Kind != yaml.ScalarNode || dir.Tag != "!!str" || dir.Value != "." && !contract.ValidPath(dir.Value, false) {
				return c, fmt.Errorf("invalid clients directory %q", dir.Value)
			}
			if _, ok := c.BasePaths[dir.Value]; ok {
				return c, fmt.Errorf("duplicate clients directory %s", dir.Value)
			}
			if base.Kind != yaml.ScalarNode || base.Tag != "!!str" || base.Value != "" && !strings.HasPrefix(base.Value, "/") || strings.ContainsAny(base.Value, "\x00\r\n") {
				return c, fmt.Errorf("clients base path must be a string starting with /, or empty")
			}
			c.BasePaths[dir.Value] = base.Value
		}
	}
	return c, nil
}
