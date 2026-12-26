import { writeFileSync } from 'node:fs';
writeFileSync('dist/index.cjs', "exports.here = 'patched';\n");
