"""Los servicios en Python de la tienda de ejemplo: «inventario» y «avisos». Cada uno corre en su propio proceso."""

import os
import sqlite3
import sys
import threading
import time

import uvicorn
from fastapi import BackgroundTasks, FastAPI, HTTPException
from opentelemetry import baggage, trace
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.trace import TracerProvider
from opentelemetry.sdk.trace.export import BatchSpanProcessor
from pydantic import BaseModel, Field

rastreador = trace.get_tracer("almacen")
MOVIMIENTOS = int(os.environ.get("MOVIMIENTOS", "2000000"))


def falla() -> object:
    return baggage.get_baggage("falla") if os.environ.get("HILO_FALLAS") == "1" else None


def crear_base() -> sqlite3.Connection:
    base = sqlite3.connect(":memory:", check_same_thread=False)
    serie = "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)"
    base.execute("CREATE TABLE articulos (id INTEGER PRIMARY KEY, precio INTEGER NOT NULL)")
    base.execute(f"{serie} INSERT INTO articulos SELECT i, 50 + i * 7 % 400 FROM n", (500,))
    base.execute("CREATE TABLE movimientos (articulo INTEGER NOT NULL, cantidad INTEGER NOT NULL)")
    base.execute(f"{serie} INSERT INTO movimientos SELECT 1 + i % 500, i % 9 - 3 FROM n", (MOVIMIENTOS,))
    base.execute("CREATE INDEX por_articulo ON movimientos (articulo, cantidad)")
    base.commit()
    return base


class Lista(BaseModel):
    articulos: list[int] = Field(min_length=1, max_length=100)


class Aviso(BaseModel):
    correo: str
    folio: str


def inventario() -> FastAPI:
    app = FastAPI()
    base = crear_base()
    candado = threading.Lock()

    def existencias(articulos: list[int]) -> list[dict[str, int]]:
        # Comparar como texto le impide a la base usar el índice, y lee la tabla completa.
        columna = "CAST(m.articulo AS TEXT)" if falla() == "consulta-lenta" else "m.articulo"
        valores = [str(a) for a in articulos] if falla() == "consulta-lenta" else articulos
        sql = (
            "SELECT a.id, a.precio, s.quedan FROM articulos a JOIN (SELECT m.articulo, sum(m.cantidad) AS quedan "
            f"FROM movimientos m WHERE {columna} IN ({', '.join('?' * len(articulos))}) GROUP BY m.articulo) s ON s.articulo = a.id"
        )
        with rastreador.start_as_current_span("SELECT movimientos", kind=trace.SpanKind.CLIENT) as tramo:
            tramo.set_attribute("db.system.name", "sqlite")
            tramo.set_attribute("db.query.text", f"SELECT … FROM movimientos m WHERE {columna} IN (…) GROUP BY m.articulo")
            with candado:
                filas = base.execute(sql, valores).fetchall()
        return [{"articulo": i, "precio": p, "quedan": q} for i, p, q in filas]

    @app.post("/existencias")
    def varias(lista: Lista) -> list[dict[str, int]]:
        return existencias(lista.articulos)

    @app.get("/existencias/{articulo}")
    def una(articulo: int) -> dict[str, int]:
        filas = existencias([articulo])
        if not filas:
            raise HTTPException(404, "no existe")
        return filas[0]

    return app


def avisos() -> FastAPI:
    app = FastAPI()

    def mandar(aviso: Aviso) -> None:
        plantilla = "Tu compra {numero} está lista" if falla() == "aviso-perdido" else "Tu compra {folio} está lista"
        with rastreador.start_as_current_span("mandar correo"):
            time.sleep(0.06)  # lo que tardaría el servidor de correo
            plantilla.format(**aviso.model_dump())

    @app.post("/avisos", status_code=202)
    def avisar(aviso: Aviso, despues: BackgroundTasks) -> dict[str, bool]:
        despues.add_task(mandar, aviso)
        return {"recibido": True}

    return app


def main() -> None:
    servicio, puerto = sys.argv[1], int(sys.argv[2])
    app = {"inventario": inventario, "avisos": avisos}[servicio]()

    @app.get("/salud")
    def salud() -> dict[str, bool]:
        return {"bien": True}

    proveedor = TracerProvider(resource=Resource({"service.name": servicio}))
    proveedor.add_span_processor(BatchSpanProcessor(OTLPSpanExporter(), schedule_delay_millis=300))
    trace.set_tracer_provider(proveedor)
    FastAPIInstrumentor.instrument_app(app, excluded_urls="salud", exclude_spans=["receive", "send"])
    servidor = uvicorn.Server(uvicorn.Config(app, host="127.0.0.1", port=puerto, log_level="critical"))

    def esperar_cierre() -> None:  # al cerrar la entrada estándar termina y manda lo pendiente
        sys.stdin.read()
        servidor.should_exit = True

    threading.Thread(target=esperar_cierre, daemon=True).start()
    servidor.run()
    proveedor.shutdown()


if __name__ == "__main__":
    main()
