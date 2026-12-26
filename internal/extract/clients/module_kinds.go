package clients

import (
	"path"
	"strings"
)

// Modules that run no code of the repository (row AX-N1): what an import of
// one gives is made by the bundler from the file's data, so nothing in it can
// hold, change or hand on an object of the repository.
var codelessModules = map[string]string{
	// The bundler gives the address of the file, or a component drawn from
	// the picture.
	".png": "image", ".jpg": "image", ".jpeg": "image", ".gif": "image", ".svg": "image", ".webp": "image", ".avif": "image", ".ico": "image", ".bmp": "image", ".apng": "image",
	".woff": "font", ".woff2": "font", ".ttf": "font", ".otf": "font", ".eot": "font",
	".mp3": "audio", ".wav": "audio", ".ogg": "audio", ".m4a": "audio", ".aac": "audio", ".flac": "audio", ".opus": "audio",
	".mp4": "video", ".webm": "video",
	// Rules for the page, or a map of class names.
	".css": "style", ".scss": "style", ".sass": "style", ".less": "style", ".styl": "style", ".pcss": "style",
	// The text, or the values written in it.
	".txt": "text", ".json": "data", ".json5": "data", ".yaml": "data", ".yml": "data",
}

// textLoaders are the webpack loaders that give a file's text or address,
// whatever its kind (`!!raw-loader!./guide.md`); Vite writes `?raw` and
// `?url`.
var textLoaders = map[string]bool{"raw-loader": true, "url-loader": true, "file-loader": true}

// runsNoCode applies row AX-N1 to a specifier as written and the scanned file
// it resolves to ("" for none). A scanned module named X.json.js takes an
// unresolved X.json out: a bundler may append the extension.
func (r *resolver) runsNoCode(file, spec string) bool {
	if file != "" {
		return codelessModules[path.Ext(file)] != ""
	}
	if i := strings.LastIndexByte(spec, '!'); i >= 0 {
		for _, loader := range strings.Split(strings.TrimLeft(spec[:i], "!-"), "!") {
			if !textLoaders[loader] {
				return false
			}
		}
		return true
	}
	name, query, _ := strings.Cut(spec, "?")
	if query == "raw" || query == "url" {
		return true
	}
	ext := path.Ext(name)
	if codelessModules[ext] == "" || path.Base(name) == ext {
		return false
	}
	if r.doubleNames == nil {
		r.doubleNames = map[string]bool{}
		for f := range r.files {
			// A folder of that name may hold the module (`de.json/index.ts`).
			for dir := path.Dir(f); dir != "." && dir != "/" && !r.doubleNames[path.Base(dir)+"\x00"+dir]; dir = path.Dir(dir) {
				r.doubleNames[path.Base(dir)] = true
				r.doubleNames[path.Base(dir)+"\x00"+dir] = true
			}
		}
		for f := range r.sources {
			if auditedJS(f) {
				if base := strings.TrimSuffix(path.Base(f), path.Ext(f)); path.Ext(base) != "" {
					r.doubleNames[base] = true
				}
			}
		}
	}
	return !r.doubleNames[path.Base(name)]
}
