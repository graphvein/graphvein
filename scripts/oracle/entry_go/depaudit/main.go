// Command depaudit builds the dependency audit of the Go entry rows (T104,
// an internal record): how a call of a function or method of an audited
// dependency may end other than by returning, which type its first result
// has, and which of its parameters may run repository code. It reads the
// standard library's API listing ($GOROOT/api/go1*.txt) and the listings of
// scripts/oracle/entry_go/apilist; it never builds or runs a library.
//
// Usage:
//
//	go run ./scripts/oracle/entry_go/depaudit stdlib -api DIR > stdlib.jsonl
//	go run ./scripts/oracle/entry_go/depaudit pflag -lists DIR > pflag.jsonl
//	go run ./scripts/oracle/entry_go/depaudit api -in API.jsonl -modcache DIR > API2.jsonl
//	go run ./scripts/oracle/entry_go/depaudit table -stdlib F -pflag F -api F > pass_go_deps.txt
//
// The classes are those of the audit: for the standard library "exits",
// "may-block" (may block indefinitely) and "returns" (normally or by a
// panic); for pflag and the three libraries the rows read "returns",
// "may-panic" (with the check that panics, a startup check the rows
// evaluate or the inferred tier takes to pass under EA-3), "may-exit" and
// "blocks". The per-symbol lists below are the hand classification; every
// entry was read in the source (pflag, the libraries) or in the package
// documentation (the standard library).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	api := fs.String("api", "", "directory of the go1*.txt API files")
	lists := fs.String("lists", "", "directory of apilist outputs, one file per release")
	in := fs.String("in", "", "library API audit (JSONL)")
	modcache := fs.String("modcache", "", "module cache holding the audited releases")
	std := fs.String("stdlib", "", "standard library audit (JSONL)")
	pf := fs.String("pflag", "", "pflag audit (JSONL)")
	if err := fs.Parse(os.Args[2:]); err != nil {
		usage()
	}
	var err error
	switch os.Args[1] {
	case "stdlib":
		err = stdlib(*api)
	case "pflag":
		err = pflagAudit(*lists)
	case "api":
		err = apiAudit(*in, *modcache)
	case "table":
		err = table(*std, *pf, *in)
	default:
		usage()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: depaudit stdlib -api DIR | pflag -lists DIR | api -in F -modcache DIR | table -stdlib F -pflag F -in F")
	os.Exit(2)
}

// row is one audited function, method or variable.
type row struct {
	ID        string `json:"id"`
	Library   string `json:"library,omitempty"`
	Package   string `json:"package"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Since     string `json:"since,omitempty"`
	Releases  string `json:"releases,omitempty"`
	Signature string `json:"signature"`
	// Result is the first result's named type as "importpath.Name"
	// (pointers dropped), empty when it has none or it is not named.
	Result string `json:"result"`
	// Params gives each parameter's kind: "v" a value that holds no
	// repository code, "i" an interface (its methods may be repository
	// code), "f" a function; a trailing "+" marks the last as variadic.
	// "x" alone: the call runs code the receiver or its flags hold (a
	// function or Value given earlier), whatever the arguments.
	Params string `json:"params"`
	Class  string `json:"class"`
	Check  string `json:"check,omitempty"`
	Reason string `json:"reason"`
	Source string `json:"source,omitempty"`
}

// ---------------------------------------------------------------- stdlib

// stdExits are the standard library calls after which the calling
// function does not go on, on every path or on some (a parse with
// ExitOnError): the grammar audit's exit rows and the flag parsers.
var stdExits = map[string]string{
	"os.Exit":            "ends the process",
	"syscall.Exit":       "ends the process",
	"syscall.Exec":       "replaces the process image",
	"runtime.Goexit":     "ends the goroutine (grammar audit GG-145)",
	"runtime.Breakpoint": "traps (SIGTRAP ends a process without a debugger)",
	"log.Fatal":          "os.Exit(1) after printing",
	"log.Fatalf":         "os.Exit(1) after printing",
	"log.Fatalln":        "os.Exit(1) after printing",
	"log.Panic":          "panics after printing (grammar audit exit row)",
	"log.Panicf":         "panics after printing (grammar audit exit row)",
	"log.Panicln":        "panics after printing (grammar audit exit row)",
	"log.Logger.Fatal":   "os.Exit(1) after printing",
	"log.Logger.Fatalf":  "os.Exit(1) after printing",
	"log.Logger.Fatalln": "os.Exit(1) after printing",
	"log.Logger.Panic":   "panics after printing (grammar audit exit row)",
	"log.Logger.Panicf":  "panics after printing (grammar audit exit row)",
	"log.Logger.Panicln": "panics after printing (grammar audit exit row)",
	"flag.Parse":         "CommandLine uses ExitOnError: -h and bad flags exit",
	"flag.FlagSet.Parse": "ExitOnError or PanicOnError sets end the program on some arguments",
	"testing.Main":       "runs tests and exits",
	"testing.M.Run":      "runs tests",
	"testing.T.FailNow":  "runtime.Goexit",
	"testing.T.Fatal":    "runtime.Goexit",
	"testing.T.Fatalf":   "runtime.Goexit",
	"testing.T.SkipNow":  "runtime.Goexit",
	"testing.T.Skip":     "runtime.Goexit",
	"testing.T.Skipf":    "runtime.Goexit",
	"testing.B.FailNow":  "runtime.Goexit",
	"testing.B.Fatal":    "runtime.Goexit",
	"testing.B.Fatalf":   "runtime.Goexit",
	"testing.B.SkipNow":  "runtime.Goexit",
	"testing.B.Skip":     "runtime.Goexit",
	"testing.B.Skipf":    "runtime.Goexit",
	"testing.F.FailNow":  "runtime.Goexit",
	"testing.F.Fatal":    "runtime.Goexit",
	"testing.F.Fatalf":   "runtime.Goexit",
	"testing.F.SkipNow":  "runtime.Goexit",
	"testing.F.Skip":     "runtime.Goexit",
	"testing.F.Skipf":    "runtime.Goexit",
	"os.Process.Kill":    "may end this process when it is the process itself",
	"os.Process.Signal":  "may end this process when it is the process itself",
	"syscall.Kill":       "may end this process (its own pid)",
	"syscall.Tgkill":     "may end this process (its own pid)",
	"plugin.Open":        "runs the plugin's package initialization (code outside the audit)",
	"net/http/cgi.Serve": "serves one request read from standard input",
}

// stdBlocks are the calls that may block indefinitely: servers, accepts,
// waits, locks, reads from standard input, pipes and connections, network
// requests without a deadline.
var stdBlocks = map[string]string{
	"net/http.ListenAndServe": "serves until the listener fails", "net/http.ListenAndServeTLS": "serves until the listener fails",
	"net/http.Serve": "serves until the listener fails", "net/http.ServeTLS": "serves until the listener fails",
	"net/http.Server.ListenAndServe": "serves until shut down", "net/http.Server.ListenAndServeTLS": "serves until shut down",
	"net/http.Server.Serve": "serves until shut down", "net/http.Server.ServeTLS": "serves until shut down",
	"net/http.Server.Shutdown": "waits for connections to go idle", "net/http.Get": "a request without a deadline",
	"net/http.Head": "a request without a deadline", "net/http.Post": "a request without a deadline", "net/http.PostForm": "a request without a deadline",
	"net/http.Client.Do": "a request without a deadline", "net/http.Client.Get": "a request without a deadline",
	"net/http.Client.Head": "a request without a deadline", "net/http.Client.Post": "a request without a deadline",
	"net/http.Client.PostForm": "a request without a deadline", "net/http.Transport.RoundTrip": "a request without a deadline",
	"net/http.ReadRequest": "reads from a reader", "net/http.ReadResponse": "reads from a reader",
	"net/http.Request.ParseForm": "reads the body", "net/http.Request.ParseMultipartForm": "reads the body",
	"net/http.Request.FormValue": "reads the body", "net/http.Request.PostFormValue": "reads the body",
	"net/http.Request.FormFile": "reads the body", "net/http.Request.MultipartReader": "reads the body",
	"net/http/fcgi.Serve": "serves until the listener fails", "net/http/httputil.ReverseProxy.ServeHTTP": "a request without a deadline",
	"net/rpc.Accept": "serves until the listener fails", "net/rpc.Server.Accept": "serves until the listener fails",
	"net/rpc.ServeConn": "serves a connection", "net/rpc.Server.ServeConn": "serves a connection",
	"net/rpc.ServeCodec": "serves a connection", "net/rpc.Server.ServeCodec": "serves a connection",
	"net/rpc.ServeRequest": "reads a request", "net/rpc.Server.ServeRequest": "reads a request", "net/rpc.Client.Call": "waits for the reply",
	"net/rpc/jsonrpc.ServeConn": "serves a connection", "net/smtp.SendMail": "network without a deadline",
	"net.TCPListener.Accept": "waits for a connection", "net.TCPListener.AcceptTCP": "waits for a connection",
	"net.UnixListener.Accept": "waits for a connection", "net.UnixListener.AcceptUnix": "waits for a connection",
	"net.TCPConn.Read": "reads a connection", "net.TCPConn.ReadFrom": "reads a connection",
	"net.UDPConn.Read": "reads a connection", "net.UDPConn.ReadFrom": "reads a connection", "net.UDPConn.ReadFromUDP": "reads a connection",
	"net.UDPConn.ReadMsgUDP": "reads a connection", "net.UDPConn.ReadFromUDPAddrPort": "reads a connection", "net.UDPConn.ReadMsgUDPAddrPort": "reads a connection",
	"net.UnixConn.Read": "reads a connection", "net.UnixConn.ReadFrom": "reads a connection", "net.UnixConn.ReadFromUnix": "reads a connection",
	"net.UnixConn.ReadMsgUnix": "reads a connection", "net.IPConn.Read": "reads a connection", "net.IPConn.ReadFrom": "reads a connection",
	"net.IPConn.ReadFromIP": "reads a connection", "net.IPConn.ReadMsgIP": "reads a connection",
	"net/textproto.Reader.ReadLine": "reads a reader", "net/textproto.Reader.ReadLineBytes": "reads a reader",
	"net/textproto.Reader.ReadContinuedLine": "reads a reader", "net/textproto.Reader.ReadContinuedLineBytes": "reads a reader",
	"net/textproto.Reader.ReadCodeLine": "reads a reader", "net/textproto.Reader.ReadResponse": "reads a reader",
	"net/textproto.Reader.ReadDotBytes": "reads a reader", "net/textproto.Reader.ReadDotLines": "reads a reader",
	"net/textproto.Reader.ReadMIMEHeader": "reads a reader", "net/textproto.Conn.ReadResponse": "reads a connection",
	"io.ReadAll": "reads a reader to its end", "io.ReadFull": "reads a reader", "io.ReadAtLeast": "reads a reader",
	"io.Copy": "reads a reader to its end", "io.CopyN": "reads a reader", "io.CopyBuffer": "reads a reader to its end",
	"io.PipeReader.Read": "waits for a writer", "io.PipeWriter.Write": "waits for a reader", "io/ioutil.ReadAll": "reads a reader to its end",
	"bufio.Reader.Read": "reads a reader", "bufio.Reader.ReadByte": "reads a reader", "bufio.Reader.ReadBytes": "reads a reader",
	"bufio.Reader.ReadLine": "reads a reader", "bufio.Reader.ReadRune": "reads a reader", "bufio.Reader.ReadSlice": "reads a reader",
	"bufio.Reader.ReadString": "reads a reader", "bufio.Reader.Peek": "reads a reader", "bufio.Reader.Discard": "reads a reader",
	"bufio.Reader.WriteTo": "reads a reader to its end", "bufio.Scanner.Scan": "reads a reader", "bufio.Writer.ReadFrom": "reads a reader to its end",
	"os.File.Read": "reads a file, pipe or terminal", "os.File.ReadAt": "reads a file, pipe or terminal", "os.File.ReadFrom": "reads a reader to its end",
	"os.File.WriteTo": "reads a file, pipe or terminal to its end", "os.Process.Wait": "waits for the process",
	"os/exec.Cmd.Run": "waits for the process", "os/exec.Cmd.Wait": "waits for the process",
	"os/exec.Cmd.Output": "waits for the process", "os/exec.Cmd.CombinedOutput": "waits for the process",
	"sync.WaitGroup.Wait": "waits for other goroutines", "sync.Cond.Wait": "waits for a signal", "sync.Mutex.Lock": "waits for the lock",
	"sync.RWMutex.Lock": "waits for the lock", "sync.RWMutex.RLock": "waits for the lock",
	"fmt.Scan": "reads standard input", "fmt.Scanf": "reads standard input", "fmt.Scanln": "reads standard input",
	"fmt.Fscan": "reads a reader", "fmt.Fscanf": "reads a reader", "fmt.Fscanln": "reads a reader",
	"syscall.Read": "reads a descriptor", "syscall.Pread": "reads a descriptor", "syscall.Accept": "waits for a connection",
	"syscall.Accept4": "waits for a connection", "syscall.Recvfrom": "reads a socket", "syscall.Recvmsg": "reads a socket",
	"syscall.Wait4": "waits for a process", "syscall.Select": "waits for descriptors", "syscall.EpollWait": "waits for descriptors",
	"syscall.Flock": "waits for the lock", "syscall.Pause": "waits for a signal",
	"encoding/json.Decoder.Decode": "reads a reader", "encoding/json.Decoder.Token": "reads a reader", "encoding/json.Decoder.More": "reads a reader",
	"encoding/xml.Decoder.Decode": "reads a reader", "encoding/xml.Decoder.DecodeElement": "reads a reader",
	"encoding/xml.Decoder.Token": "reads a reader", "encoding/xml.Decoder.RawToken": "reads a reader", "encoding/xml.Decoder.Skip": "reads a reader",
	"encoding/gob.Decoder.Decode": "reads a reader", "encoding/gob.Decoder.DecodeValue": "reads a reader",
	"encoding/csv.Reader.Read": "reads a reader", "encoding/csv.Reader.ReadAll": "reads a reader to its end",
	"mime/multipart.Reader.NextPart": "reads a reader", "mime/multipart.Reader.NextRawPart": "reads a reader",
	"mime/multipart.Reader.ReadForm": "reads a reader to its end", "mime/multipart.Part.Read": "reads a reader",
	"compress/gzip.Reader.Read": "reads a reader", "compress/gzip.NewReader": "reads the header from a reader",
	"compress/zlib.NewReader": "reads the header from a reader", "compress/bzip2.NewReader": "",
	"archive/tar.Reader.Next": "reads a reader", "archive/tar.Reader.Read": "reads a reader",
	"crypto/tls.Conn.Read": "reads a connection", "crypto/tls.Conn.Handshake": "waits for the peer", "crypto/tls.Conn.HandshakeContext": "waits for the peer",
	"crypto/tls.Dial":      "waits for the peer",
	"database/sql.DB.Ping": "a database round trip", "database/sql.DB.PingContext": "a database round trip",
	"database/sql.DB.Query": "a database round trip", "database/sql.DB.QueryContext": "a database round trip",
	"database/sql.DB.QueryRow": "a database round trip", "database/sql.DB.QueryRowContext": "a database round trip",
	"database/sql.DB.Exec": "a database round trip", "database/sql.DB.ExecContext": "a database round trip",
	"database/sql.DB.Begin": "a database round trip", "database/sql.DB.BeginTx": "a database round trip",
	"database/sql.DB.Prepare": "a database round trip", "database/sql.DB.PrepareContext": "a database round trip",
	"database/sql.DB.Conn": "waits for a connection", "database/sql.Tx.Commit": "a database round trip", "database/sql.Tx.Rollback": "a database round trip",
	"database/sql.Tx.Exec": "a database round trip", "database/sql.Tx.ExecContext": "a database round trip",
	"database/sql.Tx.Query": "a database round trip", "database/sql.Tx.QueryContext": "a database round trip",
	"database/sql.Tx.QueryRow": "a database round trip", "database/sql.Tx.QueryRowContext": "a database round trip",
	"database/sql.Tx.Prepare": "a database round trip", "database/sql.Tx.PrepareContext": "a database round trip",
	"database/sql.Stmt.Exec": "a database round trip", "database/sql.Stmt.ExecContext": "a database round trip",
	"database/sql.Stmt.Query": "a database round trip", "database/sql.Stmt.QueryContext": "a database round trip",
	"database/sql.Stmt.QueryRow": "a database round trip", "database/sql.Stmt.QueryRowContext": "a database round trip",
	"database/sql.Rows.Next": "a database round trip", "database/sql.Rows.NextResultSet": "a database round trip",
	"database/sql.Row.Scan": "a database round trip", "database/sql.Conn.ExecContext": "a database round trip",
	"database/sql.Conn.QueryContext": "a database round trip", "database/sql.Conn.QueryRowContext": "a database round trip",
	"database/sql.Conn.PingContext": "a database round trip", "database/sql.Conn.BeginTx": "a database round trip",
	"database/sql.Conn.PrepareContext": "a database round trip", "database/sql.Conn.Raw": "runs a function on the connection",
	"database/sql.Open": "", "net.Dial": "", "time.Sleep": "",
}

// stdCalls are calls that run code the receiver holds (given earlier), not
// visible in their arguments.
var stdCalls = map[string]string{
	"sync.Once.Do":                   "",
	"text/template.Template.Execute": "runs the template's functions", "text/template.Template.ExecuteTemplate": "runs the template's functions",
	"html/template.Template.Execute": "runs the template's functions", "html/template.Template.ExecuteTemplate": "runs the template's functions",
	"net/http.ServeMux.ServeHTTP": "runs registered handlers", "net/http.HandlerFunc.ServeHTTP": "runs the function",
	"net/http.Server.RegisterOnShutdown": "", "flag.FlagSet.Set": "runs the flag's Value", "flag.Set": "runs the flag's Value",
	"flag.FlagSet.PrintDefaults": "runs the flags' Values", "flag.PrintDefaults": "runs the flags' Values",
	"flag.FlagSet.Var": "runs the Value's String", "flag.Var": "runs the Value's String",
	"log/slog.Logger.Info": "runs the handler", "log/slog.Logger.Warn": "runs the handler", "log/slog.Logger.Error": "runs the handler",
	"log/slog.Logger.Debug": "runs the handler", "log/slog.Logger.Log": "runs the handler", "log/slog.Logger.LogAttrs": "runs the handler",
	"log/slog.Logger.InfoContext": "runs the handler", "log/slog.Logger.WarnContext": "runs the handler", "log/slog.Logger.ErrorContext": "runs the handler",
	"log/slog.Logger.DebugContext": "runs the handler", "log/slog.Info": "runs the default handler", "log/slog.Warn": "runs the default handler",
	"log/slog.Error": "runs the default handler", "log/slog.Debug": "runs the default handler", "log/slog.Log": "runs the default handler",
	"log/slog.LogAttrs": "runs the default handler", "log/slog.InfoContext": "runs the default handler", "log/slog.WarnContext": "runs the default handler",
	"log/slog.ErrorContext": "runs the default handler", "log/slog.DebugContext": "runs the default handler",
	"log.Print": "writes to the logger's writer", "log.Printf": "writes to the logger's writer", "log.Println": "writes to the logger's writer",
	"log.Output": "writes to the logger's writer", "log.Logger.Print": "writes to the logger's writer", "log.Logger.Printf": "writes to the logger's writer",
	"log.Logger.Println": "writes to the logger's writer", "log.Logger.Output": "writes to the logger's writer",
}

type stdType struct{ kind string } // "interface", "func", "struct", "other"

var stdLine = regexp.MustCompile(`^pkg ([^ ,]+)(?: \(([^)]*)\))?, (func|method|var|type) (.*)$`)

func stdlib(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "go1*.txt"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no go1*.txt in %s", dir)
	}
	except := map[string]bool{}
	if data, err := os.ReadFile(filepath.Join(dir, "except.txt")); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			except[strings.TrimSpace(l)] = true
		}
	}
	type decl struct{ pkg, kind, rest, since string }
	var decls []decl
	types := map[string]map[string]stdType{} // package -> type name -> kind
	for _, f := range files {
		since := strings.TrimSuffix(filepath.Base(f), ".txt")
		if since == "go1" {
			since = "go1.0"
		}
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		for _, l := range strings.Split(string(data), "\n") {
			l = strings.TrimSpace(l)
			if except[l] {
				continue
			}
			if i := strings.Index(l, " #"); i >= 0 {
				l = l[:i]
			}
			m := stdLine.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			// Platform-specific lines (syscall per GOOS) count once: a
			// symbol is one row whatever platforms have it.
			pkg, kind, rest := m[1], m[3], m[4]
			if strings.HasPrefix(pkg, "vendor/") || strings.Contains(pkg, "internal") {
				continue
			}
			if kind == "type" {
				name, def, _ := strings.Cut(rest, " ")
				if i := strings.Index(name, "["); i >= 0 {
					name = name[:i]
				}
				k := "other"
				switch {
				case strings.HasPrefix(def, "interface"):
					k = "interface"
				case strings.HasPrefix(def, "func"):
					k = "func"
				case strings.HasPrefix(def, "struct"):
					k = "struct"
				}
				if strings.Contains(def, ",") {
					continue // a field or method line of the type
				}
				if types[pkg] == nil {
					types[pkg] = map[string]stdType{}
				}
				if _, ok := types[pkg][name]; !ok {
					types[pkg][name] = stdType{k}
				}
				continue
			}
			decls = append(decls, decl{pkg, kind, rest, since})
		}
	}
	// Short package names to import paths, for qualified types.
	short := map[string][]string{}
	for pkg := range types {
		s := pkg[strings.LastIndex(pkg, "/")+1:]
		short[s] = append(short[s], pkg)
	}
	resolve := func(pkg, t string) (string, string) {
		// Returns the import path and name of a named type, "" when the
		// type is not named or not resolvable.
		t = strings.TrimLeft(t, "*")
		if i := strings.Index(t, "["); i > 0 {
			t = t[:i]
		}
		if q, n, ok := strings.Cut(t, "."); ok {
			var hits []string
			for _, p := range short[q] {
				if _, ok := types[p][n]; ok {
					hits = append(hits, p)
				}
			}
			if len(hits) != 1 {
				return "", ""
			}
			return hits[0], n
		}
		if _, ok := types[pkg][t]; ok {
			return pkg, t
		}
		return "", ""
	}
	paramKind := func(pkg, t string) byte {
		t = strings.TrimSpace(t)
		switch {
		case strings.HasPrefix(t, "func("), strings.Contains(t, "func("):
			return 'f'
		case strings.Contains(t, "interface{"), t == "any", t == "error", strings.Contains(t, "]any"), strings.Contains(t, "]error"):
			return 'i'
		case strings.HasPrefix(t, "$"):
			return 'i'
		}
		base := strings.TrimLeft(t, "*[]")
		for strings.HasPrefix(base, "map[") {
			// The value type of a map.
			depth := 0
			for i, c := range base {
				if c == '[' {
					depth++
				}
				if c == ']' {
					depth--
					if depth == 0 {
						base = strings.TrimLeft(base[i+1:], "*[]")
						break
					}
				}
			}
		}
		if strings.HasPrefix(base, "chan ") || strings.HasPrefix(base, "<-chan ") || strings.HasPrefix(base, "chan<- ") {
			return 'v'
		}
		p, n := resolve(pkg, base)
		if p != "" {
			switch types[p][n].kind {
			case "interface":
				return 'i'
			case "func":
				return 'f'
			}
		}
		return 'v'
	}
	var out []row
	seen := map[string]bool{}
	for _, d := range decls {
		r := row{Package: d.pkg, Since: d.since}
		var sig string
		switch d.kind {
		case "func":
			name, s := splitName(d.rest)
			r.Kind, r.Name, sig = "func", name, s
		case "method":
			// "(*T) M(...) ..." or "(T) M(...)".
			recv, s, _ := strings.Cut(strings.TrimPrefix(d.rest, "("), ") ")
			name, s2 := splitName(s)
			recv = strings.TrimPrefix(recv, "*")
			if i := strings.Index(recv, "["); i >= 0 {
				recv = recv[:i]
			}
			r.Kind, r.Name, sig = "method", recv+"."+name, s2
		case "var":
			name, t, _ := strings.Cut(d.rest, " ")
			r.Kind, r.Name, sig = "var", name, t
			if p, n := resolve(d.pkg, t); p != "" {
				r.Result = p + "." + n
			}
		}
		key := r.Package + " " + r.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		r.Signature = sig
		if r.Kind != "var" {
			params, results := splitSig(sig)
			var kinds []byte
			for _, prm := range params {
				kinds = append(kinds, paramKind(d.pkg, strings.TrimPrefix(prm, "...")))
			}
			r.Params = string(kinds)
			if len(params) > 0 && strings.HasPrefix(params[len(params)-1], "...") {
				r.Params += "+"
			}
			if len(results) > 0 {
				if p, n := resolve(d.pkg, results[0]); p != "" && !strings.HasPrefix(strings.TrimLeft(results[0], "*"), "[") {
					r.Result = p + "." + n
				}
			}
			full := r.Package + "." + r.Name
			switch {
			case stdExits[full] != "":
				r.Class, r.Reason = "exits", stdExits[full]
			case stdBlocks[full] != "":
				r.Class, r.Reason = "may-block", stdBlocks[full]
			default:
				r.Class, r.Reason = "returns", "no blocking or exit in its documented behaviour"
				if why, ok := stdBlocks[full]; ok && why == "" {
					r.Reason = "returns within a bounded time (read)"
				}
			}
			if why, ok := stdCalls[full]; ok {
				r.Params = "x"
				if why != "" {
					r.Reason += "; " + why
				}
			}
		} else {
			r.Class, r.Reason = "-", "a variable: its type types method calls on it"
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Package != out[j].Package {
			return out[i].Package < out[j].Package
		}
		return out[i].Name < out[j].Name
	})
	var missing []string
	for k := range stdExits {
		found := false
		for _, r := range out {
			found = found || r.Package+"."+r.Name == k
		}
		if !found {
			missing = append(missing, k)
		}
	}
	for k, why := range stdBlocks {
		found := false
		for _, r := range out {
			found = found || r.Package+"."+r.Name == k
		}
		if !found && why != "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("the lists name symbols the API does not have: %v", missing)
	}
	for i := range out {
		out[i].ID = fmt.Sprintf("GS-%d", i+1)
	}
	return emit(out)
}

func hasKey(m map[string]string, k string) bool {
	_, ok := m[k]
	return ok && k != "internal/testenv.SkipFlaky"
}

// splitName splits "Name(params) results" or "Name[T any](params)".
func splitName(s string) (string, string) {
	i := strings.IndexAny(s, "([")
	if i < 0 {
		return s, ""
	}
	name, rest := s[:i], s[i:]
	if strings.HasPrefix(rest, "[") {
		// Drop the type parameter list.
		depth := 0
		for j, c := range rest {
			if c == '[' {
				depth++
			}
			if c == ']' {
				depth--
				if depth == 0 {
					rest = rest[j+1:]
					break
				}
			}
		}
	}
	return name, rest
}

// splitSig splits "(a, b) (c, d)" or "(a) c" into parameter and result
// types.
func splitSig(s string) ([]string, []string) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return nil, nil
	}
	end := matching(s, 0)
	params := splitTop(s[1:end])
	rest := strings.TrimSpace(s[end+1:])
	var results []string
	if strings.HasPrefix(rest, "(") {
		results = splitTop(rest[1:matching(rest, 0)])
	} else if rest != "" {
		results = []string{rest}
	}
	return params, results
}

func matching(s string, open int) int {
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s) - 1
}

func splitTop(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if strings.TrimSpace(s[start:]) != "" {
		out = append(out, strings.TrimSpace(s[start:]))
	}
	return out
}

// ----------------------------------------------------------------- pflag

// pflagExits parse the arguments: ExitOnError exits (help, bad flags),
// PanicOnError panics on bad flags (flag.go:1319-1357@v1.1.0).
var pflagExits = map[string]bool{"Parse": true, "ParseAll": true, "FlagSet.Parse": true, "FlagSet.ParseAll": true}

// pflagCalls run the Values of the set's flags (a Value given to Var or
// Func may be repository code).
var pflagCalls = regexp.MustCompile(`^(FlagSet\.)?(Get[A-Z].*|Set|PrintDefaults|FlagUsages|FlagUsagesWrapped|Visit|VisitAll|CopyToGoFlagSet|UnquoteUsage)$`)

// pflagUnproven are definitions whose check the rows never prove: a flag
// or set added whole (its names are not literal), a text flag (a
// reflect type check, text.go:13-23@v1.1.0).
var pflagUnproven = regexp.MustCompile(`^(FlagSet\.)?(AddFlag|AddFlagSet|AddGoFlag|AddGoFlagSet|TextVar|TextVarP)$`)

func pflagAudit(dir string) error {
	files, err := filepath.Glob(filepath.Join(dir, "v*.jsonl"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no apilist outputs in %s", dir)
	}
	byName := map[string][]sym{}
	var releases []string
	for _, f := range files {
		rel := strings.TrimSuffix(filepath.Base(f), ".jsonl")
		releases = append(releases, rel)
		fh, err := os.Open(f)
		if err != nil {
			return err
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			var s sym
			if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
				return err
			}
			if s.Kind != "func" && s.Kind != "method" {
				continue
			}
			s.Release = rel
			byName[s.Name] = append(byName[s.Name], s)
		}
		fh.Close()
	}
	sort.Slice(releases, func(i, j int) bool { return semverLess(releases[i], releases[j]) })
	var out []row
	for name, list := range byName {
		sort.Slice(list, func(i, j int) bool { return semverLess(list[i].Release, list[j].Release) })
		newest := list[len(list)-1]
		r := row{Library: "pflag", Package: ".", Kind: newest.Kind, Signature: newest.Signature, Source: newest.Pos + "@" + newest.Release}
		r.Name = strings.NewReplacer("(*", "", ")", "").Replace(name)
		r.Name = strings.TrimPrefix(r.Name, "(")
		r.Releases = ranges(releases, list)
		params, results := splitSigNamed(newest.Signature)
		var kinds []byte
		nameAt, shortAt := -1, -1
		for i, prm := range params {
			n, t := prm[0], prm[1]
			k := byte('v')
			switch {
			case strings.Contains(t, "func("):
				k = 'f'
			case t == "Value" || t == "interface{}" || t == "any" || strings.HasPrefix(t, "encoding.") || t == "error":
				k = 'i'
			case t == "NormalizedName" || strings.Contains(t, "goflag."):
				k = 'i'
			}
			kinds = append(kinds, k)
			switch n {
			case "name":
				nameAt = i
			case "shorthand":
				shortAt = i
			}
		}
		r.Params = string(kinds)
		if len(params) > 0 && strings.HasPrefix(params[len(params)-1][1], "...") {
			r.Params += "+"
		}
		if len(results) > 0 {
			t := strings.TrimLeft(results[0], "*")
			if t == "FlagSet" || t == "Flag" {
				r.Result = "github.com/spf13/pflag." + t
			}
		}
		base := strings.TrimPrefix(r.Name, "FlagSet.")
		definer := nameAt >= 0 && r.Kind == "method" && strings.HasPrefix(r.Name, "FlagSet.") || nameAt >= 0 && r.Kind == "func"
		if strings.HasPrefix(base, "Get") || base == "Lookup" || base == "Set" || base == "Changed" || strings.HasPrefix(base, "Mark") ||
			base == "SetAnnotation" || base == "ShorthandLookup" || base == "NewFlagSet" || base == "PFlagFromGoFlag" || base == "UnquoteUsage" ||
			base == "Init" {
			definer = false
		}
		switch {
		case pflagExits[r.Name]:
			r.Class, r.Reason = "may-exit", "parses the arguments: ExitOnError exits on -h and on bad flags, PanicOnError panics (flag.go:1306-1358@v1.1.0)"
		case pflagUnproven.MatchString(r.Name):
			r.Class, r.Check = "may-panic", "flag-def"
			r.Reason = "adds flags whose names the rows do not read: a redefined name or shorthand panics (flag.go:943-985@v1.1.0)"
		case definer:
			r.Class = "may-panic"
			r.Check = fmt.Sprintf("flag-def:%d:%d", nameAt, shortAt)
			r.Reason = "defines a flag: a name or shorthand defined twice, or a shorthand longer than one character, panics (AddFlag, flag.go:943-985@v1.1.0)"
		case base == "ShorthandLookup":
			r.Class, r.Check = "may-panic", "shorthand-lookup:0"
			r.Reason = "panics on a name longer than one character (flag.go:432-444@v1.1.0)"
		case base == "SetNormalizeFunc":
			r.Class, r.Check = "may-panic", "flag-normalize"
			r.Reason = "renames the defined flags: two may then share a name (flag.go SetNormalizeFunc)"
		default:
			r.Class, r.Reason = "returns", "no panic, exit or blocking statement in its body or the package functions it calls (apiexit), other than internal invariants"
		}
		if pflagCalls.MatchString(r.Name) {
			r.Params = "x"
			r.Reason += "; runs the Values of the set's flags"
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	for i := range out {
		out[i].ID = fmt.Sprintf("GP-%d", i+1)
	}
	return emit(out)
}

// splitSigNamed splits an apilist signature "func(a T, b U) R" into named
// parameters and result types.
func splitSigNamed(sig string) ([][2]string, []string) {
	sig = strings.TrimPrefix(sig, "func")
	params, results := splitSig(sig)
	var out [][2]string
	var pending []string
	for _, p := range params {
		n, t, ok := strings.Cut(p, " ")
		if !ok {
			pending = append(pending, p)
			continue
		}
		for _, q := range pending {
			out = append(out, [2]string{q, t})
		}
		pending = nil
		out = append(out, [2]string{n, t})
	}
	for _, q := range pending {
		out = append(out, [2]string{"", q})
	}
	var res []string
	for _, r := range results {
		if n, t, ok := strings.Cut(r, " "); ok && !strings.ContainsAny(n, "*.[") {
			r = t
		}
		res = append(res, r)
	}
	return out, res
}

// sym is one symbol of one apilist listing.
type sym struct {
	Release, Package, Kind, Name, Signature, Pos string
}

func ranges(releases []string, list []sym) string {
	has := map[string]bool{}
	for _, s := range list {
		has[s.Release] = true
	}
	var parts []string
	start := ""
	prev := ""
	for _, r := range releases {
		if has[r] {
			if start == "" {
				start = r
			}
			prev = r
			continue
		}
		if start != "" {
			parts = append(parts, span(start, prev))
			start = ""
		}
	}
	if start != "" {
		parts = append(parts, span(start, prev))
	}
	return strings.Join(parts, ", ")
}

func span(a, b string) string {
	if a == b {
		return a
	}
	return a + ".." + b
}

func semverLess(a, b string) bool {
	pa, pb := nums(a), nums(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return a < b
}

func nums(v string) [3]int {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	for i, p := range strings.SplitN(v, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out
}

// ------------------------------------------------------- the library audit

// libEnds classifies the functions and methods of the four packages the
// rows read that may end a call other than by returning (read in the
// source at the newest audited release of each line; apiexit lists every
// panic, exit and blocking statement). Every other function and method
// returns.
var libEnds = map[string][3]string{
	// cobra
	"cobra . CheckErr":                              {"may-exit", "", "os.Exit(1) on a non-nil error (cobra.go:235-240@v1.10.2)"},
	"cobra . WriteStringAndCheck":                   {"may-exit", "", "CheckErr on a write error"},
	"cobra . Eq":                                    {"may-panic", "argument-types", "panics on argument types it does not compare (cobra.go:150@v1.10.2)"},
	"cobra . (*Command).AddCommand":                 {"may-panic", "self-add", "panics on a self-add (command.go:1345@v1.10.2) and, at v1.6.0, on an undefined group (ECB-P2)"},
	"cobra . (*Command).MarkFlagsMutuallyExclusive": {"may-panic", "flag-group", "panics when a named flag is not defined on the command or its parents (flag_groups.go:66-74@v1.10.2)"},
	"cobra . (*Command).MarkFlagsOneRequired":       {"may-panic", "flag-group", "panics when a named flag is not defined (flag_groups.go:50-58@v1.10.2)"},
	"cobra . (*Command).MarkFlagsRequiredTogether":  {"may-panic", "flag-group", "panics when a named flag is not defined (flag_groups.go:34-42@v1.10.2)"},
	"cobra . (*Command).Execute":                    {"returns", "", "the program's root event (ECB-K3): runs the command line"},
	"cobra . (*Command).ExecuteC":                   {"returns", "", "the program's root event (ECB-K3)"},
	"cobra . (*Command).ExecuteContext":             {"returns", "", "the program's root event (ECB-K3)"},
	"cobra . (*Command).ExecuteContextC":            {"returns", "", "the program's root event (ECB-K3)"},
	// go-sdk mcp
	"go-sdk mcp NewServer":                          {"may-panic", "server-options", "panics on a nil implementation and on invalid options (server.go:231-262@v1.9.0; EMG-K1, EMG-H1)"},
	"go-sdk mcp AddTool":                            {"may-panic", "tool-schema", "panics on schemas and inference failures (server.go:388-400, 631@v1.9.0; EMG-P2, EMG-H1)"},
	"go-sdk mcp (*Server).AddTool":                  {"may-panic", "tool-schema", "panics on input and output schemas (server.go:338-385@v1.9.0; EMG-P2, EMG-H1)"},
	"go-sdk mcp (*Server).AddResource":              {"may-panic", "resource-uri", "panics on a URI url.Parse rejects (server.go:648@v1.9.0)"},
	"go-sdk mcp (*Server).AddResourceTemplate":      {"may-panic", "resource-uri", "panics on an invalid URI template (server.go:669@v1.9.0)"},
	"go-sdk mcp NewClient":                          {"may-panic", "client-options", "panics on a nil implementation and on two sampling handlers (client.go:54-63@v1.9.0)"},
	"go-sdk mcp (*MemoryEventStore).SetMaxBytes":    {"may-panic", "event-store", "panics on a negative size (event.go:283@v1.9.0)"},
	"go-sdk mcp URLElicitationRequiredError":        {"may-panic", "elicitation", "panics on elicitations that are not URL mode (shared.go:454-463@v1.9.0)"},
	"go-sdk mcp (*Server).Run":                      {"blocks", "", "serves the session until it ends (root event, server.go:1496-1502@v1.9.0)"},
	"go-sdk mcp (*ServerSession).Wait":              {"blocks", "", "waits for the session to end"},
	"go-sdk mcp (*ClientSession).Wait":              {"blocks", "", "waits for the session to end"},
	"go-sdk mcp (*Client).Connect":                  {"blocks", "", "waits for the initialize round trip"},
	"go-sdk mcp (*SSEClientTransport).Connect":      {"blocks", "", "waits for the endpoint event (sse.go:518-520@v1.9.0)"},
	"go-sdk mcp (*SSEHandler).ServeHTTP":            {"blocks", "", "serves a session (sse.go:337-339@v1.9.0)"},
	"go-sdk mcp (*SSEServerTransport).ServeHTTP":    {"blocks", "", "serves a session (sse.go:206-209@v1.9.0)"},
	"go-sdk mcp (*StreamableHTTPHandler).ServeHTTP": {"blocks", "", "serves a request stream"},
	// mark3labs/mcp-go server
	"mcp-go server (*MCPServer).AddTool":              {"may-panic", "tool-clash", "AddTools: the task-tool clash and, from v1.0.0-beta.1, x-mcp-header checks (server.go:1138-1143@v1.7.0; EMG-P2, EMG-H1)"},
	"mcp-go server (*MCPServer).AddTools":             {"may-panic", "tool-clash", "the task-tool clash and header checks (server.go:1138-1143@v1.7.0)"},
	"mcp-go server (*MCPServer).AddTaskTool":          {"may-panic", "tool-clash", "AddTaskTools: the clash (server.go:1171-1176@v1.7.0)"},
	"mcp-go server (*MCPServer).AddTaskTools":         {"may-panic", "tool-clash", "the clash (server.go:1171-1176@v1.7.0)"},
	"mcp-go server (*MCPServer).SetTools":             {"may-panic", "tool-clash", "the clash (server.go:1204-1209@v1.7.0)"},
	"mcp-go server ServeStdio":                        {"blocks", "", "serves standard input until it ends (root event, stdio.go:1060@v1.7.0)"},
	"mcp-go server (*StdioServer).Listen":             {"blocks", "", "serves the reader until it ends (root event)"},
	"mcp-go server (*SSEServer).Start":                {"blocks", "", "serves HTTP until shut down (root event)"},
	"mcp-go server (*StreamableHTTPServer).Start":     {"blocks", "", "serves HTTP until shut down (root event)"},
	"mcp-go server (*SSEServer).ServeHTTP":            {"blocks", "", "serves a session (sse.go:612-682@v1.7.0)"},
	"mcp-go server (*StreamableHTTPServer).ServeHTTP": {"blocks", "", "serves a request stream"},
	"mcp-go server (*MCPServer).RequestSampling":      {"blocks", "", "waits for the client's answer"},
	"mcp-go server (*MCPServer).RequestElicitation":   {"blocks", "", "waits for the client's answer"},
	"mcp-go server (*MCPServer).RequestRoots":         {"blocks", "", "waits for the client's answer"},
}

// cobraMerge are the cobra methods that merge the persistent flags of the
// command's parents into its flag set (mergePersistentFlags: AddFlagSet
// panics on a shorthand two of them define; apiexit closure at v1.10.2).
var cobraMerge = map[string]bool{
	"(*Command).Find": true, "(*Command).GenBashCompletion": true, "(*Command).GenBashCompletionFile": true,
	"(*Command).HasAvailableInheritedFlags": true, "(*Command).HasAvailableLocalFlags": true, "(*Command).HasInheritedFlags": true,
	"(*Command).HasLocalFlags": true, "(*Command).HelpFunc": true, "(*Command).InheritedFlags": true,
	"(*Command).InitDefaultCompletionCmd": true, "(*Command).InitDefaultHelpCmd": true, "(*Command).InitDefaultHelpFlag": true,
	"(*Command).InitDefaultVersionFlag": true, "(*Command).LocalFlags": true, "(*Command).LocalNonPersistentFlags": true,
	"(*Command).NonInheritedFlags": true, "(*Command).ParseFlags": true, "(*Command).Traverse": true, "(*Command).UsageFunc": true,
}

// cobraCalls run code the command holds (its help, usage, argument
// validators, flag Values).
var cobraCalls = map[string]bool{
	"(*Command).Help": true, "(*Command).Usage": true, "(*Command).UsageString": true, "(*Command).ValidateArgs": true,
	"(*Command).ValidateRequiredFlags": true, "(*Command).ValidateFlagGroups": true, "(*Command).ParseFlags": true, "(*Command).Traverse": true,
	"(*Command).DebugFlags": true, "(*Command).GenBashCompletion": true, "(*Command).GenBashCompletionFile": true,
	"(*Command).GenBashCompletionV2": true, "(*Command).GenBashCompletionFileV2": true, "(*Command).GenZshCompletion": true,
	"(*Command).GenZshCompletionFile": true, "(*Command).GenZshCompletionNoDesc": true, "(*Command).GenZshCompletionFileNoDesc": true,
	"(*Command).GenFishCompletion": true, "(*Command).GenFishCompletionFile": true, "(*Command).GenPowerShellCompletion": true,
	"(*Command).GenPowerShellCompletionFile": true, "(*Command).GenPowerShellCompletionWithDesc": true,
	"(*Command).GenPowerShellCompletionFileWithDesc": true, "(*Command).VisitParents": true, "(*Command).Find": false,
}

var readPackages = map[string]bool{"cobra .": true, "go-sdk mcp": true, "mcp-go server": true, "mcp-go mcp": true}

func apiAudit(in, modcache string) error {
	rows, err := readRows(in)
	if err != nil {
		return err
	}
	modules := map[string]string{"cobra": "github.com/spf13/cobra", "go-sdk": "github.com/modelcontextprotocol/go-sdk", "mcp-go": "github.com/mark3labs/mcp-go"}
	fset := token.NewFileSet()
	parsed := map[string]*ast.File{}
	for _, r := range rows {
		kind, _ := r["kind"].(string)
		if kind != "func" && kind != "method" {
			continue
		}
		lib, pkg, name := r["library"].(string), r["package"].(string), r["name"].(string)
		src, _ := r["source"].(string)
		file, rel, _ := strings.Cut(src, "@")
		file, _, _ = strings.Cut(file, ":")
		dir := filepath.Join(modcache, filepath.FromSlash(modules[lib])+"@"+rel)
		path := filepath.Join(dir, filepath.FromSlash(file))
		if pkg != "." && !strings.Contains(file, "/") {
			path = filepath.Join(dir, filepath.FromSlash(pkg), file)
		}
		f := parsed[path]
		if f == nil {
			f, err = parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			parsed[path] = f
		}
		importPath := modules[lib]
		if pkg != "." {
			importPath += "/" + pkg
		}
		result, params := "", ""
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || declName(fd) != name {
				continue
			}
			result = resultOf(f, fd, importPath)
			params = paramsOf(f, fd)
		}
		r["result"] = result
		r["params"] = params
		if !readPackages[lib+" "+pkg] {
			continue
		}
		class, check, why := "returns", "", "no panic, exit or blocking statement in its body or the package functions it calls (apiexit), other than internal invariants"
		if e, ok := libEnds[lib+" "+pkg+" "+name]; ok {
			class, check, why = e[0], e[1], e[2]
		} else if lib == "cobra" && cobraMerge[name] {
			class, check, why = "may-panic", "flag-merge", "merges the parents' persistent flags (mergePersistentFlags): a shorthand defined twice panics"
		}
		if lib == "cobra" && cobraCalls[name] {
			r["params"] = "x"
			why += "; runs code the command holds (help, usage, argument validators, flag Values)"
		}
		r["ends"], r["ends_reason"] = class, why
		if check != "" {
			r["check"] = check
		} else {
			delete(r, "check")
		}
	}
	for k := range libEnds {
		found := false
		for _, r := range rows {
			found = found || r["library"].(string)+" "+r["package"].(string)+" "+r["name"].(string) == k
		}
		if !found {
			return fmt.Errorf("end list names %s, not in the audit", k)
		}
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	for _, r := range rows {
		if err := writeOrdered(r); err != nil {
			return err
		}
	}
	_ = enc
	return nil
}

func declName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}
	t := fd.Recv.List[0].Type
	star := ""
	if s, ok := t.(*ast.StarExpr); ok {
		star, t = "*", s.X
	}
	switch x := t.(type) {
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	id, _ := t.(*ast.Ident)
	if id == nil {
		return ""
	}
	return "(" + star + id.Name + ")." + fd.Name.Name
}

func importsOf(f *ast.File) map[string]string {
	out := map[string]string{}
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		local := p[strings.LastIndex(p, "/")+1:]
		if strings.HasPrefix(local, "v") && len(local) <= 3 {
			// A major version suffix: the package name is the element
			// before it.
			parts := strings.Split(p, "/")
			if len(parts) > 1 {
				local = parts[len(parts)-2]
			}
		}
		if imp.Name != nil {
			local = imp.Name.Name
		}
		out[local] = p
	}
	return out
}

func resultOf(f *ast.File, fd *ast.FuncDecl, importPath string) string {
	if fd.Type.Results == nil || len(fd.Type.Results.List) == 0 {
		return ""
	}
	t := fd.Type.Results.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	switch x := t.(type) {
	case *ast.Ident:
		if x.IsExported() {
			return importPath + "." + x.Name
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			if p, ok := importsOf(f)[id.Name]; ok {
				return p + "." + x.Sel.Name
			}
		}
	}
	return ""
}

func paramsOf(f *ast.File, fd *ast.FuncDecl) string {
	var b strings.Builder
	variadic := false
	for _, fl := range fd.Type.Params.List {
		t := fl.Type
		if e, ok := t.(*ast.Ellipsis); ok {
			t, variadic = e.Elt, true
		}
		k := "v"
		switch x := t.(type) {
		case *ast.FuncType:
			k = "f"
		case *ast.InterfaceType:
			k = "i"
		case *ast.Ident:
			if x.Name == "any" || x.Name == "error" || x.Obj == nil && x.IsExported() && localKind(f, x.Name) != "" {
				k = localKind(f, x.Name)
				if x.Name == "any" || x.Name == "error" {
					k = "i"
				}
			}
		case *ast.SelectorExpr:
			// A type of another package: an interface or func type may
			// hold repository code; the audit does not resolve it, so it
			// is taken to (conservative).
			k = "i"
		}
		n := len(fl.Names)
		if n == 0 {
			n = 1
		}
		for i := 0; i < n; i++ {
			b.WriteString(k)
		}
	}
	if variadic {
		b.WriteString("+")
	}
	return b.String()
}

// localKind is "i" or "f" for an interface or func type of the file's
// package declared in this file; other names are not resolved ("v" for a
// struct or basic type is decided by the caller when the declaration is
// found, "i" otherwise as a conservative default).
func localKind(f *ast.File, name string) string {
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, s := range g.Specs {
			ts := s.(*ast.TypeSpec)
			if ts.Name.Name != name {
				continue
			}
			switch ts.Type.(type) {
			case *ast.InterfaceType:
				return "i"
			case *ast.FuncType:
				return "f"
			}
			return "v"
		}
	}
	return "i"
}

func readRows(path string) ([]map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, sc.Err()
}

// writeOrdered writes a row of the library audit with its keys in the
// audit's order (new keys after "source").
func writeOrdered(r map[string]any) error {
	order := []string{"id", "library", "package", "kind", "name", "signature", "releases", "class", "row", "reason", "source", "result", "params", "ends", "check", "ends_reason"}
	var b strings.Builder
	b.WriteString("{")
	first := true
	for _, k := range order {
		v, ok := r[k]
		if !ok {
			continue
		}
		if !first {
			b.WriteString(", ")
		}
		first = false
		kb, _ := json.Marshal(k)
		vb, err := marshal(v)
		if err != nil {
			return err
		}
		b.Write(kb)
		b.WriteString(": ")
		b.Write(vb)
	}
	b.WriteString("}\n")
	_, err := os.Stdout.WriteString(b.String())
	return err
}

func marshal(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSuffix(b.String(), "\n")), nil
}

func emit(rows []row) error {
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	for _, r := range rows {
		if err := enc.Encode(r); err != nil {
			return err
		}
	}
	return w.Flush()
}

// ----------------------------------------------------------------- table

// table writes the pass's dependency table (internal/extract/entry,
// pass_go_deps.txt): one line per audited symbol, tab-separated: import
// path, symbol (F, T.M or a variable), lowest and highest release (the
// standard library: the Go release that added it and "-"), class, check,
// result type, parameter kinds.
func table(std, pf, api string) error {
	var lines []string
	add := func(path, sym, lo, hi, class, check, result, params string) {
		lines = append(lines, strings.Join([]string{path, sym, lo, hi, class, orDash(check), orDash(result), orDash(params)}, "\t"))
	}
	stdRows, err := readRows(std)
	if err != nil {
		return err
	}
	for _, r := range stdRows {
		add(r["package"].(string), r["name"].(string), r["since"].(string), "-", r["class"].(string), str(r["check"]), str(r["result"]), str(r["params"]))
	}
	pfRows, err := readRows(pf)
	if err != nil {
		return err
	}
	for _, r := range pfRows {
		for _, rg := range strings.Split(r["releases"].(string), ", ") {
			lo, hi, ok := strings.Cut(rg, "..")
			if !ok {
				hi = lo
			}
			add("github.com/spf13/pflag", r["name"].(string), lo, hi, r["class"].(string), str(r["check"]), str(r["result"]), str(r["params"]))
		}
	}
	apiRows, err := readRows(api)
	if err != nil {
		return err
	}
	modules := map[string]string{"cobra": "github.com/spf13/cobra", "go-sdk": "github.com/modelcontextprotocol/go-sdk", "mcp-go": "github.com/mark3labs/mcp-go"}
	for _, r := range apiRows {
		if _, ok := r["ends"]; !ok {
			continue
		}
		lib, pkg := r["library"].(string), r["package"].(string)
		path := modules[lib]
		if pkg != "." {
			path += "/" + pkg
		}
		name := strings.NewReplacer("(*", "", ")", "").Replace(r["name"].(string))
		name = strings.TrimPrefix(name, "(")
		for _, rg := range strings.Split(r["releases"].(string), ", ") {
			lo, hi, ok := strings.Cut(rg, "..")
			if !ok {
				hi = lo
			}
			add(path, name, lo, hi, r["ends"].(string), str(r["check"]), str(r["result"]), str(r["params"]))
		}
	}
	sort.Strings(lines)
	w := bufio.NewWriter(os.Stdout)
	fmt.Fprintln(w, "# Generated by scripts/oracle/entry_go/depaudit table from the Go dependency audit; do not edit.")
	fmt.Fprintln(w, "# path\tsymbol\tlo\thi\tclass\tcheck\tresult\tparams")
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
	return w.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func str(v any) string {
	s, _ := v.(string)
	return s
}
