// A small npm registry for scripts/test-npm.sh: it serves the .tgz packages
// of one folder on this computer only, so that an install runs as it will
// from npm.
//
//   node registry.cjs FOLDER PORTFILE
"use strict";
const crypto = require("node:crypto");
const fs = require("node:fs");
const http = require("node:http");
const path = require("node:path");
const zlib = require("node:zlib");

const [folder, portFile] = process.argv.slice(2);
const packages = new Map();
for (const file of fs.readdirSync(folder).filter((f) => f.endsWith(".tgz"))) {
  const data = fs.readFileSync(path.join(folder, file));
  // package.json is the first entry of the packages scripts/npm makes.
  const tar = zlib.gunzipSync(data);
  const size = parseInt(tar.toString("latin1", 124, 136), 8);
  const manifest = JSON.parse(tar.toString("utf8", 512, 512 + size));
  packages.set(manifest.name, { file, data, manifest });
}

const server = http.createServer((request, response) => {
  const url = decodeURIComponent(new URL(request.url, "http://localhost").pathname).slice(1);
  if (url.startsWith("tarballs/")) {
    const found = [...packages.values()].find((p) => p.file === url.slice("tarballs/".length));
    response.writeHead(found ? 200 : 404, { "content-type": "application/octet-stream" });
    return response.end(found && found.data);
  }
  const found = packages.get(url);
  if (!found) {
    response.writeHead(404, { "content-type": "application/json" });
    return response.end('{"error":"Not found"}');
  }
  const { version } = found.manifest;
  const dist = {
    tarball: `http://127.0.0.1:${server.address().port}/tarballs/${found.file}`,
    integrity: "sha512-" + crypto.createHash("sha512").update(found.data).digest("base64"),
    shasum: crypto.createHash("sha1").update(found.data).digest("hex"),
  };
  response.writeHead(200, { "content-type": "application/json" });
  response.end(JSON.stringify({
    name: url,
    "dist-tags": { latest: version },
    versions: { [version]: { ...found.manifest, dist } },
    time: { [version]: "2026-01-01T00:00:00.000Z" },
  }));
});
server.listen(0, "127.0.0.1", () => fs.writeFileSync(portFile, String(server.address().port)));
