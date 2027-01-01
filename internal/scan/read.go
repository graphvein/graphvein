package scan

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"hash"
	"os"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/precision"
)

// The walk reads the content of every file, for a run as for each check of
// the freshness. Reading and hashing take most of its time, so a few
// goroutines do them while the walk goes on.

// Readers is how many files are read at once. Opening a file that the system
// doesn't hold in memory is waiting, not work, so the number doesn't follow the
// processors: on Windows, with a virus scanner in between, one takes about
// 2 ms. With that much for each, 12,262 files took 28 s with one reader, 3.7 s
// with 8, 1.1 s with 32 and 0.8 s with 64.
const Readers = 32

// readFile is os.ReadFile; tests make it slow, as it is on such a system.
var readFile = os.ReadFile

type fileReads struct {
	gitFormat string
	jobs      chan *fileRead
}

// fileRead is one file's read; its results are there once done is closed.
type fileRead struct {
	full, path string
	done       chan struct{}
	file       File
	// skipped says why the file isn't read, nil for one that is.
	skipped *contract.Diagnostic
}

func startReads(gitFormat string) *fileReads {
	r := &fileReads{gitFormat: gitFormat, jobs: make(chan *fileRead, 256)}
	for range Readers {
		go func() {
			for f := range r.jobs {
				f.read(gitFormat)
				close(f.done)
			}
		}()
	}
	return r
}

func (r *fileReads) stop() { close(r.jobs) }

func (r *fileReads) file(full, path string) *fileRead {
	f := &fileRead{full: full, path: path, done: make(chan struct{})}
	r.jobs <- f
	return f
}

func (r *fileRead) read(gitFormat string) {
	skip := func(d contract.Diagnostic) { r.skipped = &d }
	raw, err := readFile(r.full)
	if err != nil {
		skip(diagnostic(r.path, "file_read", err))
		return
	}
	source, loneCR, left := text(r.path, raw)
	if left != nil {
		r.skipped = left
		return
	}
	language := Language(r.path, source)
	f := contract.File{Type: "file", Path: r.path, Language: language, Precision: precision.FileLabel(language), Size: int64(len(raw)), ContentHash: contract.ContentHash(source)}
	var blob hash.Hash
	switch gitFormat {
	case "sha1":
		blob = sha1.New()
	case "sha256":
		blob = sha256.New()
	}
	if blob != nil {
		fmt.Fprintf(blob, "blob %d%c", len(raw), 0)
		blob.Write(raw)
		f.GitBlobOID = fmt.Sprintf("%x", blob.Sum(nil))
	}
	r.file = File{Record: f, Source: source, LoneCR: loneCR}
}

// text is the content of a file as it is indexed, with "\n" for every line
// end; left says why such a file isn't read.
func text(p string, raw []byte) (source []byte, loneCR bool, left *contract.Diagnostic) {
	// Ignored and default names never reach this point, so only a
	// file the rules keep gets a record (row CR-35).
	if bytes.Contains(raw, []byte{0}) && !SourceWithNUL(p, raw) {
		d := notice(p, "file_binary", fmt.Errorf("binary file: not read"))
		return nil, false, &d
	}
	if !utf8.Valid(raw) {
		d := diagnostic(p, "file_not_utf8", fmt.Errorf("the file is not valid UTF-8, so it is not read"))
		return nil, false, &d
	}
	// Most files have no CR; those keep the bytes that were read.
	crs := bytes.Count(raw, []byte("\r"))
	if crs == 0 {
		return raw, false, nil
	}
	loneCR = crs != bytes.Count(raw, []byte("\r\n"))
	return bytes.ReplaceAll(bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n")), loneCR, nil
}

// Stat asks the file itself; what a folder lists may be out of date on Windows.
func (n Name) Stat() (os.FileInfo, error) { return os.Lstat(n.Full) }

// ContentHash reads the file that n names and gives its hash as Walk does, ""
// for a file that Walk leaves out for its content.
func (n Name) ContentHash() (string, error) {
	raw, err := readFile(n.Full)
	if err != nil {
		return "", err
	}
	source, _, left := text(n.Path, raw)
	if left != nil {
		return "", nil
	}
	return contract.ContentHash(source), nil
}
