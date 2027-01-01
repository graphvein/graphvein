package entry

import (
	"github.com/graphvein/graphvein/internal/contract"
)

// EffectTable is the claim contract of the commands of Effect programs
// (docs/contract/claims/entry-effect.md).
var EffectTable = Table{
	Name:    "effect",
	Doc:     "docs/contract/claims/entry-effect.md",
	Section: "### Effect commands",
	Rows:    []string{"EC-1", "EC-2", "EC-3", "EC-4", "EC-5", "EC-6", "ET-1", "ET-2", "ET-3", "ET-4", "ET-D", "EC-D"},
}

// EffectInferred is the inferred tier table of the family: no claim of it was
// adjudicated yet.
var EffectInferred = []InferredFamily{
	{Family: "effect-cli", Set: "EA-2"},
	{Family: "effect-cli", Set: "EA-3"},
	{Family: "effect-cli", Set: "EA-5"},
	{Family: "effect-cli", Set: "EA-7"},
	{Family: "effect-cli", Set: "EA-8"},
	{Family: "effect-cli", Set: "EA-9"},
	{Family: "effect-mcp", Set: "EA-2"},
	{Family: "effect-mcp", Set: "EA-3"},
	{Family: "effect-mcp", Set: "EA-4"},
	{Family: "effect-mcp", Set: "EA-5"},
	{Family: "effect-mcp", Set: "EA-7"},
}

// effectReleases are the releases whose source the rows follow.
var effectReleases = map[string]string{"3": "@effect/cli@0.77.2", "4": "effect@4.2.1"}

// EffectCommand is one command of a program.
type EffectCommand struct {
	File             string
	Owner, OwnerName string
	Span             contract.Span
	Hash             string
	Program          string
	Path             []string
	Aliases          []string
	Hidden           bool
	Conditional      bool
	// Handler is "", function (Identity), inline or unproven.
	Handler, Identity string
	// Steps marks a command that goes through a function that was not
	// followed, Adopted one that stands below a list the code builds when it
	// runs (row EC-4).
	Steps, Adopted bool
	// Assumed marks a command of a program that runs a command it is given,
	// where the command it gets is not read (row EC-6).
	Assumed bool
	// Parent is the index of the parent command in the list, -1 for a root.
	Parent int
	// Release is the major version the rows read: "3" or "4".
	Release string
}

// EffectUnlisted counts the commands or tools of a file that no program or
// server was found for.
type EffectUnlisted struct {
	File  string
	Count int
}

// EffectTool is one tool of an MCP server.
type EffectTool struct {
	File             string
	Owner, OwnerName string
	Span             contract.Span
	Hash             string
	Name             string
	// ReadOnly and Destructive are the hints the code writes.
	ReadOnly, Destructive *bool
	// Handler is "" when it is not read, else function (Identity), inline or
	// unproven.
	Handler, Identity string
	// Steps marks a tool whose set goes through a function that was not
	// followed.
	Steps   bool
	Release string
	// Filtered marks a tool that the code itself offers to some callers only,
	// Conditional one whose set a condition leaves out.
	Filtered, Conditional bool
}

// effectToolReleases are the releases of the tool library the rows follow.
var effectToolReleases = map[string]string{"3": "@effect/ai@0.37.0", "4": "effect@4.2.1"}

// passEffect claims the commands and tools that internal/extract/effectrpc read.
func passEffect(in Input, b *Builder) error {
	ids := make([]string, len(in.EffectCommands))
	for i, c := range in.EffectCommands {
		assumes := []string{"EA-2", "EA-3"}
		row := "EC-1"
		if c.Parent >= 0 {
			row = "EC-2"
		}
		if c.Steps {
			tag("EC-5")
			assumes = append(assumes, "EA-5")
		}
		assumes = append(assumes, "EA-7")
		if c.Adopted {
			row = "EC-4"
			assumes = append(assumes, "EA-8")
		}
		if c.Assumed {
			assumes = append(assumes, "EA-9")
			if c.Parent < 0 {
				row = "EC-6"
			}
		}
		band, ok := b.admitted(EffectInferred, "effect-cli", assumes...)
		if !ok {
			continue
		}
		tag("EC-3")
		handler := Handler{Kind: HandlerNone}
		if c.Handler != "" {
			handler = Handler{Kind: c.Handler, Identity: c.Identity}
		}
		extra := map[string]any{"deprecated_unknown": true}
		if handler.Kind == HandlerUnproven {
			extra["runnable_unknown"] = true
		}
		site := Site{File: c.File, Span: c.Span, Hash: c.Hash}
		if c.Owner != "" && c.OwnerName != "" {
			site.Owner, site.OwnerName = c.Owner, c.OwnerName
		}
		ids[i] = b.Command(Command{Site: site, Row: row, Framework: "effect", Program: c.Program, Path: c.Path, Aliases: c.Aliases, Hidden: c.Hidden,
			Conditional: c.Conditional, Runnable: handler.Kind != HandlerNone, Handler: handler, Extra: extra,
			Inference: Inference{Assumes: assumes, VersionRead: effectReleases[c.Release], Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}})
		if c.Parent >= 0 && ids[c.Parent] != "" && ids[i] != "" {
			b.Subcommand(ids[c.Parent], ids[i], c.File, c.Span)
		}
	}
	for _, u := range in.EffectUnlisted {
		b.Tag("EC-D")
		b.Diagnose(u.File, "info", CodeRegistrationsUnread, RegistrationsMessage(regCommand, "Effect", u.Count, ""))
	}
	for _, t := range in.EffectTools {
		assumes := []string{"EA-2", "EA-3"}
		if t.Filtered {
			// The code shows a filter: the record says so and assumes nothing
			// about it.
			b.Tag("ET-4")
		} else {
			assumes = append(assumes, "EA-4")
		}
		if t.Steps {
			assumes = append(assumes, "EA-5")
		}
		assumes = append(assumes, "EA-7")
		band, ok := b.admitted(EffectInferred, "effect-mcp", assumes...)
		if !ok {
			continue
		}
		handler := Handler{Kind: HandlerUnproven}
		if t.Handler != "" {
			handler = Handler{Kind: t.Handler, Identity: t.Identity}
		}
		site := Site{File: t.File, Span: t.Span, Hash: t.Hash}
		if t.Owner != "" && t.OwnerName != "" {
			site.Owner, site.OwnerName = t.Owner, t.OwnerName
		}
		b.Tool(Tool{Site: site, Row: "ET-1", Name: t.Name, Library: "effect", ReadOnly: t.ReadOnly, Destructive: t.Destructive, Handler: handler, Conditional: t.Filtered || t.Conditional,
			Inference: Inference{Assumes: assumes, VersionRead: effectToolReleases[t.Release], Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}})
	}
	for _, u := range in.EffectUnserved {
		b.Tag("ET-D")
		b.Diagnose(u.File, "info", CodeRegistrationsUnread, RegistrationsMessage(regTool, "Effect", u.Count, ""))
	}
	return nil
}
