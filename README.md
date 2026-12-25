# Hilo

Una petición pasa por varios servicios y tarda, o falla. Hilo lee sus trazas de OpenTelemetry y dice en cuál se atoró y por qué.

[Pruébalo en la página](https://christianivandev.github.io/hilo/): siete compras grabadas en una tienda de cinco servicios. Señalas al culpable y Hilo te dice si acertaste. También abre tus propios archivos, sin enviarlos a ningún lado.

![Una compra que insistió tres veces con el banco](docs/demo.png)

## Úsalo

```sh
go install github.com/ChristianIvanDev/hilo/cmd/hilo@latest

hilo leer trazas.json                      # OTLP, Tempo o Jaeger, en JSON
hilo leer -normal sanas.json lentas.json   # compara con peticiones sanas
hilo recibir                               # escucha en 127.0.0.1:4318 y explica lo que llega
```

Para `recibir`, tus servicios necesitan:

```sh
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318
OTEL_EXPORTER_OTLP_PROTOCOL=http/protobuf
```

Solo escribe las peticiones que tienen algo. Con diez sanas del mismo tipo aprende cuánto es lo normal.

```
→ Pagos no alcanzaba a atender
  Tienda llamó y pasaron 570 ms antes de que pagos empezara. Ya con la petición en la mano tardó 9.7 ms.
  La espera fue antes de entrar: conexiones o lugares ocupados, o la red.
```

## Qué encuentra

| | Qué vio |
|---|---|
| Trabajo lento | Un tramo que tardó por su cuenta más de lo normal |
| Repetidas | La misma llamada cinco veces o más, una tras otra |
| Reintentos | Una llamada que falla y se vuelve a hacer |
| Espera | El otro servicio tardó en empezar a atender |
| Error | Dónde nació, no quién lo repitió |
| Error callado | Falló algo después de contestar que todo salió bien |
| Hilo roto | Una llamada sin `traceparent`: el otro servicio empezó otra traza |

## Cómo decide

Recorre la petición del final al principio. En cada momento busca a quién estaba esperando y le apunta ese tiempo solo a ese. Las partes suman exactamente lo que tardó la petición, aunque haya trabajo en paralelo. Una prueba lo revisa con 5,000 trazas al azar.

El mismo código en Go corre en la terminal y, compilado a WebAssembly, en la página. Las decisiones están en [DECISIONES.md](DECISIONES.md).

## La tienda de ejemplo

`tienda`, `pagos` y `banco` están en Go; `inventario` y `avisos`, en Python con FastAPI. Cada uno corre en su propio proceso. Este comando los levanta, provoca cada falla y guarda lo que llegó:

```sh
python -m pip install -r ejemplo/requirements.txt
python ejemplo/grabar.py web/public/casos
```

## Límites

- Solo ve lo que tus servicios registraron. Si nadie instrumentó la espera, dice entre quiénes ocurrió, pero no la causa exacta.
- Si OpenTelemetry guarda solo una muestra, puede faltar la petición que buscas.
- `recibir` no pide contraseña. Déjalo en `127.0.0.1` y no lo uses como almacén: guarda en memoria solo lo que está por llegar.
- El banco, los correos y las fallas del ejemplo son simulados. Los tiempos sí se midieron, en una sola computadora.

## Pruebas

```sh
go test ./...
cd web && npm ci --ignore-scripts && npm run build && npm test && npm run pagina
```

En cada cambio, GitHub levanta los cinco servicios, vuelve a grabar las siete fallas y exige que Hilo encuentre a cada culpable.

Licencia MIT.
