# Decisiones

## El camino, y no el tramo más largo

El tramo más largo casi siempre es el primero, porque contiene a los demás. Restarle a cada uno lo que duran sus hijos tampoco sirve: con trabajo en paralelo se resta de más. Por eso se camina del final al principio y cada instante se le apunta a un solo tramo.

Lo que termina después de contestar no cuenta para el tiempo, porque nadie lo esperó. Sí se revisa si falló.

## Reglas fijas y en español

Cada regla mira una forma conocida de fallar y dice cuánto costó. Van primero las que explican más tiempo. Si la petición terminó en error, va primero dónde nació. Los límites (20 % para reglas, 30 % para trabajo lento) están en el código y no se ajustan solos: un aviso debe poder explicarse.

## Lo normal es la mediana

Se busca un culpable cuando la petición tarda al menos el doble de lo normal y 20 ms más. Sin peticiones sanas para comparar, desde 200 ms.

Un promedio se mueve con una sola petición lenta. La primera de cada servicio suele serlo, porque abre conexiones. Lo normal se compara por tipo de tramo: así se nota si cambió el inventario, aunque el banco siempre tarde más.

## Los relojes

Dos computadoras no tienen la misma hora. Si quien contesta aparece antes de que le preguntaran, su tramo se centra dentro de la llamada. En ese caso ya no se sabe cuánto fue de ida y cuánto de vuelta, así que se da solo el total.

## El hilo roto se une por hora, método y ruta

No hay un dato que una las dos trazas: justo ese se perdió. Se busca otra que empiece y termine dentro de la llamada, con el mismo método y la misma ruta. Con mucho tráfico podría señalar a la vecina equivocada; por eso el texto dice «a la misma hora».

## Fallas de verdad

Las trazas de la página no están escritas a mano. La consulta lenta lee dos millones de renglones porque un CAST le quita el índice, y la espera existe porque otros dos cobros ocupan los lugares. Las fallas viajan en `baggage`, la cabecera de OpenTelemetry para pasar datos entre servicios, y solo funcionan con `HILO_FALLAS=1`.

## El receptor

Escucha en 127.0.0.1, limita cada envío a 8 MB ya descomprimido y pone un tope a lo que guarda. Cuando se llena contesta 503 para que el servicio lo mande después. Rechaza los tipos de contenido que una página ajena podría mandar sin permiso. Antes de usar un identificador como nombre de archivo revisa que sea hexadecimal.
