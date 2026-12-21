package clients

import (
	"strings"
	"testing"
)

// TestReadNextConfig checks the next.config forms of row NE-R1 (T125
// review fix cuc-A1): the read forms give "", every other form a reason.
func TestReadNextConfig(t *testing.T) {
	// external stands for the TypeScript resolver: "shared-config" is a
	// workspace package of the repository, every other bare name a package.
	external := func(spec string) bool { return !strings.HasPrefix(spec, "shared-config") }
	read := map[string]string{
		"plain object": `module.exports = { reactStrictMode: true, images: { unoptimized: true } };`,
		"esm const": `/** @type {import('next').NextConfig} */
const nextConfig = { poweredByHeader: false, async headers() { return [{ source: '/:path*', headers: [] }]; } };
export default nextConfig;`,
		"typescript": `import type { NextConfig } from 'next';
const nextConfig: NextConfig = { reactStrictMode: true };
export default nextConfig;`,
		"plugin wrappers": `const withAnalyzer = require('@next/bundle-analyzer')({ enabled: process.env.ANALYZE === 'true' });
const withPWA = require('next-pwa')({ dest: 'public' });
module.exports = withAnalyzer(withPWA({ reactStrictMode: true }));`,
		"phase function": `const withAnalyzer = require('@next/bundle-analyzer');
const { PHASE_DEVELOPMENT_SERVER } = require('next/constants');
const BACKEND = process.env.DEV_BACKEND || 'http://localhost:8080';
async function rewrites() {
  return { afterFiles: [{ source: '/api/:path*', destination: ` + "`${BACKEND}/api/:path*`" + ` }] };
}
module.exports = async phase => {
  let nextConfig = { distDir: '.next', turbopack: { root: __dirname } };
  if (process.env.ANALYZE === 'true') {
    nextConfig = withAnalyzer({ enabled: true })(nextConfig);
  }
  if (phase === PHASE_DEVELOPMENT_SERVER) {
    nextConfig = { ...nextConfig, rewrites };
  } else {
    nextConfig = { ...nextConfig, output: 'export' };
  }
  return nextConfig;
};`,
		"builtin": `const path = require('node:path');
module.exports = { sassOptions: { includePaths: [path.join(__dirname, 'styles')] } };`,
	}
	for name, src := range read {
		if why := readNextConfig(src, external); why != "" {
			t.Errorf("%s: refused (%s), want read", name, why)
		}
	}
	refused := map[string]string{
		"relative require":            `module.exports = require('./next.shared');`,
		"relative import":             "import shared from './shared.mjs';\nexport default { ...shared };",
		"workspace package":           `const shared = require('shared-config'); module.exports = shared;`,
		"spread of an import":         "import base from 'some-preset';\nexport default { ...base };",
		"spread of a param":           `module.exports = (phase, { defaultConfig }) => ({ ...defaultConfig });`,
		"local call":                  "function base() { return {}; }\nmodule.exports = () => ({ ...base() });",
		"object assign":               `module.exports = Object.assign({}, { reactStrictMode: true });`,
		"dotenv":                      "require('dotenv').config({ path: '../.env' });\nmodule.exports = {};",
		"next env":                    "const { loadEnvConfig } = require('@next/env');\nmodule.exports = {};",
		"process.env write":           "process.env.API_BASE = '/x';\nmodule.exports = {};",
		"process.env subscript write": "const k = 'X';\nprocess.env[k] = '/x';\nmodule.exports = {};",
		"process.env passed":          "const pkg = require('some-pkg');\npkg.apply(process.env);\nmodule.exports = {};",
		"process.env spread":          "module.exports = { ...process.env };",
		"delete":                      "delete process.env.X;\nmodule.exports = {};",
		"subscript assignment":        "const c = {};\nc[['e', 'nv'].join('')] = {};\nmodule.exports = c;",
		"dynamic import":              "module.exports = async () => (await import('./shared.mjs')).default;",
		"template call":               "const pkg = require('pkg');\nmodule.exports = { basePath: `${pkg.base()}` };",
		"env string":                  "const c = {};\nc['env'] = {};\nmodule.exports = c;",
		"define plugin":               "const webpack = require('webpack');\nmodule.exports = { webpack(config) { config.plugins.push(new webpack.DefinePlugin({})); return config; } };",
		"webpack callback":            "module.exports = { webpack(config) { config.module.rules.push({}); return config; } };",
		"computed name":               "const k = 'NEXT_PUBLIC_' + 'X';\nmodule.exports = {};",
		"unterminated":                "module.exports = { a: 'x };",
		"require resolve":             "module.exports = { x: require.resolve('pkg') };",
		"module reassigned":           "let plugin = require('pkg');\nplugin = function () {};\nmodule.exports = plugin({});",
		"tainted local":               "let c = { a: 1 };\nc = makeConfig();\nmodule.exports = { ...c };",
		"tainted by a member":         "let c = { a: 1 };\nconst pkg = require('pkg');\nc = pkg.preset;\nmodule.exports = { ...c };",
	}
	for name, src := range refused {
		if why := readNextConfig(src, external); why == "" {
			t.Errorf("%s: read, want refused", name)
		}
	}
}
