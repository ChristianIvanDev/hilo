import type { Hallazgo, Tramo } from './tipos.ts';

/** Un renglón de la cascada. Si hay muchos tramos iguales bajo el mismo padre, van juntos en un solo renglón. */
export interface Fila { tramos: Tramo[]; nivel: number }

const MUCHOS = 5;

export function filas(tramos: Tramo[]): Fila[] {
  const ids = new Set(tramos.map((t) => t.id));
  const hijos = new Map<string, Tramo[]>();
  for (const t of tramos) {
    const p = t.padre && !t.suelto && ids.has(t.padre) ? t.padre : '';
    hijos.set(p, [...(hijos.get(p) ?? []), t]);
  }
  const salida: Fila[] = [];
  const pila: Fila[] = [];
  const poner = (hermanos: Tramo[], nivel: number) => {
    const grupos = new Map<string, Tramo[]>();
    for (const t of hermanos) {
      const k = `${t.servicio}|${t.nombre}|${t.clase}`;
      grupos.set(k, [...(grupos.get(k) ?? []), t]);
    }
    const nuevas = [...grupos.values()].flatMap((g) => (g.length >= MUCHOS ? [{ tramos: g, nivel }] : g.map((t) => ({ tramos: [t], nivel }))));
    nuevas.sort((a, b) => a.tramos[0]!.inicio - b.tramos[0]!.inicio);
    pila.push(...nuevas.reverse());
  };
  poner(hijos.get('') ?? [], 0);
  while (pila.length) {
    const f = pila.pop()!;
    salida.push(f);
    poner(f.tramos.flatMap((t) => hijos.get(t.id) ?? []), f.nivel + 1);
  }
  return salida;
}

export type Acierto = 'si' | 'cerca' | 'no';

/** «cerca» es el servicio correcto, pero otro de sus tramos. */
export function calificar(fila: Fila, h: Hallazgo): Acierto {
  if (fila.tramos.some((t) => h.tramos.includes(t.id))) return 'si';
  return fila.tramos[0]!.servicio === h.servicio ? 'cerca' : 'no';
}

export function tiempo(ns: number): string {
  const ms = ns / 1e6;
  if (ms >= 1000) return `${(ms / 1000).toFixed(1)}\u00a0s`;
  return ms >= 10 ? `${Math.round(ms)}\u00a0ms` : `${ms.toFixed(1)}\u00a0ms`;
}

/** Marcas redondas para el eje, entre 3 y 7. */
export function marcas(total: number): number[] {
  const base = 10 ** Math.floor(Math.log10(Math.max(total, 1)));
  const paso = [0.2, 0.5, 1, 2].map((x) => x * base).find((p) => total / p <= 6) ?? base;
  return Array.from({ length: Math.floor(total / paso) + 1 }, (_, i) => i * paso);
}
