import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { leerSalida } from './analizar.ts';
import { CASOS } from './casos.ts';
import { calificar, filas, marcas, tiempo } from './filas.ts';
import type { Tramo } from './tipos.ts';

const t = (id: string, padre: string, servicio: string, inicio: number): Tramo => ({ id, padre, servicio, nombre: 'n', clase: 'interno', inicio, fin: inicio + 5, nivel: 0, propio: 0 });

describe('filas', () => {
  it('junta los iguales, también los de abajo', () => {
    const todos = [t('r', '', 'a', 0)];
    for (let i = 0; i < 6; i++) todos.push(t(`b${i}`, 'r', 'b', i * 10), t(`c${i}`, `b${i}`, 'c', i * 10 + 1));
    expect(filas(todos).map((f) => [f.tramos.length, f.tramos[0]!.servicio, f.nivel])).toEqual([[1, 'a', 0], [6, 'b', 1], [6, 'c', 2]]);
  });
  it('deja aparte a los que son pocos y respeta la hora', () => {
    const f = filas([t('r', '', 'a', 0), t('x', 'r', 'b', 50), t('y', 'r', 'c', 10), t('z', 'r', 'b', 5)]);
    expect(f.map((x) => x.tramos[0]!.id)).toEqual(['r', 'z', 'y', 'x']);
  });
  it('muestra los que perdieron a su padre', () => {
    expect(filas([t('r', '', 'a', 0), { ...t('s', 'nunca', 'b', 1), suelto: true }])).toHaveLength(2);
  });
});

it('califica', () => {
  const h = { regla: '', servicio: 'b', titulo: '', detalle: '', costo: 0, tramos: ['x'] };
  const fila = (id: string, s: string) => ({ tramos: [t(id, '', s, 0)], nivel: 0 });
  expect([fila('x', 'a'), fila('y', 'b'), fila('y', 'a')].map((f) => calificar(f, h))).toEqual(['si', 'cerca', 'no']);
});

it('escribe tiempos y marcas', () => {
  expect([1_500_000, 12_400_000, 2_340_000_000].map(tiempo)).toEqual(['1.5\u00a0ms', '12\u00a0ms', '2.3\u00a0s']);
  for (const total of [1, 7e6, 4e7, 1.01e8, 3.7e8, 6e8, 9.99e8]) {
    const m = marcas(total);
    expect(m.length, String(total)).toBeGreaterThanOrEqual(3);
    expect(m.length, String(total)).toBeLessThanOrEqual(7);
    expect(m.at(-1)!).toBeLessThanOrEqual(total);
  }
});

it('no pierde precisión en las horas', () => {
  const [z] = leerSalida('{"trazas":[{"id":"a","tramos":[{"inicio":1766690000000000001,"fin":1766690000000000003}],"camino":[{"de":1766690000000000001,"a":1766690000000000002}]}]}');
  expect([z!.tramos[0]!.inicio, z!.tramos[0]!.fin, z!.camino[0]!.a]).toEqual([0, 2, 1]);
  expect(() => leerSalida('{"trazas":null,"error":"vacío"}')).toThrow('vacío');
});

it('cada caso tiene su grabación', () => {
  for (const c of CASOS) expect(JSON.parse(readFileSync(`public/casos/${c.id}.json`, 'utf8')).resourceSpans.length).toBeGreaterThan(0);
});
