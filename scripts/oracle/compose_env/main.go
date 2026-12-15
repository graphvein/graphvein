//go:build ignore

// The Compose environment oracle of the service identity reader (T119,
// ADR 0107). Never run by CI: scripts/oracle/compose_env.sh builds it in a
// scratch module at compose-go v2.16.2 (Apache-2.0).
//
// It reads a manifest of cases (JSON: [{name, dir, files, shell}]), loads
// each project twice with compose-go, once with the case's shell
// environment and once with none, `.env` enabled (WithEnvFiles before
// WithDotEnv, which compose-go needs to read `.env` at all), and prints,
// per case and run, every service's resolved environment: a string, null
// for a key without a value, or the load error. Nothing in the projects
// runs.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"

	"github.com/compose-spec/compose-go/v2/cli"
)

type testCase struct {
	Name  string            `json:"name"`
	Dir   string            `json:"dir"`
	Files []string          `json:"files"`
	Shell map[string]string `json:"shell"`
}

type run struct {
	Error    string                        `json:"error,omitempty"`
	Services map[string]map[string]*string `json:"services,omitempty"`
}

func load(c testCase, shell map[string]string) run {
	var env []string
	keys := make([]string, 0, len(shell))
	for k := range shell {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		env = append(env, k+"="+shell[k])
	}
	var files []string
	for _, f := range c.Files {
		files = append(files, c.Dir+"/"+f)
	}
	o, err := cli.NewProjectOptions(files, cli.WithWorkingDirectory(c.Dir), cli.WithName("oracle"), cli.WithEnv(env), cli.WithEnvFiles(), cli.WithDotEnv)
	if err != nil {
		return run{Error: err.Error()}
	}
	p, err := o.LoadProject(context.Background())
	if err != nil {
		return run{Error: err.Error()}
	}
	out := run{Services: map[string]map[string]*string{}}
	for name, s := range p.Services {
		m := map[string]*string{}
		for k, v := range s.Environment {
			m[k] = v
		}
		out.Services[name] = m
	}
	return out
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: compose_env MANIFEST")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var cases []testCase
	if err := json.Unmarshal(data, &cases); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out := map[string]map[string]run{}
	for _, c := range cases {
		out[c.Name] = map[string]run{"shell": load(c, c.Shell), "noshell": load(c, nil)}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
