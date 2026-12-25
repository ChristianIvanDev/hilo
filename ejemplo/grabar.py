"""Levanta la tienda completa, provoca cada falla y guarda las trazas que llegaron.

Uso: python ejemplo/grabar.py <carpeta>
"""

import json
import os
import random
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from pathlib import Path

RAIZ = Path(__file__).parent.parent
SANAS = 20
FALLAS = ["consulta-lenta", "una-por-una", "reintentos", "pocos-lugares", "banco-caido", "aviso-perdido", "hilo-roto"]


def puertos_libres(nombres: list[str]) -> dict[str, int]:
    """Puertos distintos entre sí y fuera del rango que el sistema reparte a las conexiones que salen."""
    libres: list[int] = []
    for puerto in random.sample(range(20_000, 32_000), 500):
        with socket.socket() as s:
            try:
                s.bind(("127.0.0.1", puerto))
            except OSError:
                continue
        libres.append(puerto)
        if len(libres) == len(nombres):
            return dict(zip(nombres, libres, strict=True))
    raise SystemExit("no hay puertos libres")


def pedir(url: str, cuerpo: dict[str, object] | None = None, falla: str = "") -> tuple[int, dict[str, object]]:
    cabeceras = {"Content-Type": "application/json"} | ({"baggage": f"falla={falla}"} if falla else {})
    peticion = urllib.request.Request(url, json.dumps(cuerpo).encode() if cuerpo else None, cabeceras)
    try:
        with urllib.request.urlopen(peticion, timeout=20) as r:
            return r.status, json.loads(r.read() or b"{}")
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read())


def main() -> None:
    destino = Path(sys.argv[1])
    exe = ".exe" if os.name == "nt" else ""
    procesos: list[subprocess.Popen[bytes]] = []
    with tempfile.TemporaryDirectory() as t:
        temporal = Path(t)
        subprocess.run(["go", "build", "-o", str(temporal) + os.sep, "./cmd/hilo", "./ejemplo/tienda"], cwd=RAIZ, check=True)
        puertos = puertos_libres(["hilo", "tienda", "pagos", "banco", "inventario", "avisos"])
        url = {n: f"http://127.0.0.1:{p}" for n, p in puertos.items()}
        ambiente = {
            **os.environ,
            "HILO_FALLAS": "1",
            "PYTHONUTF8": "1",
            "OTEL_EXPORTER_OTLP_ENDPOINT": url["hilo"],
            **{n.upper(): u for n, u in url.items()},
        }

        def levantar(*orden: str) -> None:
            procesos.append(subprocess.Popen(orden, env=ambiente, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL))

        try:
            guardadas = temporal / "trazas"
            levantar(
                str(temporal / f"hilo{exe}"), "recibir", "-direccion", f"127.0.0.1:{puertos['hilo']}", "-todas", "-guardar", str(guardadas)
            )
            for n in ("tienda", "pagos", "banco"):
                levantar(str(temporal / f"tienda{exe}"), n, f"127.0.0.1:{puertos[n]}")
            for n in ("inventario", "avisos"):
                levantar(sys.executable, str(RAIZ / "ejemplo/almacen.py"), n, str(puertos[n]))
            for n in ("tienda", "pagos", "banco", "inventario", "avisos"):
                for _ in range(200):
                    if muertos := [str(p.args) for p in procesos if p.poll() is not None]:
                        raise SystemExit(f"se cerró al arrancar: {muertos}")
                    try:
                        pedir(url[n] + "/salud")
                        break
                    except (urllib.error.URLError, OSError):
                        time.sleep(0.2)
                else:
                    raise SystemExit(f"{n} no contestó")

            compra: dict[str, object] = {"articulos": list(range(1, 61)), "correo": "ana@example.com"}
            casos: dict[str, list[str]] = {"sanas": []}
            for i in range(SANAS + 3):
                estado, r = pedir(url["tienda"] + "/pedidos", compra)
                assert estado == 201, r
                if i >= 3:  # las primeras abren conexiones
                    casos["sanas"].append(str(r["traza"]))
            for falla in FALLAS:
                ocupantes = [
                    threading.Thread(target=pedir, args=(url["pagos"] + "/cobros", {"importe": 1}, "ocupar"))
                    for _ in range(2 if falla == "pocos-lugares" else 0)
                ]
                for o in ocupantes:
                    o.start()
                time.sleep(0.1)
                estado, r = pedir(url["tienda"] + "/pedidos", compra, falla)
                assert estado == (502 if falla == "banco-caido" else 201), (falla, estado, r)
                casos[falla] = [str(r["traza"])]
                for o in ocupantes:
                    o.join()
            limite = time.monotonic() + 30
            faltan = {t for ts in casos.values() for t in ts}
            while faltan := {t for t in faltan if not (guardadas / f"{t}.json").exists()}:
                if time.monotonic() > limite:
                    raise SystemExit(f"no llegaron: {faltan}")
                time.sleep(0.3)
            time.sleep(1)
        finally:
            for p in procesos[1:]:
                assert p.stdin
                p.stdin.close()
            for p in procesos[1:]:
                try:
                    p.wait(10)
                except subprocess.TimeoutExpired:
                    p.kill()
            procesos[0].kill()
            procesos[0].wait()

        # El hilo roto son dos trazas: la que hizo la tienda y la que empezó pagos por su lado.
        conocidas = {t for ts in casos.values() for t in ts}
        for archivo in guardadas.glob("*.json"):
            if archivo.stem not in conocidas and "ocupar" not in archivo.read_text("utf-8"):
                recursos = json.loads(archivo.read_text("utf-8"))["resourceSpans"]
                if {r["resource"]["attributes"][0]["value"]["stringValue"] for r in recursos} == {"pagos", "banco"}:
                    casos["hilo-roto"].append(archivo.stem)
        assert len(casos["hilo-roto"]) == 2, casos["hilo-roto"]
        destino.mkdir(parents=True, exist_ok=True)
        for nombre, trazas in casos.items():
            recursos = [r for t in trazas for r in json.loads((guardadas / f"{t}.json").read_text("utf-8"))["resourceSpans"]]
            (destino / f"{nombre}.json").write_text(
                json.dumps({"resourceSpans": recursos}, ensure_ascii=False) + "\n", "utf-8", newline="\n"
            )
            print(f"{nombre}: {len(trazas)}")
        shutil.rmtree(guardadas)


if __name__ == "__main__":
    main()
