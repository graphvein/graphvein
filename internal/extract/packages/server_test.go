package packages

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// TestServersIn covers every form of a server a file creates, and texts that
// only name one.
func TestServersIn(t *testing.T) {
	for _, c := range []struct {
		file, source string
		want         int
	}{
		{"a.js", "const app = express();\napp.listen(process.env.PORT);\n", 1},
		{"a.js", "// app.listen(3)\nconst app = express();\n", 0},
		{"a.js", "const s = 'app.listen(3)'; express()\n", 0},
		{"a.js", "history.listen(cb);\n", 0},
		{"a.ts", "const app = await NestFactory.create(M);\nawait app.listen(3000);\n", 1},
		{"a.ts", "Bun.serve({ fetch });\n", 1},
		{"a.ts", "import { serve } from '@hono/node-server';\nserve({ fetch: app.fetch });\n", 1},
		{"a.ts", "import * as grpc from '@grpc/grpc-js';\nconst s = new grpc.Server();\ns.addService(d, h);\n", 1},
		{"a.mjs", "const probe = net.createServer();\nprobe.listen(p);\n", 0},
		{"A.java", "@GrpcService\npublic class A {}\n", 1}, {"A.java", "@Service\npublic class A extends AdGrpc.AdImplBase {\n", 1}, {"A.kt", "class A : AdGrpcKt.AdCoroutineImplBase() {\n", 1},
		{"a.py", "app = FastAPI()\n", 1}, {"a.py", "# app = FastAPI()\n", 0}, {"a.py", "if __name__ == '__main__':\n    uvicorn.run(app)\n", 1},
		{"a.py", "    server = grpc.server(futures.ThreadPoolExecutor())\n", 1},
		{"a.go", "func main() { s := grpc.NewServer()\npb.RegisterAdServer(s, x) }\n", 1}, {"a.go", "s := grpc.NewServer()\n", 0}, {"a.go", "\tlog.Fatal(http.ListenAndServe(port, m))\n", 1},
		{"A.java", "server = ServerBuilder.forPort(port).addService(new Ad()).build();\n", 1}, {"A.kt", "val s = NettyServerBuilder\n    .forAddress(a).addService(Ad())\n", 1},
		{"a.rs", "axum::serve(l, app).await?;\n", 1}, {"a.rs", "use tonic::transport::Server;\nServer::builder()\n  .add_service(x)\n", 1}, {"a.rs", "use tonic::transport::Channel;\n", 0},
	} {
		if got := serversIn(c.file, []byte(c.source)); len(got) != c.want {
			t.Errorf("%s %q: %v, want %d", c.file, c.source, got, c.want)
		}
	}
}

// TestScriptNames follows the scripts a start command names.
func TestScriptNames(t *testing.T) {
	got := scriptNames(map[string]any{"start": "npm run build && npm run server", "build": "tsc", "server": "node a.js", "lint": "eslint", "dev": "run-p watch:*", "watch:a": "tsc -w", "test": "npm run lint"})
	if want := "[build dev server start watch:a]"; len(got) != 5 || want != "["+join(got)+"]" {
		t.Errorf("scripts %v, want %s", got, want)
	}
}

func join(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += " "
		}
		out += s
	}
	return out
}

// TestServerFormTexts: the texts a form is looked up by first are in everything
// its expression matches.
func TestServerFormTexts(t *testing.T) {
	seen := map[int]bool{}
	check := func(name string, source []byte) {
		for i, f := range serverForms {
			if strings.Contains(f.ext, " "+path.Ext(name)+" ") && f.re.Match(source) {
				seen[i] = true
				if !hasAny(source, f.has) {
					t.Errorf("%s: %s matches without one of %q", name, f.re, f.has)
				}
			}
		}
	}
	for _, s := range [][2]string{
		{"a.js", "app.listen(80)"}, {"a.ts", "Bun.serve({})"}, {"a.ts", "Deno.serve(h)"}, {"a.ts", "serve(app)"}, {"a.ts", "const s = new grpc.Server()"},
		{"a.py", "app = FastAPI()"}, {"a.py", "x = Quart(__name__)"}, {"a.py", "x = Flask(__name__)"}, {"a.py", "x = Starlette()"}, {"a.py", "x = Litestar()"}, {"a.py", "x = Sanic()"},
		{"a.py", "uvicorn.run(app)"}, {"a.py", "web.run_app(app)"}, {"a.py", "hypercorn.run(x)"}, {"a.py", "  app.run()"}, {"a.py", "s.serve_forever()"}, {"a.py", "s = grpc.aio.server()"}, {"a.py", "s = grpc.server(p)"},
		{"a.go", "http.ListenAndServeTLS(a)"}, {"a.go", "r.Run()"}, {"a.go", "e.Start(x)"}, {"a.go", "a.Listen(x)"}, {"a.go", "s := grpc.NewServer()"}, {"a.go", "pb.RegisterFooServer(s, f)"},
		{"a.java", "Server s = ServerBuilder\n  .forPort(1)"}, {"a.kt", "NettyServerBuilder.forAddress(x)"}, {"a.java", "@GrpcService"}, {"a.java", "class A extends FooGrpc.FooImplBase {"}, {"a.kt", "embeddedServer(Netty)"}, {"a.java", "HttpServer.create(x)"}, {"a.java", "Javalin.create()"},
		{"a.rs", "axum::serve(l, app)"}, {"a.rs", "HttpServer::new(|| x)"}, {"a.rs", "warp::serve(r)"}, {"a.rs", "rocket::build()"}, {"a.rs", "Server::bind(a)"}, {"a.rs", "Server::new(a)"}, {"a.rs", "Server::builder()"},
	} {
		check(s[0], []byte(s[1]))
	}
	if len(seen) != len(serverForms) {
		t.Errorf("%d of %d forms have an example", len(seen), len(serverForms))
	}
	root := "../../../testdata"
	if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		source, err := os.ReadFile(p)
		check(p, source)
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
