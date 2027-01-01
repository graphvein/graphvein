package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/openapi"
	"github.com/graphvein/graphvein/internal/routeservice"
	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/storeloc"
)

// openapiCommand writes the OpenAPI document of a repository's stored
// routes (T029, docs/cli/openapi.md). It reads the store and graphvein.yaml
// (explorer.path_values) only: no index run, no source file, no network.
func openapiCommand(args []string, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("openapi", flag.ContinueOnError)
	f.SetOutput(stderr)
	repo := f.String("repository", "", "logical repository ID (defaults to graphvein.yaml, then the directory name); with --project, the member")
	format := f.String("format", openapi.FormatJSON, "json or yaml")
	out := f.String("out", "", "write the document to this file instead of standard output")
	service := f.String("service", "", "write the document of one service: its name, or folder:DIR for routes whose service is not known")
	outDir := f.String("out-dir", "", "write one document per service into this directory")
	projectArg := f.String("project", "", "project manifest (graphvein-project.yaml) or its directory: write the document of one member")
	var positional []string
	rest := args
	for len(rest) > 0 {
		if err := f.Parse(rest); err != nil {
			return 2
		}
		if f.NArg() == 0 {
			break
		}
		positional = append(positional, f.Arg(0))
		rest = f.Args()[1:]
	}
	usage := "usage: graphvein openapi [path] [--service NAME] [--format json|yaml] [--out file | --out-dir DIR] [--repository ID] | graphvein openapi --project DIR [--repository MEMBER] [--service NAME] [--format json|yaml] [--out file | --out-dir DIR]"
	if len(positional) > 1 || *outDir != "" && (*out != "" || *service != "") || *format != openapi.FormatJSON && *format != openapi.FormatYAML || *projectArg != "" && len(positional) > 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	repoGiven, serviceGiven, outDirGiven := false, false, false
	f.Visit(func(fl *flag.Flag) {
		repoGiven = repoGiven || fl.Name == "repository"
		serviceGiven = serviceGiven || fl.Name == "service"
		outDirGiven = outDirGiven || fl.Name == "out-dir"
	})
	// An unset variable of a script never means the whole repository.
	if serviceGiven && *service == "" || outDirGiven && *outDir == "" {
		fmt.Fprintln(stderr, "--service and --out-dir need a value; leave the flag out for the whole repository's document")
		return 2
	}
	ctx := context.Background()
	var (
		s           store.Store
		repository  string
		checkout    string
		projectEnvs []config.ProjectEnvironment
		cfg         config.Config
		err         error
	)
	if *projectArg != "" {
		s, repository, checkout, cfg, projectEnvs, err = openProjectMember(ctx, *projectArg, *repo, repoGiven)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	} else {
		root := "."
		if len(positional) == 1 {
			root = positional[0]
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		checkout = abs
		var override *string
		if repoGiven {
			override = repo
		}
		if repository, err = config.ResolveRepository(abs, override); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if cfg, err = config.Load(abs); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if loc, err := locate(abs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		} else if loc.Origin != storeloc.OriginPostgres && !loc.Exists {
			fmt.Fprintf(stderr, "repository %s is not indexed (no store at %s); run graphvein index first\n", repository, loc.Path)
			return 1
		}
		if s, err = openReadStore(ctx, abs); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	}
	defer s.Close()
	in, err := openapi.Read(ctx, s, repository, cfg.Explorer.PathValues)
	if err == nil && len(in.PathValues) > 0 {
		var marks *server.TextMarks
		if marks, err = server.NewTextMarks(ctx, s, repository, checkout); err == nil {
			err = marks.Document(&in)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	in.Servers = openapi.Servers(projectEnvs, cfg.TryIt.Environments, repository)
	if in.Run == nil {
		fmt.Fprintf(stderr, "repository %s is not indexed; run graphvein index first\n", repository)
		return 1
	}
	if in.Services, err = routeservice.Read(ctx, s, repository, cfg.ServiceFolders); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	serversOf := func(o routeservice.Owner) []openapi.Server {
		return openapi.ServiceServers(projectEnvs, cfg.TryIt.Environments, repository, o.ID)
	}
	if *outDir != "" {
		return writeServiceDocuments(in, *outDir, *format, serversOf, stderr)
	}
	var doc *openapi.Document
	if *service != "" {
		var found *routeservice.Owner
		var keys []string
		parts := openapi.Parts(in)
		for i := range parts {
			keys = append(keys, parts[i].Key)
			if parts[i].Key == *service {
				found = &parts[i].Owner
			}
		}
		switch {
		case parts == nil:
			fmt.Fprintf(stderr, "no service %q: fewer than two known services own routes of %s, so it has one document; leave out --service\n", *service, repository)
			return 2
		case found == nil:
			fmt.Fprintf(stderr, "no route belongs to a service %q (services: %s)\n", *service, strings.Join(keys, ", "))
			return 2
		}
		in.Servers = serversOf(*found)
		doc = openapi.GeneratePart(in, *found)
	} else {
		doc = openapi.Generate(in)
		if n, owners := openapi.ServicesInConflict(in, doc); n > 0 {
			var names, folders []string
			for _, o := range owners {
				if o.Known {
					names = append(names, o.Label)
				} else {
					folders = append(folders, o.Label)
				}
			}
			who := "services (" + strings.Join(names, ", ") + ")"
			if len(folders) > 0 {
				unknown := "folders whose service is not known (" + strings.Join(folders, ", ") + ")"
				if len(names) == 0 {
					who = unknown
				} else {
					who += " and " + unknown
				}
			}
			paths := "1 equal route as a conflict"
			if n > 1 {
				paths = fmt.Sprintf("%d equal routes as conflicts", n)
			}
			fmt.Fprintf(stderr, "note: %s register equal routes, so this document lists %s, without an operation; --out-dir DIR writes one document per service, --service NAME one of them\n", who, paths)
		}
	}
	data, err := openapi.Encode(doc, *format)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if *out == "" {
		if _, err := stdout.Write(data); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if err := config.WriteFileAtomic(*out, data); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// writeServiceDocuments writes one document per service into dir, created
// when absent, and names each on stderr. A repository whose routes are not
// split by service gets its one document, named after the repository, so a
// script need not tell the two apart. Other files of dir are left alone.
func writeServiceDocuments(in openapi.Input, dir, format string, servers func(routeservice.Owner) []openapi.Server, stderr io.Writer) int {
	var files []openapi.File
	var err error
	if parts := openapi.Parts(in); parts != nil {
		files, err = openapi.Files(in, parts, format, servers)
	} else {
		var data []byte
		data, err = openapi.Encode(openapi.Generate(in), format)
		files = []openapi.File{{Name: openapi.SafeFileName(in.Repository) + "." + format, Data: data}}
	}
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	for i := 0; err == nil && i < len(files); i++ {
		path := filepath.Join(dir, files[i].Name)
		if err = config.WriteFileAtomic(path, files[i].Data); err == nil {
			fmt.Fprintln(stderr, "wrote "+path)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// openProjectMember opens the project store and reads the named member's
// graphvein.yaml (the defaults for a member without a checkout here).
func openProjectMember(ctx context.Context, manifest, repository string, given bool) (store.Store, string, string, config.Config, []config.ProjectEnvironment, error) {
	dir, err := projectDir(manifest)
	if err != nil {
		return nil, "", "", config.Config{}, nil, err
	}
	project, err := config.LoadProject(dir)
	if err != nil {
		return nil, "", "", config.Config{}, nil, err
	}
	var names []string
	var member *config.Member
	for i, m := range project.Members {
		names = append(names, m.Repository)
		if given && m.Repository == repository || !given && len(project.Members) == 1 {
			member = &project.Members[i]
		}
	}
	if member == nil {
		if !given {
			return nil, "", "", config.Config{}, nil, fmt.Errorf("project %s has members %s; name one with --repository (one document per member)", project.Name, strings.Join(names, ", "))
		}
		return nil, "", "", config.Config{}, nil, fmt.Errorf("%q is not a member of project %s (members: %s)", repository, project.Name, strings.Join(names, ", "))
	}
	cfg := config.Defaults()
	if member.Checkout {
		if cfg, err = config.Load(member.Path); err != nil {
			return nil, "", "", config.Config{}, nil, err
		}
	}
	s, err := openReadStore(ctx, project.Dir)
	if err != nil {
		return nil, "", "", config.Config{}, nil, err
	}
	checkout := ""
	if member.Checkout {
		checkout = member.Path
	}
	return s, member.Repository, checkout, cfg, project.TryIt, nil
}
