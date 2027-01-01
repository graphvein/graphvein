# tryit-listeners fixture

Row TI-62 of `docs/contract/claims/try-it.md`: the ports the services of a
repository listen on come first among the suggested addresses, and a
framework's default port only where no such port is known.

- `api`: `uvicorn.run` over several lines with a named port.
- `web`: an Express app with a named port that `PORT` replaces, and a page
  server whose port is not the API's.
- `shop`: a Dockerfile command; its port is the container's.
- `jobs`: an Express app whose port is not read, so the default stays.
- `pay`: `ListenAndServeTLS`, so the address starts with https.
- `web/listen.test.js` is a test and suggests nothing.

No ignore files or renamed ignored paths are needed.
