package testcode

import (
	"bytes"
	"path"
	"regexp"
)

// What a file does, by its text. Every form that may be a route, a server or a
// command counts: a stub server shown as production costs less than an open route
// that is not listed.

type work struct {
	// does matches code that does such work, runner code that uses the test
	// runner itself.
	does, runner *regexp.Regexp
}

var (
	scriptWork = work{
		does: regexp.MustCompile("(?m)" +
			// Packages that serve requests.
			"(?:from\\s*|require\\(\\s*|import\\s*)[\"'](?:express|express-promise-router|fastify|koa|koa-router|@koa/router|hono(?:/[\\w-]+)?|h3|polka|restify|@hapi/hapi|@nestjs/(?:common|core)|elysia|itty-router|@trpc/server/adapters/[\\w/-]+|graphql-yoga|@apollo/server(?:/[\\w/-]+)?|apollo-server[\\w-]*|firebase-functions(?:/[\\w/-]+)?|@feathersjs/[\\w-]+|find-my-way|micro)[\"']" +
			// A route on an object of any name: usersRouter.get("/users", list).
			"|\\.\\s*(?:get|post|put|patch|delete|options|head|all|use|on)\\(\\s*\\[?\\s*[\"'`]/[^\"'`\\n]*[\"'`]\\s*[,\\]]" +
			"|\\.\\s*(?:get|post|put|patch|delete|options|head|all|use)\\([^()\\n]*,\\s*(?:async\\s*)?(?:function\\s*\\w*\\s*)?\\(\\s*\\{?\\s*(?:_?req|request|ctx|c|context|event)\\b" +
			"|\\.\\s*route\\(\\s*(?:[\"'`]/|\\{)" +
			"|^\\s*@(?:Controller|Get|Post|Put|Patch|Delete|All|Resolver|MessagePattern|WebSocketGateway)\\(" +
			"|\\bexport\\s+(?:async\\s+function|function|const)\\s+(?:GET|POST|PUT|PATCH|DELETE)\\b" +
			"|\\bexport\\s+default\\s+(?:async\\s+)?(?:function\\s*\\w*\\s*)?\\(\\s*_?req" +
			"|^\\s*[\"']use server[\"']" +
			"|\\b(?:createTRPCRouter|initTRPC)\\b|\\b\\w*[pP]rocedure\\s*\\.\\s*(?:query|mutation|subscription|input|use)\\(" +
			"|\\b(?:HttpRouter|HttpLayerRouter|HttpApi\\w*|HttpServer|RpcServer|RpcGroup)\\s*\\.|\\bRpc\\.make\\(" +
			"|\\bipcMain\\s*\\.\\s*(?:handle|on)\\(|\\.(?:registerTool|tool)\\(\\s*[\"'`]" +
			// Servers.
			"|\\bcreate(?:Secure)?Server\\(|\\.listen\\(|\\b(?:Bun|Deno)\\s*\\.\\s*serve\\(|\\bnew\\s+(?:WebSocketServer|\\w+\\.Server)\\(" +
			// Commands.
			"|\\A#!|\\bprocess\\.argv\\b|(?:from\\s*|require\\(\\s*)[\"'](?:commander|yargs|cac|oclif|@oclif/core|citty|clipanion|meow)[\"']"),
	}
	goWork = work{
		does: regexp.MustCompile(`(?m)\.Handle(?:Func)?\(|\bListenAndServe|\bhttp\.Serve\(|\.(?:GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS|Any|Match)\(\s*"|\.(?:Get|Post|Put|Patch|Delete|Head|Options|Method|MethodFunc|Route|Mount|Group)\(\s*"[^"]*",|\bos\.Args\b|\bflag\.Parse\(|&?cobra\.Command\{|^package main\b`),
		// testing.Benchmark and testing.Testing also stand in programs.
		runner: regexp.MustCompile(`\*?\btesting\.(?:TB|T|M|F)\b`),
	}
	rustWork = work{
		does:   regexp.MustCompile(`(?m)\bRouter::new\(|\.route\(\s*"|\.nest\(\s*"|\baxum::serve\(|\bHttpServer::new\(|\bwarp::(?:path|serve)|\bTcpListener::bind\(|#\[(?:\w+::)*(?:get|post|put|patch|delete|head|options|route)\(|#\[(?:tauri::)?command\b|\bServer::(?:bind|builder)\(|\benv::args\(|\bclap::|derive\([^)]*\bParser\b|^\s*(?:pub\s+)?(?:async\s+)?fn\s+main\(`),
		runner: regexp.MustCompile(`#\[(?:\w+::)*(?:test|rstest|test_case)\b`),
	}
)

// typeImport matches an import of types, which says nothing of what a file does.
var typeImport = regexp.MustCompile(`(?m)^\s*import\s+type\s[^;"']*?from\s*["'][^"'\n]+["']`)

func holdsWork(p string, source []byte) bool {
	switch {
	case scriptCode.MatchString(p):
		source = typeImport.ReplaceAll(source, nil)
		return !callsRunner(source) && scriptWork.does.Match(source)
	case path.Ext(p) == ".go":
		return !(bytes.Contains(source, []byte("testing.")) && goWork.runner.Match(source)) && goWork.does.Match(source)
	case path.Ext(p) == ".rs":
		return !rustWork.runner.Match(source) && rustWork.does.Match(source)
	}
	return false
}
