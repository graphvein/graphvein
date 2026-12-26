# angularjs-http

An AngularJS 1.x page served by an nginx container whose entrypoint script
renders the configuration, in front of two Express services (ADR 0113, rows
AJ of `docs/extract/angularjs-http.md`, NG-S and EP of
`docs/extract/service-identity.md`). The files whose names start with `_`
are renamed by the test, which also changes single files to reach the
refusals. Nothing here is run.
