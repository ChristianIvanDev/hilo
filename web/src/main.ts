import '@fontsource-variable/atkinson-hyperlegible-next';
import '@fontsource-variable/gabarito';
import './estilos/base.css';
import './estilos/aviso.css';
import { analizar } from './analizar.ts';
import { descargo } from './aviso.ts';
import { CASOS, type Caso } from './casos.ts';
import { cascada, colores, h, hilo } from './dibujo.ts';
import { calificar, tiempo, type Acierto, type Fila } from './filas.ts';
import type { Traza } from './tipos.ts';

const $ = (id: string) => document.getElementById(id)!;
const casos = $('casos'), vista = $('vista'), propias = $('propias');

descargo($('ver-descargo'));

const respuestas = new Map<string, Fila>();
const aciertos = new Map<string, Acierto>();
const archivos = new Map<string, Promise<string>>();
const analizadas = new Map<string, Promise<Traza[]>>();

function traer(id: string): Promise<string> {
  let p = archivos.get(id);
  if (!p) {
    p = fetch(`./casos/${id}.json`).then((r) => { if (!r.ok) throw new Error(`no se pudo cargar la grabación (${r.status})`); return r.text(); });
    p.catch(() => archivos.delete(id));
    archivos.set(id, p);
  }
  return p;
}

function abrir(id: string): Promise<Traza[]> {
  let p = analizadas.get(id);
  if (!p) {
    p = Promise.all([traer(id), traer('sanas')]).then(([z, sanas]) => analizar(z, sanas));
    p.catch(() => analizadas.delete(id));
    analizadas.set(id, p);
  }
  return p;
}

/** Que «83 ms» no se parta entre dos renglones. */
const junto = (s: string) => s.replace(/(\d) (ms|s)\b/g, '$1\u00a0$2');

const NORMAL = 'sanas';
let actual = '';

function pintarCasos() {
  const boton = (id: string, titulo: string, nota: string) => {
    const a = aciertos.get(id);
    return h('li', {}, h('button', { type: 'button', 'aria-pressed': String(actual === id), 'data-caso': id, onclick: () => { location.hash = id; } },
      h('b', {}, titulo), h('span', {}, a === 'si' ? 'Acertaste' : a ? 'Resuelta' : nota)));
  };
  const enfocado = (document.activeElement as HTMLElement | null)?.dataset.caso;
  casos.replaceChildren(h('ul', { class: 'casos' },
    boton(NORMAL, 'Una que salió bien', 'Para comparar'),
    ...CASOS.map((c) => boton(c.id, c.titulo, 'Sin resolver'))));
  if (enfocado) casos.querySelector<HTMLElement>(`[data-caso="${enfocado}"]`)?.focus();
}

function principal(z: Traza[]): Traza {
  return z.find((x) => x.hallazgos.length > 0) ?? [...z].sort((a, b) => a.total - b.total)[Math.floor(z.length / 2)]!;
}

async function mostrar(id: string) {
  actual = id;
  pintarCasos();
  vista.setAttribute('aria-busy', 'true');
  try {
    const z = await abrir(id);
    if (actual !== id) return;
    pintarVista(id, z);
  } catch (e) {
    if (actual !== id) return;
    vista.replaceChildren(h('p', { class: 'fallo', role: 'alert' }, `Algo salió mal: ${(e as Error).message}. `, h('button', { type: 'button', class: 'boton', onclick: () => mostrar(id) }, 'Reintentar')));
  }
  vista.removeAttribute('aria-busy');
}

function pintarVista(id: string, todas: Traza[]) {
  const z = principal(todas);
  const color = colores(todas);
  const caso = CASOS.find((c) => c.id === id);
  if (!caso) {
    vista.replaceChildren(h('div', { class: 'enunciado' }, h('h3', {}, 'Una que salió bien'),
      h('p', {}, `Así se ve una compra normal: ${tiempo(z.total)}. La tienda pregunta existencias, cobra, pide el aviso y contesta. El correo sale después, sin hacer esperar al cliente.`)),
      hilo(z, todas, color), cascada(z, { color }));
    return;
  }
  const elegida = respuestas.get(id);
  const cabeza = h('div', { class: 'enunciado' }, h('h3', {}, caso.titulo), h('p', {}, caso.sintoma),
    h('p', { class: 'cifras' }, h('span', {}, 'Esta: ', h('b', {}, tiempo(z.total))), h('span', {}, 'Lo normal: ', h('b', {}, tiempo(z.normal ?? 0)))));
  if (!elegida) {
    const rendirse = h('button', { type: 'button', class: 'boton claro', onclick: () => resolver(caso, todas, undefined) }, 'No sé, dime');
    vista.replaceChildren(cabeza, h('p', { class: 'instruccion' }, 'Toca el renglón que creas culpable.'), cascada(z, { color, elegir: (f) => resolver(caso, todas, f) }), rendirse);
    return;
  }
  const culpa = z.hallazgos[0]!;
  const a = aciertos.get(id)!;
  const siguiente = CASOS.find((c) => !respuestas.has(c.id));
  const bien = [...aciertos.values()].filter((v) => v === 'si').length;
  const veredicto = h('div', { class: 'veredicto', tabindex: '-1' },
    h('p', { class: 'nota-tuya' }, elegida.tramos.length === 0 ? 'La respuesta' : { si: 'Acertaste', cerca: 'Casi: es ese servicio, pero en otro renglón', no: 'No era ese' }[a]),
    h('h3', {}, culpa.titulo), h('p', {}, junto(culpa.detalle)), h('p', {}, h('b', {}, 'Qué pasó: '), caso.arreglo),
    h('div', { class: 'acciones' },
      siguiente
        ? h('button', { type: 'button', class: 'boton', onclick: () => { location.hash = siguiente.id; $('t-casos').scrollIntoView(); } }, 'Siguiente compra')
        : h('p', { class: 'final' }, `Resolviste las siete. Acertaste ${bien}.`),
      h('button', { type: 'button', class: 'boton claro', onclick: () => { respuestas.delete(id); aciertos.delete(id); pintarCasos(); pintarVista(id, todas); } }, 'Intentar otra vez')));
  vista.replaceChildren(cabeza, veredicto, hilo(z, todas, color, culpa), cascada(z, { color, elegida: elegida.tramos.length ? elegida : undefined, culpables: culpa.tramos }));
}

function resolver(caso: Caso, todas: Traza[], fila: Fila | undefined) {
  respuestas.set(caso.id, fila ?? { tramos: [], nivel: 0 });
  aciertos.set(caso.id, fila ? calificar(fila, principal(todas).hallazgos[0]!) : 'no');
  pintarCasos();
  pintarVista(caso.id, todas);
  const v = vista.querySelector<HTMLElement>('.veredicto')!;
  v.focus({ preventScroll: true });
  v.scrollIntoView({ block: 'nearest' });
}

const delHash = () => { const id = location.hash.slice(1); return id === NORMAL || CASOS.some((c) => c.id === id) ? id : CASOS[0]!.id; };
addEventListener('hashchange', () => { if (delHash() !== actual) void mostrar(delHash()); });
void mostrar(delHash());

// Tus propias trazas

const MAXIMO = 20 * 1024 * 1024;
const LISTA = 100;
let turno = 0;

async function abrirPropio(archivo: File) {
  const mio = ++turno;
  propias.replaceChildren(h('p', { role: 'status' }, 'Analizando…'));
  try {
    if (archivo.size > MAXIMO) throw new Error('pesa más de 20 MB; exporta menos trazas');
    const z = await analizar(await archivo.text());
    if (mio !== turno) return;
    const orden = [...z].sort((a, b) => Number(b.hallazgos.length > 0) - Number(a.hallazgos.length > 0) || b.total - a.total);
    const raras = z.filter((x) => x.hallazgos.length).length;
    const detalle = h('div', {});
    const lista = h('ul', { class: 'trazas' });
    const ver = (x: Traza, b: HTMLElement) => {
      lista.querySelectorAll('button').forEach((o) => o.setAttribute('aria-pressed', String(o === b)));
      const color = colores([x]);
      detalle.replaceChildren(
        ...(x.hallazgos.length ? x.hallazgos.slice(0, 3).map((f, i) => h('div', { class: i ? 'veredicto menor' : 'veredicto' }, h('h3', {}, f.titulo), h('p', {}, junto(f.detalle))))
          : [h('p', { class: 'instruccion' }, 'No encontré nada raro en esta.')]),
        hilo(x, z, color, x.hallazgos[0]), cascada(x, { color, culpables: x.hallazgos[0]?.tramos }));
    };
    for (const x of orden.slice(0, LISTA)) {
      const r = x.tramos.find((t) => t.id === x.camino[0]?.tramo) ?? x.tramos[0]!;
      const raiz = x.tramos.find((t) => !t.padre) ?? r;
      const b = h('button', { type: 'button', 'aria-pressed': 'false', onclick: () => ver(x, b) },
        h('b', {}, `${raiz.servicio} ${raiz.nombre}`), h('span', {}, tiempo(x.total)), h('span', {}, x.hallazgos[0]?.titulo ?? 'Nada raro'));
      lista.append(h('li', {}, b));
    }
    propias.replaceChildren(h('p', { role: 'status' }, `${z.length} ${z.length === 1 ? 'traza' : 'trazas'}, ${raras} con algo que revisar.${z.length > LISTA ? ` Se listan las primeras ${LISTA}.` : ''}`), lista, detalle);
    ver(orden[0]!, lista.querySelector('button')!);
  } catch (e) {
    if (mio === turno) propias.replaceChildren(h('p', { class: 'fallo', role: 'alert' }, `No pude abrirlo: ${(e as Error).message}.`));
  }
}

const entrada = $('archivo') as HTMLInputElement, soltar = $('soltar');
entrada.addEventListener('change', () => { const f = entrada.files?.[0]; if (f) void abrirPropio(f); entrada.value = ''; });
soltar.addEventListener('dragover', (e) => { e.preventDefault(); soltar.classList.add('encima'); });
soltar.addEventListener('dragleave', () => soltar.classList.remove('encima'));
soltar.addEventListener('drop', (e) => { e.preventDefault(); soltar.classList.remove('encima'); const f = e.dataTransfer?.files[0]; if (f) void abrirPropio(f); });
