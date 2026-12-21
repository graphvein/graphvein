package server

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/helpkind"
)

// Two services serve POST /events (bus and orders); only bus serves GET
// /events and listens on port 4005 of the machine (a Procfile listener).
// The server-side calls read EVENTS_API, which no deployment file sets.

func placementRoutes() []contract.Node {
	route := func(file, method string) contract.Node {
		id, _ := contract.Identity("route", file, method+" /events")
		return contract.Node{Identity: id, Kind: "route", File: file, Span: &contract.Span{StartLine: 3},
			Attributes: map[string]any{"method": method, "paths": []any{map[string]any{"template": "/events", "full": true}}}}
	}
	return []contract.Node{route("bus/main.py", "POST"), route("bus/main.py", "GET"), route("orders/index.js", "POST")}
}

func placementModel() *identity.Model {
	return identity.NewModel([]contract.Node{identity.ListenerNode("Procfile", 1, "4005", "bus", "command", "uvicorn --port in Procfile")})
}

func serverCall(id, file, method, expression string) contract.Node {
	return contract.Node{Identity: id, Kind: "client_call", File: file, Name: id, Span: &contract.Span{StartLine: 7},
		Attributes: map[string]any{"status": "unplaced", "method": method, "language": "javascript", "server_side": "route_file", "base": "unresolved",
			"base_expression": expression, "base_env": "EVENTS_API", "unplaced_reason": "env_value_not_found",
			"service_identity": map[string]any{"row": "SI-6", "reason": "env_value_not_found"},
			"paths":            []any{map[string]any{"status": "unplaced", "template": "/events"}}}}
}

// TestQuestionsServerSideBases: rows HR-40, HR-41 and HR-45. A server-side
// call placed by its deployment files is not asked about; a value preset
// of an unplaced one is previewed by row SI-D4 (host and port), never by
// the path alone, and the preview's links are the pass's.
func TestQuestionsServerSideBases(t *testing.T) {
	expr := "process.env.EVENTS_API"
	post := serverCall("c1", "orders/index.js", "POST", expr)
	get := serverCall("c2", "query/index.js", "GET", expr)
	placed := serverCall("c3", "orders/other.js", "POST", "process.env.PLACED")
	placed.Attributes["status"] = "linked"
	placed.Attributes["service_identity"] = map[string]any{"row": "SI-5"}
	d := &helpData{cfgText: []byte("version: 1\n"), calls: []contract.Node{post, get, placed}, routes: placementRoutes(), identity: placementModel(),
		envFiles: map[string][]helpkind.EnvEntry{"orders/.env.example": helpkind.ParseEnv("EVENTS_API=http://localhost:4005\n"),
			"query/.env.example": helpkind.ParseEnv("EVENTS_API=/api\n")}}
	list := d.envBaseQuestions()
	if len(list) != 1 || list[0].Key != expr {
		t.Fatalf("HR-40: questions %+v", list)
	}
	q := list[0]
	// HR-42 too: the path value /api places no server-side call.
	if len(q.Presets) != 1 || q.Presets[0].Value != "http://localhost:4005" || q.Presets[0].Gain == nil || *q.Presets[0].Gain != 2 {
		t.Fatalf("HR-41: presets %+v", q.Presets)
	}
	out := previewResponse{Summary: map[string]int{}, Value: "http://localhost:4005", Source: "preset"}
	if err := d.previewEnvBase(&out, &q, &q.Presets[0], ""); err != nil {
		t.Fatal(err)
	}
	if out.Summary["links_added"] != 2 || out.Items.Total != 2 {
		t.Fatalf("HR-45: preview %+v", out.Summary)
	}
	targets := map[string]string{}
	for _, it := range out.Items.Items {
		if it.After == nil || it.After.Target == nil {
			t.Fatalf("an item without a target: %+v", it)
		}
		targets[it.Record] = *it.After.Target
		if len(it.After.Assumes) == 0 || it.After.Assumes[0] != outbound.AssumeDeclaredValue {
			t.Errorf("%s: assumes %v", it.Record, it.After.Assumes)
		}
	}
	// POST /events is served by both services: the call is linked to the
	// one listening on port 4005 only.
	if !strings.Contains(targets["c1"], "bus/main.py#POST") || !strings.Contains(targets["c2"], "bus/main.py#GET") {
		t.Errorf("targets %v", targets)
	}
	// A value whose port no program uses changes nothing.
	b := config.EnvBase{Expression: expr, Environments: []config.EnvValue{{Name: "development", Value: "http://localhost:4999"}}, Use: "development"}
	if counts, _ := d.linkChanges(nil, []config.EnvBase{b}, ""); counts["links_added"] != 0 {
		t.Errorf("an unused port links %v", counts)
	}
}

// TestQuestionsPresetsThatPlace: row HR-42. A Kubernetes Service whose
// workload runs an image no source builds is not offered; one whose image
// the repository builds is, with the links its preview adds as its gain.
func TestQuestionsPresetsThatPlace(t *testing.T) {
	call := serverCall("c1", "orders/index.js", "GET", "process.env.EVENTS_API")
	call.Attributes["paths"] = []any{map[string]any{"status": "unplaced", "template": "/events"}}
	nodes := []contract.Node{
		{Kind: identity.KindKubernetesService, File: "k8s/bus.yaml", Attributes: map[string]any{"name": "bus", "namespace": nil, "selector": map[string]any{"app": "bus"}, "selector_given": true, "ports": []any{map[string]any{"port": "4005"}}}},
		{Kind: identity.KindKubernetesWorkload, File: "k8s/bus.yaml", Attributes: map[string]any{"workload_kind": "Deployment", "name": "bus", "pod_labels": map[string]any{"app": "bus"},
			"containers": []any{map[string]any{"name": "bus", "image": "shop/bus:1", "image_name": "shop/bus", "image_tag": "1"}}}},
		{Kind: identity.KindKubernetesService, File: "k8s/ext.yaml", Attributes: map[string]any{"name": "ext", "namespace": nil, "selector": map[string]any{"app": "ext"}, "selector_given": true, "ports": []any{map[string]any{"port": "80"}}}},
		{Kind: identity.KindKubernetesWorkload, File: "k8s/ext.yaml", Attributes: map[string]any{"workload_kind": "Deployment", "name": "ext", "pod_labels": map[string]any{"app": "ext"},
			"containers": []any{map[string]any{"name": "ext", "image": "vendor/ext:2", "image_name": "vendor/ext", "image_tag": "2"}}}},
		{Kind: identity.KindImageBuild, File: "build.sh", Attributes: map[string]any{"repository": "docker.io/shop/bus", "tag": "1", "folder": "bus", "source": "build_script", "line": 3}},
	}
	services := []serviceChoice{
		{value: "kubernetes:default/bus", label: "Our service bus", evidence: helpkind.Evidence{File: "k8s/bus.yaml"}},
		{value: "kubernetes:default/ext", label: "Our service ext", evidence: helpkind.Evidence{File: "k8s/ext.yaml"}},
	}
	call.Attributes["unplaced_reason"] = "host_not_a_service"
	list, _ := unplacedQuestionsChoices([]contract.Node{call}, placementRoutes(), config.Config{}, nil, services, identity.NewModel(nodes))
	if len(list) != 1 {
		t.Fatalf("%+v", list)
	}
	var ids []string
	for _, p := range list[0].Presets {
		ids = append(ids, p.ID)
		if p.ID == "service:kubernetes:default/bus" && (p.Gain == nil || *p.Gain != 1) {
			t.Errorf("bus gain %v", p.Gain)
		}
	}
	if strings.Join(ids, ",") != "service:kubernetes:default/bus,external" {
		t.Errorf("presets %v", ids)
	}
}

// TestQuestionsDeclaredNotPlaced: rows HR-43 and HR-46. A declaration the
// index read that placed nothing is listed "declared but not placed" with
// the reason in words; removing it changes nothing.
func TestQuestionsDeclaredNotPlaced(t *testing.T) {
	expr := "process.env.EVENTS_API"
	call := serverCall("c1", "orders/index.js", "POST", expr)
	call.Attributes["unplaced_reason"] = outbound.ReasonLocalPortNotUnique
	call.Attributes["declared_env_base"] = map[string]any{"expression": expr, "environment": "development", "value": "http://localhost:4999"}
	cfgText := "version: 1\nclients:\n  env_bases:\n    - expression: " + expr + "\n      environments:\n        development: http://localhost:4999\n      use: development\n"
	cfg, err := config.Parse(config.File, []byte(cfgText))
	if err != nil {
		t.Fatal(err)
	}
	d := &helpData{cfgText: []byte(cfgText), cfg: cfg, calls: []contract.Node{call}, routes: placementRoutes(), identity: placementModel()}
	list := d.envBaseQuestions()
	if len(list) != 1 || list[0].Declared == nil || list[0].Declared.Used || list[0].Declared.Reason == nil ||
		!strings.HasPrefix(*list[0].Declared.Reason, "declared but not placed: no single service of the project is known to listen on that port") {
		t.Fatalf("HR-43: %+v", list)
	}
	out := previewResponse{Summary: map[string]int{}, Items: listOf[previewItem](nil, 50)}
	if err := d.previewRemove(Options{}, &out, &list[0]); err != nil || out.Text == nil || out.Note == nil || !strings.Contains(*out.Note, "changes nothing") || out.Items.Total != 0 {
		t.Fatalf("HR-46: %+v %v", out, err)
	}
	// A path value: the host rule.
	path := call
	path.Attributes = map[string]any{}
	for k, v := range call.Attributes {
		path.Attributes[k] = v
	}
	path.Attributes["declared_env_base"] = map[string]any{"expression": expr, "environment": "development", "value": "/api"}
	b := config.EnvBase{Expression: expr, Environments: []config.EnvValue{{Name: "development", Value: "/api"}}, Use: "development"}
	if reason, placed := declaredValueState(b, []contract.Node{path}); placed || !strings.Contains(reason, "never by a path alone") {
		t.Errorf("path value: %q %v", reason, placed)
	}
	// An outbound declaration whose calls the index read and left unplaced.
	svc := serverCall("c2", "orders/index.js", "POST", expr)
	svc.Attributes["unplaced_reason"] = outbound.ReasonServiceFolderUnknown
	svc.Attributes["declared_base"] = "EVENTS_API"
	cfg2 := config.Config{Clients: config.Clients{ServiceBases: []config.ServiceBase{{Base: "EVENTS_API", Service: "kubernetes:default/bus"}}}}
	uq, groups := unplacedQuestionsChoices([]contract.Node{svc}, placementRoutes(), cfg2, nil, nil, placementModel())
	if len(uq) != 1 || uq[0].Declared == nil || uq[0].Declared.Used || uq[0].Declared.Reason == nil || !strings.Contains(*uq[0].Declared.Reason, "declared but not placed: the service's code folder is not known") {
		t.Fatalf("HR-43 outbound: %+v", uq)
	}
	d2 := &helpData{cfgText: []byte("version: 1\nclients:\n  service_bases:\n    - base: EVENTS_API\n      service: kubernetes:default/bus\n"), calls: []contract.Node{svc}, unplaced: groups}
	rm := previewResponse{Summary: map[string]int{}, Items: listOf[previewItem](nil, 50)}
	if err := d2.previewRemove(Options{}, &rm, &uq[0]); err != nil || rm.Note == nil || rm.Summary["calls_relabelled"] != 0 {
		t.Errorf("HR-46 outbound: %+v %v", rm, err)
	}
	// A declaration whose calls the repository's own files place.
	placedCall := serverCall("c3", "orders/index.js", "POST", expr)
	placedCall.Attributes["status"] = "linked"
	cfg3 := config.Config{Clients: config.Clients{ExternalBases: []string{"EVENTS_API"}}}
	answered, _ := unplacedQuestionsChoices([]contract.Node{placedCall}, placementRoutes(), cfg3, nil, nil, placementModel())
	if len(answered) != 1 || answered[0].Declared == nil || answered[0].Declared.Reason == nil || !strings.Contains(*answered[0].Declared.Reason, "placed by the repository's deployment files") {
		t.Errorf("placed by the repository: %+v", answered)
	}
}

// TestQuestionsMergedAfterAnswer: row HR-44. After an outbound answer the
// base keeps one question carrying it; answering a value instead removes
// the outbound declaration in the same edit; removing removes it.
func TestQuestionsMergedAfterAnswer(t *testing.T) {
	expr := "process.env.EVENTS_API"
	call := serverCall("c1", "orders/index.js", "POST", expr)
	call.Attributes["unplaced_reason"] = outbound.ReasonServiceFolderUnknown
	call.Attributes["declared_base"] = "EVENTS_API"
	cfgText := "version: 1\nclients:\n  service_bases:\n    - base: EVENTS_API\n      service: kubernetes:default/bus\n"
	cfg, err := config.Parse(config.File, []byte(cfgText))
	if err != nil {
		t.Fatal(err)
	}
	d := &helpData{cfgText: []byte(cfgText), cfg: cfg, calls: []contract.Node{call}, routes: placementRoutes(), identity: placementModel(),
		envFiles: map[string][]helpkind.EnvEntry{".env.example": helpkind.ParseEnv("EVENTS_API=http://localhost:4005\n")}}
	unplaced, groups := unplacedQuestionsChoices(d.calls, d.routes, d.cfg, nil, nil, d.identity)
	d.unplaced = groups
	list := d.mergeBaseQuestions(d.envBaseQuestions(), unplaced)
	if len(list) != 1 || list[0].Kind != helpkind.EnvBase || list[0].Declared == nil || list[0].Declared.Value != "kubernetes:default/bus" {
		t.Fatalf("one question after the answer: %+v", list)
	}
	q := list[0]
	var preset *helpkind.Preset
	for i := range q.Presets {
		if q.Presets[i].Source == "env_file" {
			preset = &q.Presets[i]
		}
	}
	if preset == nil {
		t.Fatalf("no value preset: %+v", q.Presets)
	}
	// Change to the value: the service declaration leaves in the same edit.
	restore := d.cfgText
	d.cfgText, err = removeOutbound(d.cfgText, "EVENTS_API", "kubernetes:default/bus")
	if err != nil {
		t.Fatal(err)
	}
	out := previewResponse{Summary: map[string]int{}, Value: preset.Value, Source: "preset"}
	if err := d.previewEnvBase(&out, &q, preset, ""); err != nil || out.Text == nil || strings.Contains(*out.Text, "service_bases") || !strings.Contains(*out.Text, "env_bases") {
		t.Fatalf("change answer %+v %v", out, err)
	}
	d.cfgText = restore
	rm := previewResponse{Summary: map[string]int{}, Items: listOf[previewItem](nil, 50)}
	if err := d.previewRemove(Options{}, &rm, &q); err != nil || rm.Text == nil || strings.Contains(*rm.Text, "service_bases") {
		t.Errorf("remove %+v %v", rm, err)
	}
}
