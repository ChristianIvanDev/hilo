// Compila el analizador de Go para el navegador, con el puente de esa misma versión de Go.
import { execFileSync } from 'node:child_process';
import { copyFileSync } from 'node:fs';
import { join } from 'node:path';

const raiz = execFileSync('go', ['env', 'GOROOT'], { encoding: 'utf8' }).trim();
copyFileSync(join(raiz, 'lib', 'wasm', 'wasm_exec.js'), 'src/wasm_exec.js');
execFileSync('go', ['build', '-trimpath', '-ldflags', '-s -w', '-o', 'web/src/hilo.wasm', './cmd/navegador'], {
  cwd: '..', stdio: 'inherit', env: { ...process.env, GOOS: 'js', GOARCH: 'wasm' },
});
