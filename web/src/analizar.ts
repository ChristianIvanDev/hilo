import type { Traza } from './tipos.ts';

const LIMITE = 30_000;
let obrero: Worker | undefined;
let n = 0;

/** Las horas vienen en nanosegundos desde 1970 y no caben exactas en un número de JavaScript: se restan antes de leerlas. */
export function leerSalida(texto: string): Traza[] {
  const inicio = /"inicio":(\d+)/.exec(texto)?.[1];
  const base = inicio ? BigInt(inicio) : 0n;
  const corto = texto.replace(/"(inicio|fin|de|a)":(\d{16,})/g, (_, k: string, v: string) => `"${k}":${BigInt(v) - base}`);
  const r = JSON.parse(corto) as { trazas?: Traza[]; error?: string };
  if (r.error) throw new Error(r.error);
  return r.trazas ?? [];
}

export function analizar(trazas: string, sanas = ''): Promise<Traza[]> {
  obrero ??= new Worker(new URL('./obrero.ts', import.meta.url), { type: 'module' });
  const este = obrero;
  const mio = ++n;
  return new Promise((bien, mal) => {
    const acabar = () => { clearTimeout(reloj); este.removeEventListener('message', oir); este.removeEventListener('error', falla); };
    const falla = () => { acabar(); este.terminate(); if (obrero === este) obrero = undefined; mal(new Error('el analizador no pudo cargar o se detuvo')); };
    const oir = (e: MessageEvent<{ n: number; texto: string }>) => {
      if (e.data.n !== mio) return;
      acabar();
      try { bien(leerSalida(e.data.texto)); } catch (error) { mal(error as Error); }
    };
    const reloj = setTimeout(falla, LIMITE);
    este.addEventListener('message', oir);
    este.addEventListener('error', falla);
    este.postMessage({ n: mio, trazas, sanas });
  });
}
