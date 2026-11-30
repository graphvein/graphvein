import uvicorn

from starts_pkg.factory import make_s7

# Launches (T092 Revision 3). The path oracle replaces uvicorn.run with a
# call of uvicorn's Config(...).load(): no server starts.
uvicorn.run("starts_pkg.factory:create_app", factory=True, port=8000)
uvicorn.run(make_s7(), port=8000)
uvicorn.run("starts_pkg.factory:no_flag_app", port=8000)
uvicorn.run("starts_pkg.factory:needs_argument", factory=True, port=8000)
uvicorn.run("starts_pkg.factory:generator_app", factory=True, port=8000)
uvicorn.run("starts_pkg.missing:create_app", factory=True, port=8000)
uvicorn.run("starts_pkg.factory:create_app.attribute", factory=True, port=8000)
options = {"port": 8000}
uvicorn.run("starts_pkg.factory:create_app", factory=True, **options)
