import './wasm_exec.js';
import url from './hilo.wasm?url';

const mundo = globalThis as unknown as {
  Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> };
  hiloAnalizar(trazas: string, sanas: string): string;
};

const listo = (async () => {
  const go = new mundo.Go();
  const { instance } = await WebAssembly.instantiateStreaming(fetch(url), go.importObject);
  void go.run(instance);
})();

onmessage = async (e: MessageEvent<{ n: number; trazas: string; sanas: string }>) => {
  try {
    await listo;
    postMessage({ n: e.data.n, texto: mundo.hiloAnalizar(e.data.trazas, e.data.sanas) });
  } catch (error) {
    postMessage({ n: e.data.n, texto: JSON.stringify({ error: String(error) }) });
  }
};
