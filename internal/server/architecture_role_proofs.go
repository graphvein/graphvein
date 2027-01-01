package server

import (
	"path"
	"slices"
	"strings"
)

// This file is the closed list of proofs (ADR 0156, "The proofs" at the head
// of the CR table). A row says what a component most likely is; that is a fact
// only when the proof of its role holds. Every other role is inferred.

// roleProof is one entry of the list: the role, the sentence of the contract,
// and the check.
type roleProof struct {
	role, text string
	holds      func(f *roleFacts, m *archModel, r *archRole) bool
}

// roleProofs is the list, in the order of the contract.
var roleProofs = []roleProof{
	{roleDesktop, "`tauri.conf.json` with the Rust program beside it; or the start command runs Electron and the file it starts is stored outside folders of examples", func(f *roleFacts, _ *archModel, _ *archRole) bool {
		dir := f.c.Directory
		if f.hashes[joinDir(dir, "tauri.conf.json")] != "" {
			return f.hashes[joinDir(dir, "Cargo.toml")] != "" && (f.hashes[joinDir(dir, "src/main.rs")] != "" || f.hashes[joinDir(dir, "src/lib.rs")] != "")
		}
		return slices.ContainsFunc(f.run, func(x command) bool {
			file := f.electronFile(x)
			return x.program == "electron" && file != "" && f.hashes[joinDir(dir, file)] != "" && !helperPlace(file)
		})
	}},
	{roleMobile, "the Android application plugin; or the start command is Expo's or React Native's own", func(f *roleFacts, _ *archModel, r *archRole) bool {
		if len(r.Assumptions) > 0 {
			return false
		}
		return slices.ContainsFunc(f.run, func(x command) bool { return x.program == "expo" || x.program == "react-native" }) || strings.HasPrefix(r.Evidence[0], "Built as an Android app")
	}},
	{roleWebApp, "the start command is a page framework's own command, the framework is declared, the component creates no server of its own, and nobody declares it", func(f *roleFacts, _ *archModel, r *archRole) bool {
		if r.Row != "CR-A4" || len(f.allServers) > 0 || f.offers != "" || f.dependent != "" {
			return false
		}
		for name := range pageFrameworks {
			if _, file := depends(f.c, name); file != "" && slices.ContainsFunc(f.run, func(x command) bool { return pageStart(x, name) }) {
				return true
			}
		}
		return false
	}},
	{roleWebsite, "the start command is the site generator's own", func(f *roleFacts, _ *archModel, _ *archRole) bool {
		return slices.ContainsFunc(f.run, func(x command) bool { return siteCommands[x.program] }) && f.offers == ""
	}},
	{roleServer, "stored routes, procedures or a gRPC service in production code outside folders of tests, tools, examples, fixtures and plugins; the component's own program starts to listen, not on the same machine only; and it installs and defines no command, holds one program at most and offers no code; a manifest or a Compose service covers it", func(f *roleFacts, _ *archModel, r *archRole) bool {
		c := f.c
		if r.Row != "CR-S1" || c.State == componentUnassigned || len(f.bins) > 0 || contains(c.Kinds, kindCLI) || f.offers != "" || len(f.mains)+len(f.named) > 1 {
			return false
		}
		if len(f.routes) == 0 && c.Counts.Procedures == 0 && !slices.ContainsFunc(f.servers, func(s roleServerPlace) bool { return s.grpc }) {
			return false
		}
		runs := f.start != nil || f.program() || f.container != "" || f.spring != ""
		return runs && (f.spring != "" || slices.ContainsFunc(f.run, serverStart) || slices.ContainsFunc(f.servers, func(s roleServerPlace) bool { return !s.idle && !s.local }))
	}},
	{roleCLI, "the code defines commands (stored `cli_command`) and nothing in the component serves requests", func(f *roleFacts, m *archModel, _ *archRole) bool {
		c := f.c
		return contains(c.Kinds, kindCLI) && c.Counts.Routes == 0 && c.Counts.Procedures == 0 && len(f.allServers) == 0 && len(f.listeners) == 0 && m.routers[c.Directory] == ""
	}},
	{rolePackage, "another component imports or calls its code (a stored link), its manifest offers that code or the other one declares it, and it has no program, no start command and no container", func(f *roleFacts, m *archModel, _ *archRole) bool {
		return m.codeUsers[f.c.Directory] > 0 && (f.offers != "" || f.dependent != "") && !f.program() && f.runsAs == "" && f.start == nil && !f.image && len(f.bins) == 0
	}},
	{roleTests, "every file but the manifests is test code", func(_ *roleFacts, _ *archModel, r *archRole) bool { return r.Row == "CR-T1" }},
	{roleTooling, "the top folder: a workspace file lists its packages, it holds no program code of its own, it can't be imported and nobody declares it", func(f *roleFacts, _ *archModel, r *archRole) bool {
		return r.Row == "CR-T5" && f.lists != "" && len(f.files.code) == 0 && f.files.topCode == 0 && f.offers == "" && f.dependent == "" && !f.program() && len(f.bins) == 0
	}},
	{roleWorker, "a Wrangler file with `main` and no page folder", func(f *roleFacts, m *archModel, r *archRole) bool {
		file, _ := f.wrangler(m)
		return r.Row == "CR-W1" && file != "" && !f.old
	}},
	{roleDatabase, dataProof, imageStarts},
	{roleQueue, dataProof, imageStarts},
	{roleInfra, "a file of the tool itself (`cdk.json`, `Pulumi.yaml`, `alchemy.run.ts`, or Terraform files only) and no other program", func(f *roleFacts, _ *archModel, _ *archRole) bool {
		tool := f.files.terraform > 0
		for _, name := range []string{"cdk.json", "Pulumi.yaml", "alchemy.run.ts"} {
			tool = tool || f.hashes[joinDir(f.c.Directory, name)] != ""
		}
		return tool && f.files.source == 0 && len(f.bins) == 0 && f.start == nil && !f.program()
	}},
}

const dataProof = "the image itself is started, without an `ENTRYPOINT`, `CMD` or `command` of its own; a gateway by the same proof"

func imageStarts(f *roleFacts, _ *archModel, r *archRole) bool {
	return r.Row == "CR-D1" && !slices.ContainsFunc(f.dockerfiles, ownStart)
}

// plainAssumptions are what an inferred role assumes where its row names
// nothing more exact.
var plainAssumptions = map[string]string{
	roleWebApp: "people open it in a browser", roleDesktop: "people start it as a desktop app", roleMobile: "people start it on a phone", roleWebsite: "it builds a site of texts",
	roleServer: "it answers requests", roleWorker: "it works in the background", roleService: "it keeps running as a service", roleCLI: "people start it from a command line",
	roleInfra: "it creates resources of a provider or starts what others run on", rolePackage: "other programs import it", roleTooling: "it helps to build and run the other components",
	roleDatabase: "the container runs the database of its image", roleQueue: "the container runs the queue of its image", roleGateway: "the container runs the proxy of its image",
	roleExample: "it shows how the others are used", roleNative: "it is a part of a mobile app", roleTests: "it tests the others",
}

// settleRole makes a role a fact where its proof holds, and gives it an
// assumption where none does.
func (m *archModel) settleRole(f *roleFacts, r *archRole) {
	if r.ID == roleNotKnown {
		r.Assumptions = nil
		return
	}
	for _, p := range roleProofs {
		// What holds for the code of a copy for others doesn't hold for the
		// project.
		if f.copies == "" && p.role == r.ID && p.holds(f, m, r) {
			r.Assumptions = nil
			return
		}
	}
	r.assume()
}

// assume adds the plain assumption of the role to one that has none.
func (r *archRole) assume() {
	if len(r.Assumptions) == 0 {
		r.assuming("role_"+r.ID, "The role assumes that "+plainAssumptions[r.ID]+".")
	}
}

// workspaceFiles are the files whose content lists the packages of a
// repository, and the settings a proof reads.
var workspaceFiles = map[string]bool{"pnpm-workspace.yaml": true, "package.json": true, "lerna.json": true, "Cargo.toml": true, "pyproject.toml": true, "go.work": true, "settings.gradle": true, "settings.gradle.kts": true, "pom.xml": true}

func signFile(f string) bool {
	return workspaceFiles[path.Base(f)] || strings.HasPrefix(path.Base(f), "wrangler.")
}
