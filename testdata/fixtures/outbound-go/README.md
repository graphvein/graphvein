# outbound-go fixture (ADR 0107)

Go outbound HTTP calls, one per row of the Go table of the outbound HTTP
claim contract (`docs/contract/claims/outbound-http.md`, section "Go
clients (OB-GO)"). The golden is `../outbound-go.golden.json`
(`TestOutboundGoGoldenAndReplay` in `internal/index`); the oracles in
`internal/extract/outboundgo` type-check this module with go/types.

| rows | case |
|---|---|
| OB-GO1, OB-A1, SI-E1 | `Releases`: `http.Get` of a constant built from a module package's constant |
| OB-GO1, OB-A4, OB-E3, SI-6 | `Orders`: an environment base with the `if v == "" { v = "lit" }` default |
| OB-GO2, OB-GO4, OB-A4, OB-E3 | `Ship`: `fmt.Sprintf` on an `os.LookupEnv` base with the `!ok` default, sent by a client from a module function |
| OB-GO2, OB-A3 | `Client.Inventory`: a literal host that is no public host, sent through a receiver field |
| OB-A7 | `Client.Status`: a configuration object base; `Late`: a default flow written after the call gives no environment base |
| OB-GO3, OB-GO4, SI-E1 | `Items`: `url.JoinPath` on a literal base, sent by `http.DefaultClient.Get` |
| OB-GO3, SI-6 | `Local`: `Post` on a local `&http.Client{}` to a reserved documentation host (`hooks.example.com`, RFC 2606: never public, `placeholder_host`) |
| OB-A5 | `Payment`: an authority composed from an environment host |
| OB-A6 | `Fetch` (a parameter), `Quoted` (`%q`) |
| SI-6 | `Health` (loopback), `Withheld` (credentials: no origin, no path) |
| OB-U | `Build` (a request returned, not sent), `Shadowed` (a local named `http`), a `_test.go` file |
| OB-A4, OB-GO1, branch rule | `Mirror`: a URL local stored in both arms of an `if`/`else`: two alternatives, the literal one an external system under SI-V19 (inferred), the environment one unplaced |
| OB-GO2, branch rule | `Region`: a request built in each arm of a `switch` over literal cases and sent after it: one conditional call per arm |
| OB-GO2, SI-6 | `Handoff`: a request passed to the package function `send` (`request_passed_to_helper`, `helper: send`); `Client.ThroughDoer`: sent through an interface (`client_not_read`, `client_expression: c.doer`) |
| OB-GO5, OB-A7, SI-6 | `sdk.Client`: the wrappers `do` (method parameter, a URL local whose query is stored) and `stream` (`c.base.JoinPath(path).String()` in place) and `generate` (forwards its path to `stream`); `List`, `Delete` (a `fmt.Sprintf` path), `Pull` and `Chat` are one call each at the invocation, unplaced on the base `c.base`; `Climb` (`../admin`) is dynamic; `rewrite` writes its path parameter, so it is no wrapper and `Version` gives no call; `Upload` builds its body with a package function's call (the request keeps its local) |
| OB-GO6 | `proxy.Routes`: a single-host reverse proxy under `http.StripPrefix`; a second proxy whose `Director` is replaced (OB-U) |

Planted values (`hunter2-planted`, `s3cr3t-planted`, `pa55-planted`, the
`Webhook` token) must never appear in a record: the user information of a URL
is dropped and the token segment of a webhook URL (`Webhook`, SEC-4 on a
path segment) is stored as `{redacted}`; the default of a secret-looking
variable and a default with credentials are withheld.
