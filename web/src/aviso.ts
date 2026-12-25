import { h } from './dibujo.ts';

// Descargo que hay que aceptar antes de usar la herramienta. Si el texto cambia de fondo, se sube la versión y se vuelve a pedir.
const CLAVE = 'hilo:descargo:v1';
const leer = () => { try { return localStorage.getItem(CLAVE); } catch { return null; } };
const guardar = (v: string) => { try { localStorage.setItem(CLAVE, v); } catch { /* sin almacenamiento: se volverá a pedir */ } };

export function descargo(boton: HTMLElement) {
  let aceptado = leer();
  const caja = h('dialog', { class: 'descargo', 'aria-labelledby': 'descargo-titulo' });
  const pintar = () => {
    const casilla = h('input', { type: 'checkbox', onchange: () => { acepto.disabled = !casilla.checked; } });
    const acepto = h('button', { type: 'button', class: 'descargo__boton', disabled: true, onclick: () => {
      aceptado = new Date().toLocaleDateString('sv'); // AAAA-MM-DD en hora local
      guardar(aceptado);
      caja.close();
    } }, 'Acepto y continúo');
    const punto = (fuerte: string, resto: string) => h('li', {}, h('strong', {}, fuerte), ` ${resto}`);
    caja.replaceChildren(h('div', { class: 'descargo__cuerpo' },
      h('p', { class: 'descargo__etiqueta' }, 'Antes de usar Hilo'),
      h('h2', { id: 'descargo-titulo' }, 'Descargo de responsabilidad'),
      h('ul', { class: 'descargo__lista' },
        punto('Es una demostración y una herramienta de apoyo.', 'No sustituye el criterio de quien opera tus servicios.'),
        punto('Los resultados pueden no ser correctos ni coincidir con la realidad.', 'Hilo solo ve lo que tus servicios registraron, y puede señalar a quien no fue.'),
        punto('La tienda es de ejemplo.', 'El banco, los correos y las fallas son simulados. Los tiempos sí se midieron, en una sola computadora.'),
        punto('Tus trazas pueden traer datos personales.', 'La página no las envía a ningún lado, pero revisa antes de compartir una captura.'),
        punto('Confirma siempre', 'con los registros y métricas de cada servicio antes de cambiar algo en producción.'),
        punto('La usas bajo tu propia responsabilidad.', 'El autor no responde por pérdidas, daños ni decisiones tomadas con base en estos resultados. Se ofrece tal cual, sin garantía de ningún tipo.')),
      ...(aceptado
        ? [h('div', { class: 'descargo__acciones' }, h('p', { class: 'descargo__nota' }, `Lo aceptaste el ${aceptado}.`), h('button', { type: 'button', class: 'descargo__boton', onclick: () => caja.close() }, 'Cerrar'))]
        : [h('label', { class: 'descargo__casilla' }, casilla, h('span', {}, 'Entiendo que los resultados pueden no ser correctos ni coincidir con la realidad, y acepto usar Hilo bajo mi responsabilidad.')),
          h('div', { class: 'descargo__acciones' }, acepto),
          h('p', { class: 'descargo__nota' }, 'Tu aceptación solo se guarda en este navegador.')])));
  };
  caja.addEventListener('cancel', (e) => { if (!aceptado) e.preventDefault(); });
  // Chrome deja cerrar con Escape aunque se cancele el evento si aún no hubo clic: se vuelve a abrir.
  caja.addEventListener('close', () => { if (!aceptado) requestAnimationFrame(() => { if (!caja.open) caja.showModal(); }); });
  boton.addEventListener('click', () => { pintar(); caja.showModal(); });
  document.body.append(caja);
  pintar();
  if (!aceptado) caja.showModal();
}
