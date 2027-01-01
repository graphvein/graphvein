// Package outbound holds the claim contract of server-side outgoing HTTP
// calls (Python, Go and Rust clients) and of service identity: which
// project service a call's base names (ADR 0107,
// docs/contract/claims/outbound-http.md).
//
// The package has the code tables only. No extractor or linker reads them
// yet: the recognition, the identity pass and the project rows are added
// by later changes, each of which must keep these tables and the claim
// document 1:1 (TestOutboundContract). A form no row lists goes to the
// single default row OB-U, which claims nothing.
package outbound

import "github.com/graphvein/graphvein/internal/extract/entry"

// Row is one row of a claim table of the outbound contract. Forms are the
// modelled values the row covers, written "group:value"; every value of
// the model is the form of exactly one row of the whole contract.
type Row struct {
	ID string
	// Version is VersionFirst for a row of the first version and
	// VersionLater for a row the contract fixes now but a later change
	// implements.
	Version string
	Forms   []string
}

// Row versions.
const (
	VersionFirst = "v1"
	VersionLater = "later"
)

// URL argument forms (rows OB-A1..OB-A7): how the URL argument of a
// request is written, whatever the language.
const (
	URLLiteralAbsolute       = "literal_absolute"
	URLRelativeOnBase        = "relative_on_base"
	URLTemplateLiteralOrigin = "template_literal_origin"
	URLTemplateEnvBase       = "template_env_base"
	URLComposedAuthority     = "composed_authority"
	URLNotResolved           = "not_resolved"
	URLTemplateOtherBase     = "template_other_base"
	URLJoin                  = "urljoin"
	URLBranches              = "branches"
)

// URLForms lists every URL argument form, in row order.
var URLForms = []string{URLLiteralAbsolute, URLRelativeOnBase, URLTemplateLiteralOrigin, URLTemplateEnvBase, URLComposedAuthority, URLNotResolved, URLTemplateOtherBase, URLJoin, URLBranches}

// URLRows is the OB-A table: what a URL argument means.
var URLRows = []Row{
	{"OB-A1", VersionFirst, []string{"url:" + URLLiteralAbsolute}},
	{"OB-A2", VersionFirst, []string{"url:" + URLRelativeOnBase}},
	{"OB-A3", VersionFirst, []string{"url:" + URLTemplateLiteralOrigin}},
	{"OB-A4", VersionFirst, []string{"url:" + URLTemplateEnvBase}},
	{"OB-A5", VersionFirst, []string{"url:" + URLComposedAuthority}},
	{"OB-A6", VersionFirst, []string{"url:" + URLNotResolved}},
	{"OB-A7", VersionFirst, []string{"url:" + URLTemplateOtherBase}},
	{"OB-A8", VersionFirst, []string{"url:" + URLJoin}},
	{RowBranches, VersionFirst, []string{"url:" + URLBranches}},
	{"OB-A10", VersionFirst, []string{"path:" + PathDotsResolved, "path:" + PathDotsSent, "path:" + PathDoubleSlash}},
	{"OB-A11", VersionFirst, baseJoinForms()},
}

// baseJoinForms are the forms of row OB-A11: text side by side, then the
// base_join values.
func baseJoinForms() []string {
	forms := []string{"base_join:text"}
	for _, j := range BaseJoins {
		forms = append(forms, "base_join:"+j)
	}
	return forms
}

// RowBranches is the row of a URL whose name is bound in the arms of one
// if chain or literal match (developer decision 2026-12-13): every arm's
// value is an alternative, linked under AssumeBranch at its evidence
// band ("may call: one of N").
const RowBranches = "OB-A9"

// AssumeBranch is the assumption of a link from one arm's value.
const AssumeBranch = "SI-V19"

// BranchBand is the confidence and band of AssumeBranch links, by the
// evidence band rule from their entry of the inferred table.
func BranchBand() (float64, string, bool) {
	for _, e := range Inferred {
		if e.Row == RowBranches && e.Set == AssumeBranch {
			return entry.InferredFamily{Family: e.Row, Set: e.Set, Adjudicated: e.Adjudicated, Wrong: e.Wrong}.Band()
		}
	}
	return 0, "", false
}

// Environment read forms (rows OB-E1..OB-E5).
const (
	EnvPythonSubscript   = "os.environ[]"
	EnvPythonGet         = "os.environ.get"
	EnvPythonGetenv      = "os.getenv"
	EnvPythonOr          = "or"
	EnvPythonConditional = "conditional"
	EnvGoGetenv          = "os.Getenv"
	EnvGoLookupEnv       = "os.LookupEnv"
	EnvRustVar           = "std::env::var"
	EnvRustMacro         = "env!"
	EnvTSProcessEnv      = "process.env"
	EnvTSProcessEnvOr    = "process.env||"
)

// EnvForms lists every environment read form, in row order.
var EnvForms = []string{EnvPythonSubscript, EnvPythonGet, EnvPythonGetenv, EnvPythonOr, EnvPythonConditional, EnvGoGetenv, EnvGoLookupEnv, EnvRustVar, EnvRustMacro, EnvTSProcessEnv, EnvTSProcessEnvOr}

// EnvRows is the OB-E table: environment reads that give a base.
var EnvRows = []Row{
	{"OB-E1", VersionFirst, []string{"env:" + EnvPythonSubscript, "env:" + EnvPythonGet, "env:" + EnvPythonGetenv}},
	{"OB-E2", VersionFirst, []string{"env:" + EnvPythonOr, "env:" + EnvPythonConditional}},
	{"OB-E3", VersionFirst, []string{"env:" + EnvGoGetenv, "env:" + EnvGoLookupEnv}},
	{"OB-E4", VersionFirst, []string{"env:" + EnvRustVar, "env:" + EnvRustMacro}},
	{"OB-E5", VersionFirst, []string{"env:" + EnvTSProcessEnv, "env:" + EnvTSProcessEnvOr}},
}

// Client libraries of the server-side calls (the client_call attribute
// library): Python's, then Go's, then Rust's.
const (
	LibraryRequests = "requests"
	LibraryHTTPX    = "httpx"
	LibraryAiohttp  = "aiohttp"
	LibraryUrllib   = "urllib"
	LibraryNetHTTP  = "net/http"
	LibraryHTTPUtil = "net/http/httputil"
	LibraryReqwest  = "reqwest"
	LibraryUreq     = "ureq"
	LibraryHyper    = "hyper"
)

// Libraries lists the new library values, in row order.
var Libraries = []string{LibraryRequests, LibraryHTTPX, LibraryAiohttp, LibraryUrllib, LibraryNetHTTP, LibraryHTTPUtil, LibraryReqwest, LibraryUreq, LibraryHyper}

// Python call heads (rows OB-PY1..OB-PY7). A verb head stands for every
// verb of PythonVerbs.
const (
	CallRequestsVerb    = "requests.<verb>"
	CallRequestsRequest = "requests.request"
	CallRequestsSession = "requests.Session"
	CallHTTPXVerb       = "httpx.<verb>"
	CallHTTPXRequest    = "httpx.request"
	CallHTTPXStream     = "httpx.stream"
	CallHTTPXClient     = "httpx.Client"
	CallHTTPXAsync      = "httpx.AsyncClient"
	CallAiohttpSession  = "aiohttp.ClientSession"
	CallUrlopen         = "urllib.request.urlopen"
	CallUrllibRequest   = "urllib.request.Request"
	CallWrapper         = "wrapper"
	CallUnreadLibrary   = "unread_library"
)

// PythonCalls lists every Python call head, in row order.
var PythonCalls = []string{CallRequestsVerb, CallRequestsRequest, CallRequestsSession, CallHTTPXVerb, CallHTTPXRequest, CallHTTPXStream, CallHTTPXClient, CallHTTPXAsync, CallAiohttpSession, CallUrlopen, CallUrllibRequest, CallWrapper, CallUnreadLibrary}

// PythonVerbs are the verb functions and client methods the verb heads
// stand for (requests and httpx spell them alike).
var PythonVerbs = []string{"get", "post", "put", "patch", "delete", "head", "options"}

// URL joins of a client base with a request URL (rows OB-PY4, OB-PY5),
// of url.JoinPath (OB-GO4) and of a reverse proxy's target with the
// incoming path (OB-GO6).
const (
	JoinHTTPX    = "httpx"
	JoinAiohttp  = "aiohttp"
	JoinNetURL   = "net/url"
	JoinHTTPUtil = "httputil"
)

// JoinPyURL is urllib.parse.urljoin (row OB-A8) and JoinAxios axios's
// baseURL, as path entries name them (row OB-A11).
const (
	JoinPyURL = "urllib.parse.urljoin"
	JoinAxios = "axios.baseURL"
)

// JoinURL is the url crate's Url::join (row OB-RS6).
const JoinURL = "url"

// Joins lists every modelled join, in row order.
var Joins = []string{JoinHTTPX, JoinAiohttp, JoinNetURL, JoinHTTPUtil, JoinURL}

// PythonRows is the OB-PY table: Python requests, httpx, aiohttp and
// urllib. OB-PY8 is reserved for the later in-process test client family.
var PythonRows = []Row{
	{"OB-PY1", VersionFirst, []string{"library:" + LibraryRequests, "call:" + CallRequestsVerb, "call:" + CallRequestsRequest}},
	{"OB-PY2", VersionFirst, []string{"call:" + CallRequestsSession}},
	{"OB-PY3", VersionFirst, []string{"library:" + LibraryHTTPX, "call:" + CallHTTPXVerb, "call:" + CallHTTPXRequest, "call:" + CallHTTPXStream}},
	{"OB-PY4", VersionFirst, []string{"call:" + CallHTTPXClient, "call:" + CallHTTPXAsync, "join:" + JoinHTTPX}},
	{"OB-PY5", VersionFirst, []string{"library:" + LibraryAiohttp, "call:" + CallAiohttpSession, "join:" + JoinAiohttp}},
	{"OB-PY6", VersionFirst, []string{"library:" + LibraryUrllib, "call:" + CallUrlopen, "call:" + CallUrllibRequest}},
	{"OB-PY7", VersionFirst, []string{"call:" + CallWrapper}},
	{"OB-PY9", VersionFirst, []string{"call:" + CallUnreadLibrary}},
}

// Go call heads (rows OB-GO1..OB-GO6). A verb head stands for every
// verb of GoVerbs.
const (
	CallHTTPVerb          = "http.<verb>"
	CallHTTPNewRequest    = "http.NewRequest"
	CallHTTPNewRequestCtx = "http.NewRequestWithContext"
	CallClientDo          = "Client.Do"
	CallClientVerb        = "Client.<verb>"
	CallGoWrapper         = "go_wrapper"
	CallSingleHostProxy   = "httputil.NewSingleHostReverseProxy"
	FormatSprintf         = "fmt.Sprintf"
	FormatGoAppend        = "+="
	FormatURLString       = "url.URL.String"
	TypeHTTPClient        = "http.Client"
)

// GoCalls lists every Go call head, in row order.
var GoCalls = []string{CallHTTPVerb, CallHTTPNewRequest, CallHTTPNewRequestCtx, CallClientDo, CallClientVerb, CallGoWrapper, CallSingleHostProxy}

// GoVerbs are the net/http functions and *http.Client methods the verb
// heads stand for.
var GoVerbs = []string{"Get", "Head", "Post", "PostForm"}

// Formats lists the modelled string formatting calls (rows OB-GO4,
// OB-RS5).
var Formats = []string{FormatSprintf, FormatGoAppend, FormatURLString, FormatRustFormat, FormatRustConcat}

// Types lists the receiver types a row proves (rows OB-GO3, OB-RS2,
// OB-RS3).
var Types = []string{TypeHTTPClient, TypeReqwestClient, TypeReqwestBlocking, TypeUreqAgent}

// GoRows is the OB-GO table: Go net/http, the wrapper methods of a
// module client (OB-GO5, T126) and the single-host reverse proxy of
// net/http/httputil.
var GoRows = []Row{
	{"OB-GO1", VersionFirst, []string{"library:" + LibraryNetHTTP, "call:" + CallHTTPVerb}},
	{"OB-GO2", VersionFirst, []string{"call:" + CallHTTPNewRequest, "call:" + CallHTTPNewRequestCtx, "call:" + CallClientDo}},
	{"OB-GO3", VersionFirst, []string{"call:" + CallClientVerb, "type:" + TypeHTTPClient}},
	{"OB-GO4", VersionFirst, []string{"format:" + FormatSprintf, "format:" + FormatGoAppend, "format:" + FormatURLString, "join:" + JoinNetURL}},
	{"OB-GO5", VersionFirst, []string{"call:" + CallGoWrapper}},
	{"OB-GO6", VersionFirst, []string{"library:" + LibraryHTTPUtil, "call:" + CallSingleHostProxy, "join:" + JoinHTTPUtil}},
}

// Rust call heads (rows OB-RS1..OB-RS7). A verb head stands for every
// verb of RustVerbs.
const (
	CallReqwestGet         = "reqwest::get"
	CallReqwestBlockingGet = "reqwest::blocking::get"
	CallReqwestVerb        = "reqwest::Client.<verb>"
	CallReqwestRequest     = "reqwest::Client.request"
	CallUreqVerb           = "ureq::<verb>"
	CallUreqRequest        = "ureq::request"
	CallUreqAgentVerb      = "ureq::Agent.<verb>"
	CallUreqAgentRequest   = "ureq::Agent.request"
	CallHyperBuilder       = "hyper::Request::builder"
	CallRustWrapper        = "rust_wrapper"
	FormatRustFormat       = "format!"
	FormatRustConcat       = "concat!"
	TypeReqwestClient      = "reqwest::Client"
	TypeReqwestBlocking    = "reqwest::blocking::Client"
	TypeUreqAgent          = "ureq::Agent"
)

// RustCalls lists every Rust call head, in row order.
var RustCalls = []string{CallReqwestGet, CallReqwestBlockingGet, CallReqwestVerb, CallReqwestRequest, CallUreqVerb, CallUreqRequest, CallUreqAgentVerb, CallUreqAgentRequest, CallHyperBuilder, CallRustWrapper}

// RustVerbs are the reqwest client methods and ureq functions and agent
// methods the verb heads stand for.
var RustVerbs = []string{"get", "post", "put", "patch", "delete", "head"}

// RustRows is the OB-RS table: Rust reqwest, ureq and hyper requests, the
// bounded URL forms and the url crate's join. OB-RS7 (wrappers: a crate's
// own client struct, reqwest-middleware) is later.
var RustRows = []Row{
	{"OB-RS1", VersionFirst, []string{"library:" + LibraryReqwest, "call:" + CallReqwestGet, "call:" + CallReqwestBlockingGet}},
	{"OB-RS2", VersionFirst, []string{"call:" + CallReqwestVerb, "call:" + CallReqwestRequest, "type:" + TypeReqwestClient, "type:" + TypeReqwestBlocking}},
	{"OB-RS3", VersionFirst, []string{"library:" + LibraryUreq, "call:" + CallUreqVerb, "call:" + CallUreqRequest, "call:" + CallUreqAgentVerb, "call:" + CallUreqAgentRequest, "type:" + TypeUreqAgent}},
	{"OB-RS4", VersionFirst, []string{"library:" + LibraryHyper, "call:" + CallHyperBuilder}},
	{"OB-RS5", VersionFirst, []string{"format:" + FormatRustFormat, "format:" + FormatRustConcat}},
	{"OB-RS6", VersionFirst, []string{"join:" + JoinURL}},
	{"OB-RS7", VersionLater, []string{"call:" + CallRustWrapper}},
}

// TypeScript and JavaScript Node.js client libraries (rows OB-TS1 to
// OB-TS4, the client_call attribute library).
const (
	LibraryGot       = "got"
	LibraryKy        = "ky"
	LibraryUndici    = "undici"
	LibraryNodeFetch = "node-fetch"
	LibraryRequest   = "request"
	// LibraryEffect is Effect's HTTP client, which runs in browsers too.
	LibraryEffect = "effect"
)

// TSLibraries lists the Node.js library values, in row order.
var TSLibraries = []string{LibraryGot, LibraryKy, LibraryUndici, LibraryNodeFetch, LibraryRequest, LibraryEffect}

// TypeScript call heads (rows OB-TS1 to OB-TS4 and OB-TS6). A verb head stands for
// every verb of TSVerbs.
const (
	CallGot             = "got"
	CallGotVerb         = "got.<verb>"
	CallGotExtend       = "got.extend"
	CallKy              = "ky"
	CallKyVerb          = "ky.<verb>"
	CallKyCreate        = "ky.create"
	CallUndiciRequest   = "undici.request"
	CallUndiciFetch     = "undici.fetch"
	CallNodeFetch       = "node-fetch"
	CallRequest         = "request"
	CallRequestVerb     = "request.<verb>"
	CallRequestDefaults = "request.defaults"
	CallEffectRequest   = "HttpClientRequest.<verb>"
	CallEffectClient    = "HttpClient.<verb>"
)

// TSCalls lists every TypeScript call head, in row order.
var TSCalls = []string{CallGot, CallGotVerb, CallGotExtend, CallKy, CallKyVerb, CallKyCreate, CallUndiciRequest, CallUndiciFetch, CallNodeFetch, CallRequest, CallRequestVerb, CallRequestDefaults, CallEffectRequest, CallEffectClient}

// TSVerbs are the got and ky methods the verb heads stand for.
var TSVerbs = []string{"get", "post", "put", "patch", "delete", "head"}

// Joins of a Node.js client's base option with a request URL (rows
// OB-TS1, OB-TS2), checked against the real packages (the TS-O truth
// tables).
const (
	JoinGot       = "got.prefixUrl"
	JoinKyPrefix  = "ky.prefix"
	JoinKyBaseURL = "ky.baseUrl"
	JoinRequest   = "request.baseUrl"
	JoinEffect    = "HttpClientRequest.prependUrl"
)

// TSJoins lists the Node.js joins, in row order.
var TSJoins = []string{JoinGot, JoinKyPrefix, JoinKyBaseURL, JoinRequest, JoinEffect}

// Server-side evidence of a TypeScript or JavaScript call (row OB-TS5,
// the client_call attribute server_side): why the call runs in a Node.js
// process, not in a browser.
const (
	SideNodeLibrary = "node_library"
	SideRouteFile   = "route_file"
	SideUseServer   = "use_server"
	SideImportGraph = "import_graph"
)

// TSSides lists the server-side evidence forms, in row order.
var TSSides = []string{SideNodeLibrary, SideRouteFile, SideUseServer, SideImportGraph}

// TSRows is the OB-TS table: the Node.js client libraries and which
// TypeScript calls are server-side. A server-side call is placed by the
// identity layer and linked by the shared endpoint linker, as a Python or
// Go call; any other TypeScript call keeps today's rows.
var TSRows = []Row{
	{"OB-TS1", VersionFirst, []string{"library:" + LibraryGot, "call:" + CallGot, "call:" + CallGotVerb, "call:" + CallGotExtend, "join:" + JoinGot}},
	{"OB-TS2", VersionFirst, []string{"library:" + LibraryKy, "call:" + CallKy, "call:" + CallKyVerb, "call:" + CallKyCreate, "join:" + JoinKyPrefix, "join:" + JoinKyBaseURL}},
	{"OB-TS3", VersionFirst, []string{"library:" + LibraryUndici, "call:" + CallUndiciRequest, "call:" + CallUndiciFetch}},
	{"OB-TS4", VersionFirst, []string{"library:" + LibraryNodeFetch, "call:" + CallNodeFetch}},
	{"OB-TS5", VersionFirst, []string{"side:" + SideNodeLibrary, "side:" + SideRouteFile, "side:" + SideUseServer, "side:" + SideImportGraph}},
	{"OB-TS6", VersionFirst, []string{"library:" + LibraryRequest, "call:" + CallRequest, "call:" + CallRequestVerb, "call:" + CallRequestDefaults, "join:" + JoinRequest}},
	{"OB-TS7", VersionFirst, []string{"library:" + LibraryEffect, "call:" + CallEffectRequest, "call:" + CallEffectClient, "join:" + JoinEffect}},
}

// UnreadLibraries are the Python HTTP client modules whose calls row
// OB-PY9 records as unplaced (`library_not_read`), so the Help kind can
// ask about them (developer decision 2026-12-13): their URLs and bases are
// not read.
var UnreadLibraries = []string{"urllib3", "httplib2", "tornado.httpclient", "treq", "grequests", "niquests", "http.client"}

// RowUnknown is the single default row of the OB tables: a form no row
// lists claims nothing (the call is counted as an unresolved external call,
// as before this contract).
const RowUnknown = "OB-U"

// DefaultRows is the default table (one row, no forms).
var DefaultRows = []Row{{RowUnknown, VersionFirst, nil}}

// Service identity outcomes: which evidence placed a call's base on one
// endpoint (a project service, or a service behind a gateway) or on an
// external system.
const (
	IdentityComposeHost        = "compose_host"
	IdentityComposeEnvironment = "compose_environment"
	IdentityComposeDotenv      = "compose_dotenv"
	IdentityEnvFile            = "env_file"
	IdentityEnvLocal           = "env_local"
	IdentityDockerfileEnv      = "dockerfile_env"
	IdentityEnvExample         = "env_example"
	IdentityEnvDefault         = "env_default"
	IdentityKubernetes         = "kubernetes"
	IdentityKubernetesHost     = "kubernetes_host"
	IdentityHelm               = "helm"
	IdentityDeclared           = "declared"
	// IdentityDeclaredExternal and IdentityDeclaredExample are the
	// answers of the clients.external_bases and clients.example_bases
	// declarations (rows SI-D, SI-D2): the call goes to an external
	// service, or is an example of the repository's own server, because
	// the user said so.
	IdentityDeclaredExternal = "declared_external"
	IdentityDeclaredExample  = "declared_example"
	// IdentityDeclaredService is the answer of clients.service_bases (row
	// SI-D3): the base is one of the project's own services because the
	// user said so.
	IdentityDeclaredService = "declared_service"
	// IdentityDeclaredValue is the answer of a clients.env_bases value
	// with a host (row SI-D4): the base holds that origin because the user
	// said so, and the origin's host and port are placed as a literal one.
	IdentityDeclaredValue = "declared_value"
	// IdentityDeclaredAddress is a host and port the user listed as an
	// address of a service (services.folders addresses, row SI-D5).
	IdentityDeclaredAddress = "declared_address"
	// IdentityPageGateway is a browser page's request to the gateway
	// service the page is loaded from (row SI-P1).
	IdentityPageGateway      = "page_gateway"
	IdentityDocumentation    = "documentation"
	IdentityLocalSelf        = "local_self"
	IdentityLocalListener    = "local_listener"
	IdentityExternalLiteral  = "external_literal"
	IdentityExternalResolved = "external_resolved"
)

// Identities lists every identity outcome, in row order.
var Identities = []string{IdentityDeclaredExternal, IdentityDeclaredExample, IdentityDeclaredService, IdentityDeclaredValue, IdentityDeclaredAddress, IdentityPageGateway, IdentityComposeHost, IdentityComposeEnvironment, IdentityComposeDotenv, IdentityEnvFile, IdentityEnvLocal, IdentityDockerfileEnv, IdentityEnvExample, IdentityEnvDefault, IdentityKubernetes, IdentityKubernetesHost, IdentityHelm, IdentityDeclared, IdentityDocumentation, IdentityLocalSelf, IdentityLocalListener, IdentityExternalLiteral, IdentityExternalResolved}

// Gateways whose routing an audited row reads (rows SI-G1..SI-G3).
const (
	GatewayNginx   = "nginx"
	GatewayTraefik = "traefik"
	GatewayEnvoy   = "envoy"
	GatewayIngress = "ingress"
)

// Gateways lists every read gateway, in row order.
var Gateways = []string{GatewayNginx, GatewayTraefik, GatewayEnvoy, GatewayIngress}

// Reasons of an unplaced call (call status CallStatusUnplaced, project
// outcome StatusUnplaced): the base is not resolved. A reason never
// carries a value: it names the base expression, the variable or the file.
const (
	ReasonGatewayNotRead        = "gateway_not_read"
	ReasonIdentityAmbiguous     = "identity_ambiguous"
	ReasonHostNotAService       = "host_not_a_service"
	ReasonServiceFolderUnknown  = "service_folder_unknown"
	ReasonLoopbackHost          = "loopback_host"
	ReasonLocalhostInContainer  = "localhost_in_container"
	ReasonLocalPortNotUnique    = "local_port_not_unique"
	ReasonPlaceholderHost       = "placeholder_host"
	ReasonURLFromParameter      = "url_from_parameter"
	ReasonLibraryNotRead        = "library_not_read"
	ReasonCallerNotInOneService = "caller_not_in_one_service"
	ReasonEnvValueNotFound      = "env_value_not_found"
	ReasonDotenvKeyUndefined    = "dotenv_key_undefined"
	ReasonEnvExampleOnly        = "env_example_only"
	ReasonHelmNotEvaluable      = "helm_not_evaluable"
	ReasonPortMismatch          = "port_mismatch"
	ReasonValueWithheld         = "value_withheld"
	ReasonBaseNotRead           = "base_not_read"
	ReasonRequestPassedToHelper = "request_passed_to_helper"
	ReasonClientNotRead         = "client_not_read"
	ReasonRelativeURL           = "relative_url_without_base"
	// ReasonDeclaredMember is an alternative declared by you a call to
	// another project member (row SI-D3): unplaced in its repository, the
	// project pass links it to that member's routes.
	ReasonDeclaredMember = "declared_member"
	// ReasonPageServerNotRead and ReasonPageRequestsChanged leave a
	// page's request unplaced (row SI-P1): the server the page is loaded
	// from is not proven, or the page's code can change its requests.
	ReasonPageServerNotRead   = "page_server_not_read"
	ReasonPageRequestsChanged = "page_requests_changed"
)

// Reasons lists every unplaced reason, in row order.
var Reasons = []string{ReasonGatewayNotRead, ReasonPageServerNotRead, ReasonPageRequestsChanged, ReasonIdentityAmbiguous, ReasonHostNotAService, ReasonServiceFolderUnknown, ReasonLoopbackHost, ReasonLocalhostInContainer, ReasonLocalPortNotUnique, ReasonPlaceholderHost, ReasonURLFromParameter, ReasonLibraryNotRead, ReasonCallerNotInOneService, ReasonEnvValueNotFound, ReasonDotenvKeyUndefined, ReasonEnvExampleOnly, ReasonHelmNotEvaluable, ReasonPortMismatch, ReasonValueWithheld, ReasonBaseNotRead, ReasonRequestPassedToHelper, ReasonClientNotRead, ReasonRelativeURL, ReasonPathDoubleSlash, ReasonPathDotSegment, ReasonDeclaredMember}

// IdentityRow is one row of the SI table. The rows are tried in table
// order and the first that applies decides; SI-6 is the table's default.
type IdentityRow struct {
	Row
	// Assumes are the assumption IDs every inferred link under this row
	// names; Conditional are those it names only when their condition holds
	// (SI-V2: the service declares no container port). A gateway hop and a
	// resolved external host also name the sets of the row that identified
	// the host.
	Assumes     []string
	Conditional []string
	// Fact marks the row whose claim is a fact (a literal public host).
	Fact bool
}

// Row IDs of the SI table.
const (
	RowDeclaredExternal = "SI-D"
	RowDeclaredExample  = "SI-D2"
	RowDeclaredService  = "SI-D3"
	RowDeclaredValue    = "SI-D4"
	RowDeclaredAddress  = "SI-D5"
	RowGatewayNginx     = "SI-G1"
	RowGatewayTraefik   = "SI-G2"
	RowGatewayEnvoy     = "SI-G3"
	RowGatewayIngress   = "SI-G5"
	RowGatewayNotRead   = "SI-G4"
	RowPageGateway      = "SI-P1"
	RowComposeHost      = "SI-1"
	RowComposeEnv       = "SI-2"
	RowComposeDotenv    = "SI-8"
	RowEnvFile          = "SI-9"
	RowEnvLocal         = "SI-10"
	RowDockerfileEnv    = "SI-13"
	RowEnvExample       = "SI-12"
	RowEnvDefault       = "SI-3"
	RowKubernetes       = "SI-5"
	RowKubernetesHost   = "SI-16"
	RowHelm             = "SI-11"
	RowDeclared         = "SI-4"
	RowDocumentation    = "SI-7"
	RowLocalSelf        = "SI-14"
	RowLocalListener    = "SI-15"
	RowExternalLiteral  = "SI-E1"
	RowExternalResolved = "SI-E2"
	RowNotPlaced        = "SI-6"
)

// IdentityRows is the SI table: where a server-side call's base resolves.
// A call is never linked by path alone: with an identity it is matched
// only against the routes of the endpoint its row names; without one it
// is unplaced, and a path that matches exactly one route of the project
// is only a suggested target (the Help kind), never a link.
var IdentityRows = []IdentityRow{
	{Row: Row{RowDeclaredExternal, VersionFirst, []string{"identity:" + IdentityDeclaredExternal}}},
	{Row: Row{RowDeclaredExample, VersionFirst, []string{"identity:" + IdentityDeclaredExample}}},
	{Row: Row{RowDeclaredService, VersionFirst, []string{"identity:" + IdentityDeclaredService, "reason:" + ReasonDeclaredMember}}, Conditional: []string{AssumeDeclaredFolder}},
	{Row: Row{RowDeclaredValue, VersionFirst, []string{"identity:" + IdentityDeclaredValue}}},
	{Row: Row{RowDeclaredAddress, VersionFirst, []string{"identity:" + IdentityDeclaredAddress}}, Assumes: []string{AssumeDeclaredAddress},
		Conditional: []string{"SI-V3", "SI-V4", "SI-V5", "SI-V8", "SI-V10", "SI-V11", "SI-V13", "SI-V14", "SI-V15", "SI-V16", "SI-V19"}},
	{Row: Row{RowGatewayNginx, VersionFirst, []string{"gateway:" + GatewayNginx}}, Assumes: []string{"SI-V9"}, Conditional: []string{"SI-V20", "SI-V22", "SI-V19"}},
	{Row: Row{RowGatewayTraefik, VersionFirst, []string{"gateway:" + GatewayTraefik}}, Assumes: []string{"SI-V9"}, Conditional: []string{"SI-V20", "SI-V19"}},
	{Row: Row{RowGatewayEnvoy, VersionFirst, []string{"gateway:" + GatewayEnvoy}}, Assumes: []string{"SI-V9"}, Conditional: []string{"SI-V20", "SI-V19"}},
	{Row: Row{RowGatewayIngress, VersionFirst, []string{"gateway:" + GatewayIngress}}, Assumes: []string{"SI-V9"}, Conditional: []string{"SI-V19"}},
	{Row: Row{RowGatewayNotRead, VersionFirst, []string{"reason:" + ReasonGatewayNotRead}}},
	{Row: Row{RowPageGateway, VersionFirst, []string{"identity:" + IdentityPageGateway, "reason:" + ReasonPageServerNotRead, "reason:" + ReasonPageRequestsChanged}}, Assumes: []string{"SI-V21"}},
	{Row: Row{RowComposeHost, VersionFirst, []string{"identity:" + IdentityComposeHost}}, Assumes: []string{"SI-V1"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowComposeEnv, VersionFirst, []string{"identity:" + IdentityComposeEnvironment}}, Assumes: []string{"SI-V1", "SI-V4"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowComposeDotenv, VersionFirst, []string{"identity:" + IdentityComposeDotenv}}, Assumes: []string{"SI-V1", "SI-V4", "SI-V8"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V19"}},
	{Row: Row{RowEnvFile, VersionFirst, []string{"identity:" + IdentityEnvFile}}, Assumes: []string{"SI-V1", "SI-V11"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowEnvLocal, VersionFirst, []string{"identity:" + IdentityEnvLocal}}, Assumes: []string{"SI-V1", "SI-V10"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowDockerfileEnv, VersionFirst, []string{"identity:" + IdentityDockerfileEnv}}, Assumes: []string{"SI-V1", "SI-V14"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowEnvExample, VersionFirst, []string{"identity:" + IdentityEnvExample}}, Assumes: []string{"SI-V1", "SI-V13"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowEnvDefault, VersionFirst, []string{"identity:" + IdentityEnvDefault}}, Assumes: []string{"SI-V1", "SI-V3"}, Conditional: []string{"SI-V2", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowKubernetes, VersionFirst, []string{"identity:" + IdentityKubernetes}}, Assumes: []string{"SI-V5", "SI-V17"}, Conditional: []string{"SI-V15", "SI-V16", "SI-V7", "SI-V8", "SI-V19"}},
	{Row: Row{RowKubernetesHost, VersionFirst, []string{"identity:" + IdentityKubernetesHost}}, Assumes: []string{"SI-V17"}, Conditional: []string{"SI-V15", "SI-V7", "SI-V8", "SI-V3", "SI-V4", "SI-V10", "SI-V11", "SI-V13", "SI-V14", "SI-V19"}},
	{Row: Row{RowHelm, VersionFirst, []string{"identity:" + IdentityHelm, "reason:" + ReasonHelmNotEvaluable}}, Assumes: []string{"SI-V5", "EA-7"}},
	{Row: Row{RowDeclared, VersionFirst, []string{"identity:" + IdentityDeclared}}},
	{Row: Row{RowDocumentation, VersionFirst, []string{"identity:" + IdentityDocumentation}}},
	{Row: Row{RowLocalSelf, VersionFirst, []string{"identity:" + IdentityLocalSelf}}, Assumes: []string{"SI-V1", "SI-V18"}, Conditional: []string{"SI-V3", "SI-V7", "SI-V8", "SI-V10", "SI-V11", "SI-V19"}},
	{Row: Row{RowLocalListener, VersionFirst, []string{"identity:" + IdentityLocalListener}}, Assumes: []string{"SI-V18"}, Conditional: []string{"SI-V3", "SI-V4", "SI-V8", "SI-V10", "SI-V11", "SI-V13", "SI-V14", "SI-V19"}},
	{Row: Row{RowExternalLiteral, VersionFirst, []string{"identity:" + IdentityExternalLiteral}}, Conditional: []string{"SI-V19"}, Fact: true},
	{Row: Row{RowExternalResolved, VersionFirst, []string{"identity:" + IdentityExternalResolved}}, Assumes: []string{"SI-V12"}, Conditional: []string{"SI-V8", "SI-V10", "SI-V11", "SI-V13", "SI-V19"}},
	{Row: Row{RowNotPlaced, VersionFirst, []string{
		"reason:" + ReasonIdentityAmbiguous, "reason:" + ReasonHostNotAService, "reason:" + ReasonServiceFolderUnknown, "reason:" + ReasonLoopbackHost, "reason:" + ReasonLocalhostInContainer, "reason:" + ReasonLocalPortNotUnique, "reason:" + ReasonPlaceholderHost,
		"reason:" + ReasonURLFromParameter, "reason:" + ReasonLibraryNotRead,
		"reason:" + ReasonCallerNotInOneService, "reason:" + ReasonEnvValueNotFound, "reason:" + ReasonDotenvKeyUndefined,
		"reason:" + ReasonEnvExampleOnly, "reason:" + ReasonPortMismatch, "reason:" + ReasonValueWithheld, "reason:" + ReasonBaseNotRead,
		"reason:" + ReasonRequestPassedToHelper, "reason:" + ReasonClientNotRead, "reason:" + ReasonRelativeURL, "reason:" + ReasonPathDoubleSlash, "reason:" + ReasonPathDotSegment,
	}}},
}

// Evidence is one row of the inferred tier table of the identity rows:
// for one SI row (the family) and one assumption set, how many of its
// links were adjudicated against real code and how many were wrong while
// the assumption held. The confidence and the evidence band of a link are
// not constants of this contract: they follow from these counts by the
// evidence band rule of the entry points (entry.InferredFamily.Band with
// Family the SI row and Set the assumption: 30 or more adjudicated
// "checked", the Wilson lower bound capped at 0.9; 5 to 29 "limited",
// capped at 0.6; fewer "unchecked", 0.3), and a link takes the lowest
// confidence and the weakest band of the sets it names. A row and set with
// no entry gives no link; a wrong adjudication withholds the set.
type Evidence struct {
	Row         string
	Set         string
	Adjudicated int
	Wrong       int
}

// Inferred is the inferred tier table of the identity rows. A set starts
// unchecked; the counts change only with an adjudication of real links
// (Adjudications).
var Inferred = inferredTable()

// Adjudications are the outside adjudications of real links, by row and
// set: T123 batch SI5-1 (codesandtags/poc-blog at bbb8f83a), 9 SI-5 links
// each naming SI-V5, SI-V15 and SI-V17, all 9 right; T138 batch 01
// (Digi9ReachInfoSystems/TOPRISEBACKEND1 at 9aefeaaa, tranvandan0905/photo_race
// at b7e11ede), all 58 links right, counted as the 9 addresses they rest on:
// links by one address are one observation.
var Adjudications = []Evidence{
	{Row: "SI-5", Set: "SI-V5", Adjudicated: 9},
	{Row: "SI-5", Set: "SI-V15", Adjudicated: 9},
	{Row: "SI-5", Set: "SI-V17", Adjudicated: 9},
	{Row: RowDeclaredAddress, Set: AssumeDeclaredAddress, Adjudicated: 9},
}

// inferredTable lists one entry per inferred row and set, in row order,
// with the counts of Adjudications (zero for a set none names).
func inferredTable() []Evidence {
	counts := map[[2]string]Evidence{}
	for _, a := range Adjudications {
		counts[[2]string{a.Row, a.Set}] = a
	}
	var out []Evidence
	for _, r := range IdentityRows {
		sets := append(append([]string{}, r.Assumes...), r.Conditional...)
		if r.Fact {
			// A fact row names a set only under a condition (a branch of
			// the caller's code, SI-V19): its link is then inferred.
			sets = r.Conditional
		}
		for _, set := range sets {
			a := counts[[2]string{r.ID, set}]
			out = append(out, Evidence{Row: r.ID, Set: set, Adjudicated: a.Adjudicated, Wrong: a.Wrong})
		}
	}
	return append(out, Evidence{Row: RowBranches, Set: AssumeBranch})
}

// CallStatusUnplaced is the client_call status of a server-side call whose
// base is not resolved (beside dynamic, where the path is not known), and
// of any call whose paths are all sent with `//` or a dot segment as
// written (row OB-A10).
const CallStatusUnplaced = "unplaced"

// CallStatusExternal is the client_call status of a call whose base is an
// external system (rows SI-E1, SI-E2): it is linked to the external system
// record, never to a route.
const CallStatusExternal = "external"

// External system records (rows SI-E1, SI-E2).
const (
	// KindExternalSystem is the node kind of an external system: one node
	// per public host a repository's calls target (level 1, an
	// architecture box).
	KindExternalSystem = "external_system"
	// EdgeCallsExternal is the edge kind from a call to its external
	// system: a fact for SI-E1, inferred for SI-E2.
	EdgeCallsExternal = "calls_external"
)

// Project link outcome statuses of this contract. They claim nothing.
const (
	StatusUnplaced = "unplaced"
	StatusExternal = "external"
)

// ProjectRow is one of the rows this contract adds to the project link
// claim table (docs/extract/project-links.md). Status and Kind have the
// meaning of projectlink.Row.
type ProjectRow struct {
	ID      string
	Version string
	Status  string
	Kind    string
	// After is the existing project link row this row follows in that
	// table's order (the first row that applies decides).
	After string
}

// Row IDs this contract adds to the project link table.
const (
	RowProjectExternal = "PL-R16"
	RowProjectGateway  = "PL-R15"
	RowProjectUnplaced = "PL-R14"
	RowProjectIdentity = "PL-L8"
)

// ProjectRows are the project link rows of this contract, in the order
// they take in the project link table. The project link pass assigns
// PL-R14 to PL-R16; PL-L8 is applied inside the repository by the
// language passes (a placed call's endpoint is a service folder of its
// own repository) and across members by the project pass, from the
// project's deployment files (docs/extract/project-links.md).
var ProjectRows = []ProjectRow{
	{ID: RowProjectExternal, Version: VersionFirst, Status: StatusExternal, After: "PL-R3"},
	{ID: RowProjectGateway, Version: VersionFirst, Status: StatusUnplaced, After: RowProjectExternal},
	{ID: RowProjectUnplaced, Version: VersionFirst, Status: StatusUnplaced, After: RowProjectGateway},
	{ID: RowProjectIdentity, Version: VersionFirst, Status: "linked", Kind: "calls_route", After: "PL-R11"},
}

// Attributes are the client_call attributes this contract adds (additive
// under contract v1; open attribute maps).
var Attributes = []string{"language", "base_env", "base_env_default", "authority", "authority_host", "authority_host_env", "authority_port", "service_identity", "unplaced_reason", "external_host", "suggested_target", "branch", "helper", "client_expression", "gateway_route", "declared_base", "declared_env_base", "declared_service", "declared_request_helper", "server_side", "segment_starts", "base_join"}

// Authority values of the attribute authority (rows OB-A1, OB-A3, OB-A5).
const (
	AuthorityLiteral  = "literal"
	AuthorityComposed = "composed"
)
