export interface Caso { id: string; titulo: string; sintoma: string; arreglo: string }

export const CASOS: Caso[] = [
  { id: 'consulta-lenta', titulo: 'La que se pensó mucho', sintoma: 'La compra pasó, pero tardó varias veces más de lo normal.',
    arreglo: 'La consulta comparaba el artículo como texto, con CAST(m.articulo AS TEXT). Así la base no puede usar su índice y lee los dos millones de movimientos. Basta con comparar el número como número.' },
  { id: 'una-por-una', titulo: 'La de sesenta artículos', sintoma: 'Con pocos artículos va bien. Con sesenta en el carrito, se arrastra.',
    arreglo: 'La tienda preguntaba la existencia de cada artículo por separado. Mandar la lista completa en una sola llamada quita 59 viajes.' },
  { id: 'reintentos', titulo: 'La que insistió', sintoma: 'La compra pasó y nadie vio un error, pero tardó más de medio segundo.',
    arreglo: 'Los reintentos hicieron su trabajo. Lo que falta es enterarse: contar cuántos hay y avisar cuando el banco empiece a rechazar.' },
  { id: 'pocos-lugares', titulo: 'La de la fila', sintoma: 'La compra tardó, y el equipo de pagos jura que contestó en 10 milisegundos.',
    arreglo: 'Pagos solo atendía dos cobros a la vez, y otros dos ocupaban los lugares. Hay que darle más lugares o ponerle límite a los cobros largos.' },
  { id: 'banco-caido', titulo: 'La que no pasó', sintoma: 'La tienda contestó «no se pudo cobrar», un error 502.',
    arreglo: 'Cuatro tramos salen en error, pero tres solo repiten lo que les contestaron. El que importa es el de más abajo.' },
  { id: 'aviso-perdido', titulo: 'La del correo que nunca llegó', sintoma: 'La compra salió perfecta. El cliente dice que no recibió su correo.',
    arreglo: 'La plantilla del correo pedía «numero» y el dato se llama «folio». Falló después de contestar, cuando ya nadie estaba esperando. Ese trabajo necesita su propia alarma y poder repetirse.' },
  { id: 'hilo-roto', titulo: 'La que perdió el rastro', sintoma: 'El cobro se hizo, pero en la traza no hay nada de pagos ni del banco.',
    arreglo: 'Esa llamada usaba otro cliente HTTP, configurado sin la parte que manda la cabecera «traceparent». Todas las llamadas deben salir con el mismo.' },
];
