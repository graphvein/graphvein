# go-ignored-file fixture

Row OB-GO4 of `docs/contract/claims/outbound-http.md`: `shop` and `kiosk` send
the same request through a package variable. `shop/local.go` is ignored by Git
and sets the variable to another host, so the address of `shop` is not known;
the one of `kiosk` is.

`_gitignore` becomes `.gitignore` in the test's copy.
