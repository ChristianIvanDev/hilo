import { filas, marcas, tiempo, type Fila } from './filas.ts';
import type { Hallazgo, Parte, Traza } from './tipos.ts';

type Hijo = Node | string | false | undefined;
export function h<K extends keyof HTMLElementTagNameMap>(etiqueta: K, props: Record<string, unknown> = {}, ...hijos: Hijo[]): HTMLElementTagNameMap[K] {
  const e = document.createElement(etiqueta);
  for (const [k, v] of Object.entries(props)) {
    if (v === undefined || v === false) continue;
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v as EventListener);
    else e.setAttribute(k, v === true ? '' : String(v));
  }
  e.append(...hijos.filter((x): x is Node | string => !!x));
  return e;
}
const SVG = 'http://www.w3.org/2000/svg';
function s(etiqueta: string, props: Record<string, string | number>, ...hijos: (Node | string)[]): SVGElement {
  const e = document.createElementNS(SVG, etiqueta);
  for (const [k, v] of Object.entries(props)) e.setAttribute(k, String(v));
  e.append(...hijos);
  return e;
}

// El color sigue al servicio. Los que no son de la tienda se reparten en orden, y del sexto en adelante van en gris.
const FIJOS: Record<string, number> = { tienda: 1, inventario: 2, pagos: 3, banco: 4, avisos: 5 };
export function colores(trazas: Traza[]): (servicio: string) => string {
  const nombres = [...new Set(trazas.flatMap((z) => z.tramos.map((t) => t.servicio)))];
  const deLaTienda = nombres.every((n) => n in FIJOS);
  return (n) => {
    const i = deLaTienda ? FIJOS[n]! : nombres.indexOf(n) + 1;
    return `s${i >= 1 && i <= 5 ? i : 0}`;
  };
}

function limites(z: Traza) {
  const de = Math.min(...z.tramos.map((t) => t.inicio));
  const a = Math.max(...z.tramos.map((t) => t.fin));
  const inicio = z.camino[0]?.de ?? z.tramos[0]!.inicio;
  return { de, total: Math.max(a - de, 1), inicio, fin: inicio + z.total };
}

interface Opciones { color: (s: string) => string; elegir?: (f: Fila) => void; elegida?: Fila | undefined; culpables?: string[] | undefined }

const TOPE = 400;

export function cascada(z: Traza, o: Opciones): HTMLElement {
  const { de, total, fin } = limites(z);
  const pct = (n: number) => `${((n / total) * 100).toFixed(3)}%`;
  const lista = h('ol', { class: 'cascada' });
  const todas = filas(z.tramos);
  for (const f of todas.slice(0, TOPE)) {
    const t = f.tramos[0]!;
    const varios = f.tramos.length > 1;
    const dura = f.tramos.reduce((n, x) => n + x.fin - x.inicio, 0);
    const error = f.tramos.some((x) => x.error);
    const culpable = !!o.culpables && f.tramos.some((x) => o.culpables!.includes(x.id));
    const elegida = !!o.elegida && o.elegida.tramos[0]!.id === t.id;
    const pista = h('span', { class: 'pista' });
    for (const x of f.tramos) {
      const barra = h('span', { class: 'barra' });
      barra.style.left = pct(x.inicio - de);
      barra.style.width = pct(x.fin - x.inicio);
      pista.append(barra);
    }
    const contesto = h('span', { class: 'contesto' });
    contesto.style.left = pct(fin - de);
    pista.append(contesto);
    const quien = h('span', { class: 'quien' }, h('b', {}, t.servicio), ` ${t.nombre}`, varios && h('span', { class: 'veces' }, ` × ${f.tramos.length}`),
      culpable && h('span', { class: 'aqui' }, 'Aquí'), elegida && !culpable && h('span', { class: 'aqui tuya' }, 'Tu respuesta'));
    quien.style.setProperty('--nivel', String(Math.min(f.nivel, 8)));
    const contenido = [
      quien, pista,
      h('span', { class: 'dura' }, error && h('span', { class: 'error' }, 'error '), tiempo(dura)),
    ];
    const clase = `renglon ${o.color(t.servicio)}${culpable ? ' culpable' : ''}${elegida ? ' elegida' : ''}`;
    lista.append(h('li', {}, o.elegir
      ? h('button', { type: 'button', class: clase, 'data-servicio': t.servicio, 'data-nombre': t.nombre, onclick: () => o.elegir!(f) }, ...contenido)
      : h('div', { class: clase, 'data-servicio': t.servicio }, ...contenido)));
  }
  const eje = h('div', { class: 'eje', 'aria-hidden': 'true' });
  for (const m of marcas(total)) {
    const marca = h('span', {}, tiempo(m).replace('.0\u00a0', '\u00a0'));
    marca.style.left = pct(m);
    if (m / total > 0.93) marca.classList.add('ultima');
    eje.append(marca);
  }
  return h('div', { class: 'cascada-caja' }, h('div', { class: 'eje-fila' }, eje), lista,
    todas.length > TOPE && h('p', { class: 'nota' }, `Se muestran los primeros ${TOPE} renglones de ${todas.length}.`),
    de + total - fin > total * 0.02 && h('p', { class: 'nota' }, 'La línea punteada marca cuándo recibió su respuesta el cliente. Lo que sigue a la derecha pasó después.'));
}

/** El hilo: en qué servicio estaba la petición en cada momento. */
export function hilo(z: Traza, todas: Traza[], color: (s: string) => string, hallazgo?: Hallazgo): HTMLElement {
  const { de, total, fin } = limites(z);
  const servicio = new Map(todas.flatMap((x) => x.tramos.map((t) => [t.id, t] as const)));
  // Lo que quedó fuera del hilo y explica la falla: el trabajo de después, o la traza que se cortó.
  const aparte: Parte[] = [];
  const deAparte: string[] = [];
  if (hallazgo?.regla === 'error-callado') {
    for (const id of hallazgo.tramos) { const t = servicio.get(id)!; aparte.push({ tramo: id, de: Math.max(t.inicio, fin), a: t.fin }); }
  }
  if (hallazgo?.regla === 'hilo-roto') {
    const c = servicio.get(hallazgo.tramos[0]!)!;
    const otra = todas.find((x) => x !== z && x.camino[0]!.de >= c.inicio - 1e6 && x.camino.at(-1)!.a <= c.fin + 1e6);
    aparte.push(...(otra?.camino ?? []));
    deAparte.push(...(otra?.tramos ?? []).map((t) => t.servicio));
  }
  const quien = (p: Parte) => servicio.get(p.tramo)!.servicio;
  const carriles = [...new Set([...z.tramos.map((t) => t.servicio), ...deAparte])];
  const ANCHO = 1000, ALTO = 46, alto = carriles.length * ALTO;
  const x = (n: number) => ((n - de) / total) * ANCHO;
  const y = (n: string) => carriles.indexOf(n) * ALTO + ALTO / 2;
  // En los reintentos lo caro es todo lo que pasó desde el primero hasta el último, con sus pausas.
  const intentos = hallazgo?.regla === 'reintentos' ? hallazgo.tramos.map((id) => servicio.get(id)!.inicio) : [];
  const desde = Math.min(...intentos), hasta = Math.max(...intentos);
  const esCulpa = (p: Parte) => !!hallazgo?.tramos.includes(p.tramo) || (p.de >= desde && p.a <= hasta);
  const dibujo = s('svg', { viewBox: `0 0 ${ANCHO} ${alto}`, preserveAspectRatio: 'none', 'aria-hidden': 'true' });
  for (const c of carriles) dibujo.append(s('line', { class: 'carril', x1: 0, x2: ANCHO, y1: y(c), y2: y(c) }));
  const tender = (partes: Parte[], clase: string) => {
    const juntas: { s: string; de: number; a: number; culpa: boolean }[] = [];
    for (const p of partes) {
      const u = juntas.at(-1);
      const culpa = esCulpa(p);
      if (u && u.s === quien(p) && u.culpa === culpa) u.a = p.a;
      else juntas.push({ s: quien(p), de: p.de, a: p.a, culpa });
    }
    juntas.forEach((j, i) => {
      const antes = juntas[i - 1];
      if (antes && antes.s !== j.s) dibujo.append(s('line', { class: `paso ${clase}`, x1: x(j.de), x2: x(j.de), y1: y(antes.s), y2: y(j.s) }));
      dibujo.append(s('line', { class: `hebra ${color(j.s)} ${clase}${j.culpa ? ' gruesa' : ''}`, x1: x(j.de), x2: Math.max(x(j.a), x(j.de) + 1), y1: y(j.s), y2: y(j.s) }));
    });
  };
  tender(z.camino, '');
  if (aparte.length) tender(aparte, 'aparte');
  dibujo.append(s('line', { class: 'contesto', x1: x(fin), x2: x(fin), y1: 0, y2: alto }));
  const suma = new Map<string, number>();
  for (const p of z.camino) suma.set(quien(p), (suma.get(quien(p)) ?? 0) + p.a - p.de);
  const nombres = h('ul', { class: 'carriles' });
  for (const c of carriles) {
    const li = h('li', { class: color(c) }, h('b', {}, c), h('span', {}, suma.has(c) ? tiempo(suma.get(c)!) : deAparte.includes(c) ? 'fuera del hilo' : 'sin espera'));
    nombres.append(li);
  }
  return h('figure', { class: 'hilo' },
    h('figcaption', {}, h('b', {}, 'El hilo de la petición. '), `Dónde estaba en cada momento y cuánto esperó por cada servicio. Las partes suman ${tiempo(z.total)}.`),
    h('div', { class: 'telar' }, nombres, h('div', { class: 'tela' }, dibujo as unknown as Node)));
}
