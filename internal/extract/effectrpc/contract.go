package effectrpc

import (
	"fmt"
	"strings"
)

// Row is one row of the Effect RPC claim contract (docs/extract/effect-rpc.md;
// docs/contract/claims/effect-rpc.md). Every branch that states a fact, or
// refuses one, reports its row through tag, so TestEffectRPCContract can check
// that the code, both tables and the fixtures stay 1:1.
type Row struct {
	ID string
}

// Contract lists the rows in table order; ER-D is the single default branch
// and comes last.
var Contract = []Row{
	{ID: "ER-P1"}, {ID: "ER-P2"}, {ID: "ER-P3"}, {ID: "ER-P4"}, {ID: "ER-P5"}, {ID: "ER-P6"},
	{ID: "ER-G1"}, {ID: "ER-G2"}, {ID: "ER-G3"}, {ID: "ER-G4"}, {ID: "ER-G5"}, {ID: "ER-G6"},
	{ID: "ER-L1"},
	{ID: "ER-S1"}, {ID: "ER-S2"},
	{ID: "ER-H1"}, {ID: "ER-H2"}, {ID: "ER-H3"}, {ID: "ER-H4"}, {ID: "ER-H5"},
	{ID: "ER-C1"}, {ID: "ER-C2"}, {ID: "ER-C3"}, {ID: "ER-C4"}, {ID: "ER-C5"}, {ID: "ER-C6"}, {ID: "ER-C7"},
	{ID: "ER-F1"}, {ID: "ER-F2"}, {ID: "ER-F3"},
	{ID: "ER-A1"}, {ID: "ER-A2"}, {ID: "ER-A3"}, {ID: "ER-A4"},
	{ID: "ER-U1"}, {ID: "ER-U2"}, {ID: "ER-U3"},
	{ID: "ER-D"},
}

var tagHook func(row string)

// SetTagHook installs (or, with nil, removes) the hook every branch reports
// its row to. Tests only; linking is single-threaded.
func SetTagHook(hook func(row string)) { tagHook = hook }

func tag(row string) {
	if tagHook != nil {
		tagHook(row)
	}
}

// Assumption ids of rpc_call and rpc_procedure nodes (attribute assumes);
// their texts are in the attribute assumption_texts at the same index.
const (
	// AssumeTag: a call or handler is joined to the only procedure of its
	// tag, because the group or the client it belongs to was not read (rows
	// ER-A1 and ER-F3).
	AssumeTag = "effect_rpc_tag"
	// AssumeCondition: a function sends the procedure only under a
	// condition (row ER-F2).
	AssumeCondition = "effect_rpc_condition"
	// AssumePart: a later part of an open group that was not read leaves the
	// procedure as it is (row ER-A2).
	AssumePart = "effect_rpc_group_part"
	// AssumeService: the program uses the implementation of a service that
	// was read, not another one (row ER-A3).
	AssumeService = "effect_rpc_service"
	// AssumeType: the server that a client known by its declared type calls
	// serves the group the type names (row ER-A4).
	AssumeType = "effect_rpc_type_group"
)

type assumption struct {
	id, text string
	// groups are the open groups a handlers object is registered through.
	groups []holder
}

// holder is a group as a text names it: its name, or its line, and its file.
type holder struct{ name, file string }

// assumeOpenGroup says that an open group contains a procedure, or that one of
// several does when one handler is registered through all of them.
func assumeOpenGroup(path string, groups ...holder) assumption {
	var names []string
	for i, g := range groups {
		name := g.name
		if i == len(groups)-1 || groups[i+1].file != g.file {
			name += " in " + g.file
		}
		names = append(names, name)
	}
	if len(names) == 1 {
		return assumption{AssumeTag, fmt.Sprintf("The group %s is built when the code runs. The link assumes that it contains %s, the only procedure with this name in the repository.", names[0], path), groups}
	}
	last := len(names) - 1
	return assumption{AssumeTag, fmt.Sprintf("The groups %s and %s are built when the code runs. The link assumes that one of them contains %s, the only procedure with this name in the repository.", strings.Join(names[:last], ", "), names[last], path), groups}
}

// assumeType has the words of the same assumption about a tRPC client.
func assumeType(g *group) assumption {
	return assumption{id: AssumeType, text: fmt.Sprintf("The client is typed with the group %s from %s. The link assumes that the server it calls serves this group.", g.title(), g.file)}
}

func assumePart(path, group, file string) assumption {
	return assumption{id: AssumePart, text: fmt.Sprintf("A part of the group %s in %s is built when the code runs. The link assumes that this part leaves %s as it is written.", group, file, path)}
}

func assumeService(name, read, other string) assumption {
	return assumption{id: AssumeService, text: fmt.Sprintf("The service %s is provided at %s and at %s. Graphvein did not read the second one. The link assumes that the program uses the first.", name, read, other)}
}

func assumeTypedService(name, other string) assumption {
	return assumption{id: AssumeService, text: fmt.Sprintf("The service %s is provided at %s, which Graphvein did not read. The link assumes that it is a client of the group its type names.", name, other)}
}

func assumeHelper(path, helper string) assumption {
	return assumption{id: AssumeTag, text: fmt.Sprintf("Graphvein did not find the client that %s calls. The link assumes that it calls %s, the only procedure with this name in the repository.", helper, path)}
}

func assumeCondition(path, helper string) assumption {
	return assumption{id: AssumeCondition, text: fmt.Sprintf("%s calls the procedure it is given only under a condition. The link assumes that it calls %s here.", helper, path)}
}
