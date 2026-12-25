package traza

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"
)

// t escribe un tramo en milisegundos: id, padre, servicio, nombre, clase, inicio, fin.
func t(id, padre, servicio, nombre, clase string, de, a int64) *Tramo {
	return &Tramo{ID: id, Padre: padre, Servicio: servicio, Nombre: nombre, Clase: clase, Inicio: de * 1e6, Fin: a * 1e6, Datos: map[string]string{}}
}

func falla(x *Tramo, m string) *Tramo { x.Error, x.Mensaje = true, m; return x }

func con(x *Tramo, kv ...string) *Tramo {
	for i := 0; i < len(kv); i += 2 {
		x.Datos[kv[i]] = kv[i+1]
	}
	return x
}

func propio(z *Traza, id string) int64 {
	for _, x := range z.Tramos {
		if x.ID == id {
			return x.Propio / 1e6
		}
	}
	return -1
}

func igual[T any](tt *testing.T, que string, hay, quiero T) {
	tt.Helper()
	if !reflect.DeepEqual(hay, quiero) {
		tt.Errorf("%s: hay %v, quiero %v", que, hay, quiero)
	}
}

func reglas(h []Hallazgo) (v []string) {
	for _, x := range h {
		v = append(v, x.Regla+" "+x.Servicio)
	}
	return
}

func TestElCaminoCulpaAlQueSeEspero(tt *testing.T) {
	// b y c van en paralelo: solo cuenta la que terminó al último. d corre después de contestar.
	z := armar("z", []*Tramo{
		t("a", "", "tienda", "pedido", Servidor, 0, 100),
		t("b", "a", "tienda", "corta", Interno, 10, 40),
		t("c", "a", "tienda", "larga", Interno, 10, 70),
		t("d", "a", "tienda", "luego", Interno, 95, 300),
	})
	for id, quiero := range map[string]int64{"a": 40, "b": 0, "c": 60, "d": 0} {
		igual(tt, id, propio(z, id), quiero)
	}
}

func revisarCamino(tt *testing.T, z *Traza) {
	tt.Helper()
	cursor, suma := z.raiz.Inicio, int64(0)
	for _, p := range z.Camino {
		if p.De != cursor || p.A <= p.De {
			tt.Fatalf("el camino tiene un hueco o se encima en %d: %+v", cursor, p)
		}
		cursor, suma = p.A, suma+p.A-p.De
	}
	igual(tt, "final", cursor, z.raiz.Fin)
	var propios int64
	for _, x := range z.Tramos {
		if x.Propio < 0 || x.Propio > x.Dura() {
			tt.Fatalf("%s: propio %d de %d", x.ID, x.Propio, x.Dura())
		}
		propios += x.Propio
	}
	igual(tt, "suma de propios", propios, z.raiz.Dura())
	igual(tt, "suma de partes", suma, z.raiz.Dura())
}

func TestElCaminoSiempreCubreLaPeticion(tt *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	clases := []string{Interno, Servidor, Cliente}
	for range 5000 {
		n := 1 + r.IntN(30)
		var ts []*Tramo
		for i := range n {
			padre := ""
			if i > 0 {
				padre = fmt.Sprint(r.IntN(n + 1)) // puede no existir o formar un ciclo
			}
			de := r.Int64N(1000)
			ts = append(ts, t(fmt.Sprint(i), padre, fmt.Sprint("s", r.IntN(4)), fmt.Sprint("n", r.IntN(3)), clases[r.IntN(3)], de, de+r.Int64N(400)-20))
		}
		z := armar("z", ts)
		igual(tt, "tramos", len(z.Tramos), n)
		revisarCamino(tt, z)
		z.Buscar([]*Traza{z}, nil)
		z.Dibujar(&bytes.Buffer{})
	}
}

func TestRelojesQueNoCoinciden(tt *testing.T) {
	z := armar("z", []*Tramo{
		t("a", "", "tienda", "llamar", Cliente, 100, 200),
		t("b", "a", "pagos", "cobrar", Servidor, 5000, 5060),
		t("c", "b", "pagos", "guardar", Interno, 5010, 5050),
	})
	b, c := z.Tramos[1], z.Tramos[2]
	igual(tt, "b centrado", []int64{b.Inicio / 1e6, b.Fin / 1e6}, []int64{120, 180})
	igual(tt, "c se mueve con b", []int64{c.Inicio / 1e6, c.Fin / 1e6}, []int64{130, 170})
	revisarCamino(tt, z)
}

func TestUnaCadenaMuyHondaNoSeAtora(tt *testing.T) {
	var ts []*Tramo
	for i := range MaxTramos {
		x := t(fmt.Sprint(i), fmt.Sprint(i-1), fmt.Sprint("s", i/2), "n", []string{Cliente, Servidor}[i%2], int64(i%7), 5000+int64(i%3))
		x.Error = i%2 == 0
		ts = append(ts, x)
	}
	inicio := time.Now()
	z := armar("z", ts)
	z.Buscar([]*Traza{z}, nil)
	if d := time.Since(inicio); d > 5*time.Second {
		tt.Errorf("tardó %s", d)
	}
}

func casos() map[string]struct {
	tramos []*Tramo
	otras  [][]*Tramo
	quiero []string
} {
	type caso = struct {
		tramos []*Tramo
		otras  [][]*Tramo
		quiero []string
	}
	ruta := func(x *Tramo, r string) *Tramo { return con(x, "http.request.method", "POST", "url.path", r) }
	muchas := []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 320)}
	pocas := []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 320)}
	encimadas := []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 320)}
	for i := range int64(30) {
		muchas = append(muchas, t(fmt.Sprint("b", i), "a", "inventario", "existencia", Cliente, 10+i*10, 20+i*10))
		encimadas = append(encimadas, t(fmt.Sprint("b", i), "a", "inventario", "existencia", Cliente, 10+i, 280+i))
		if i < 4 {
			pocas = append(pocas, t(fmt.Sprint("b", i), "a", "inventario", "existencia", Cliente, 10+i*70, 80+i*70))
		}
	}
	return map[string]caso{
		"sana": {tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 90), t("b", "a", "pagos", "cobro", Interno, 5, 80)}},
		"trabajo": {tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 900), t("b", "a", "pagos", "cobro", Interno, 5, 800)},
			quiero: []string{"trabajo-lento pagos"}},
		"repartido":                    {tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 400), t("b", "a", "x", "1", Interno, 0, 100), t("c", "a", "x", "2", Interno, 100, 200), t("d", "a", "x", "3", Interno, 200, 300)}},
		"repetidas":                    {tramos: muchas, quiero: []string{"repetidas tienda"}},
		"pocas no cuentan":             {tramos: pocas},
		"en paralelo no son repetidas": {tramos: encimadas, quiero: []string{"trabajo-lento inventario"}},
		"reintentos": {tramos: []*Tramo{
			t("a", "", "pagos", "cobro", Servidor, 0, 700),
			falla(t("b", "a", "pagos", "banco", Cliente, 10, 20), "503"), falla(t("b2", "b", "banco", "cargo", Servidor, 12, 18), "503"),
			falla(t("c", "a", "pagos", "banco", Cliente, 220, 230), "503"),
			t("d", "a", "pagos", "banco", Cliente, 630, 640), t("d2", "d", "banco", "cargo", Servidor, 632, 638),
		}, quiero: []string{"reintentos banco"}},
		"reintentos que nunca sirven": {tramos: []*Tramo{
			falla(t("a", "", "pagos", "cobro", Servidor, 0, 700), ""),
			falla(t("b", "a", "pagos", "banco", Cliente, 10, 20), "503"),
			falla(t("c", "a", "pagos", "banco", Cliente, 600, 690), "sin fondos"),
		}, quiero: []string{"error pagos", "reintentos pagos"}},
		"espera": {tramos: []*Tramo{t("a", "", "tienda", "cobrar", Cliente, 0, 600), t("b", "a", "pagos", "cobro", Servidor, 560, 595)},
			quiero: []string{"espera pagos"}},
		"error": {tramos: []*Tramo{
			falla(t("a", "", "tienda", "pedido", Servidor, 0, 50), "502"), falla(t("b", "a", "pagos", "cobro", Servidor, 5, 45), "502"),
			falla(t("c", "b", "banco", "cargo", Servidor, 10, 40), "tabla bloqueada"),
		}, quiero: []string{"error banco"}},
		"error con un tramo sano en medio": {tramos: []*Tramo{
			falla(t("a", "", "tienda", "pedido", Servidor, 0, 50), "502"), t("b", "a", "pagos", "cobro", Servidor, 5, 45),
			falla(t("c", "b", "banco", "cargo", Servidor, 10, 40), "tabla bloqueada"),
		}, quiero: []string{"error banco"}},
		"error callado": {tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 50), falla(t("b", "a", "avisos", "correo", Interno, 45, 200), "falta el folio")},
			quiero: []string{"error-callado avisos"}},
		"hilo roto": {
			tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 50), con(t("b", "a", "tienda", "llamar", Cliente, 5, 45), "http.request.method", "POST", "url.full", "http://127.0.0.1:1/cobros?x=1")},
			otras:  [][]*Tramo{{ruta(t("o", "", "pagos", "cobro", Servidor, 10, 40), "/cobros")}}, quiero: []string{"hilo-roto tienda"}},
		"otra petición a la misma hora no es un hilo roto": {
			tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 50), con(t("b", "a", "tienda", "llamar", Cliente, 5, 45), "http.request.method", "POST", "url.full", "http://x/cobros")},
			otras:  [][]*Tramo{{ruta(t("o", "", "pagos", "cobro", Servidor, 10, 40), "/devoluciones")}, {ruta(t("o", "", "pagos", "cobro", Servidor, 10, 90), "/cobros")}}},
		"faltan tramos": {tramos: []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 50), t("b", "nunca", "pagos", "cobro", Servidor, 5, 45)},
			quiero: []string{"faltan-tramos pagos"}},
	}
}

func TestCadaReglaYSoloEsa(tt *testing.T) {
	for nombre, c := range casos() {
		z := armar("z", c.tramos)
		todas := []*Traza{z}
		for i, o := range c.otras {
			todas = append(todas, armar(fmt.Sprint("otra", i), o))
		}
		igual(tt, nombre, reglas(z.Buscar(todas, nil)), c.quiero)
	}
}

func TestLoNormalCambiaElVeredicto(tt *testing.T) {
	hacer := func(a, b int64) *Traza {
		return armar("z", []*Tramo{t("r", "", "tienda", "pedido", Servidor, 0, a+b), t("a", "r", "banco", "cargo", Interno, 0, a), t("b", "r", "inventario", "apartar", Interno, a, a+b)})
	}
	normal := Aprender([]*Traza{hacer(100, 4), hacer(101, 5), hacer(99, 6)})
	igual(tt, "normal", *normal, Normal{Total: 105e6, Propio: map[string]int64{"tienda · pedido": 0, "banco · cargo": 100e6, "inventario · apartar": 5e6}})
	igual(tt, "igual que siempre", len(hacer(110, 90).Buscar(nil, normal)), 0)
	igual(tt, "más del doble ya se explica", len(hacer(110, 150).Buscar(nil, normal)), 1)
	// El banco sigue siendo el más lento, pero lo que cambió fue el inventario.
	h := hacer(180, 160).Buscar(nil, normal)
	igual(tt, "culpable", reglas(h), []string{"trabajo-lento inventario"})
	if !strings.Contains(h[0].Detalle, "Lo normal son 5.0 ms") {
		tt.Error(h[0].Detalle)
	}
	igual(tt, "sin muestras", Aprender(nil), nil)
}

const otlp = `{"resourceSpans":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"tienda"}}]},"scopeSpans":[{"spans":[
{"traceId":"5B8EFFF798038103D269B633813FC60C","spanId":"EEE19B7EC3C1B174","parentSpanId":"","name":"pedido","kind":2,"startTimeUnixNano":"1000","endTimeUnixNano":"9000","status":{}},
{"traceId":"5b8efff798038103d269b633813fc60c","spanId":"eee19b7ec3c1b175","parentSpanId":"eee19b7ec3c1b174","name":"cobrar","kind":"SPAN_KIND_CLIENT","startTimeUnixNano":2000,"endTimeUnixNano":8000,
 "attributes":[{"key":"n","value":{"intValue":"7"}}],"events":[{"name":"exception","attributes":[{"key":"exception.message","value":{"stringValue":"no"}}]}],"status":{"code":2}}]}]}]}`

func TestLeeOTLP(tt *testing.T) {
	for nombre, texto := range map[string]string{"normal": otlp, "por renglones y repetido": otlp + "\n" + otlp, "tempo": strings.Replace(otlp, "resourceSpans", "batches", 1), "tempo 2": `{"trace":` + otlp + `}`} {
		z, err := Leer(strings.NewReader(texto))
		if err != nil || len(z) != 1 || len(z[0].Tramos) != 2 {
			tt.Fatalf("%s: %v %v", nombre, z, err)
		}
		b := z[0].Tramos[1]
		igual(tt, nombre, []any{b.Padre, b.Clase, b.Servicio, b.Inicio, b.Error, b.Mensaje, b.Datos["n"], b.Nivel}, []any{"eee19b7ec3c1b174", Cliente, "tienda", int64(2000), true, "no", "7", 1})
	}
}

func TestIdentificadoresDeTempo(tt *testing.T) {
	igual(tt, "base64", ident("7uGbfsPBsXQ="), "eee19b7ec3c1b174")
	igual(tt, "ceros", ident("0000000000000000"), "")
}

func TestLeeJaeger(tt *testing.T) {
	z, err := Leer(strings.NewReader(`{"data":[{"traceID":"ab","spans":[
{"traceID":"ab","spanID":"01","operationName":"pedido","references":[],"startTime":10,"duration":90,"tags":[{"key":"span.kind","type":"string","value":"server"}],"processID":"p1"},
{"traceID":"ab","spanID":"02","operationName":"cobrar","references":[{"refType":"CHILD_OF","traceID":"ab","spanID":"01"}],"startTime":20,"duration":50,"tags":[{"key":"error","type":"bool","value":true}],"processID":"p2"}],
"processes":{"p1":{"serviceName":"tienda"},"p2":{"serviceName":"pagos"}}}]}`))
	if err != nil {
		tt.Fatal(err)
	}
	b := z[0].Tramos[1]
	igual(tt, "jaeger", []any{b.Servicio, b.Padre, b.Inicio, b.Fin, b.Error, z[0].raiz.Clase}, []any{"pagos", "01", int64(20000), int64(70000), true, Servidor})
}

func TestArchivosQueNoSirven(tt *testing.T) {
	for _, s := range []string{"", "{}", "hola", "[1]", `{"resourceSpans":[]}`, `{"data":null}`, otlp[:200],
		strings.Replace(otlp, `"1000"`, `"ayer"`, 1), strings.Replace(otlp, `"1000"`, `"9000000000000000000"`, 1), strings.Replace(otlp, `"1000"`, `"-5"`, 1), strings.Replace(otlp, `"9000"`, `"5000000000000000000"`, 1), strings.Replace(otlp, `"EEE19B7EC3C1B174"`, `""`, 1)} {
		if z, err := Leer(strings.NewReader(s)); err == nil {
			tt.Errorf("aceptó %.30q: %v", s, z)
		}
	}
}

func TestHayUnTopeDeTramos(tt *testing.T) {
	var c Conjunto
	for i := range MaxTramos {
		if err := c.Agregar("z", t(fmt.Sprint(i+1), "", "a", "b", Interno, 0, 1)); err != nil {
			tt.Fatal(err)
		}
	}
	if c.Agregar("z", t("otro", "", "a", "b", Interno, 0, 1)) == nil {
		tt.Error("aceptó uno de más")
	}
}

func TestLoNormalSaleDelMismoArchivo(tt *testing.T) {
	contar := func(sanas int) (n int) {
		var z []*Traza
		for i := range sanas {
			z = append(z, armar(fmt.Sprint(i), []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 20)}))
		}
		z = append(z, armar("lenta", []*Tramo{t("a", "", "tienda", "pedido", Servidor, 0, 150)}))
		for _, a := range Analizar(z, nil) {
			n += len(a.Hallazgos)
		}
		return n
	}
	igual(tt, "con pocas no se atreve", contar(3), 0)
	igual(tt, "con doce sí", contar(12), 1)
}

func TestEscribirConservaLasHorasOriginales(tt *testing.T) {
	z := armar("ab", []*Tramo{t("01", "", "tienda", "llamar", Cliente, 100, 200), t("02", "01", "pagos", "cobrar", Servidor, 5000, 5060)})
	var b bytes.Buffer
	if err := Escribir(&b, []*Traza{z}); err != nil {
		tt.Fatal(err)
	}
	if !strings.Contains(b.String(), `"startTimeUnixNano":"5000000000"`) {
		tt.Error(b.String())
	}
}

func TestEscribirYLeerDaLoMismo(tt *testing.T) {
	for nombre, c := range casos() {
		for i, x := range c.tramos {
			x.ID = fmt.Sprintf("%016x", i+1)
		}
		for i, x := range c.tramos {
			if x.Padre = ""; i > 0 {
				x.Padre = c.tramos[(i-1)/2].ID
			}
		}
		z := armar("ab", c.tramos)
		var b bytes.Buffer
		if err := Escribir(&b, []*Traza{z}); err != nil {
			tt.Fatal(err)
		}
		otra, err := Leer(&b)
		if err != nil {
			tt.Fatal(err)
		}
		igual(tt, nombre, reglas(otra[0].Buscar(nil, nil)), reglas(z.Buscar(nil, nil)))
		igual(tt, nombre, otra[0].Camino, z.Camino)
	}
}

func FuzzLeer(f *testing.F) {
	f.Add(otlp)
	f.Add(`{"data":[{"spans":[{"traceID":"a","spanID":"b","startTime":1,"duration":-5}]}]}`)
	f.Fuzz(func(tt *testing.T, s string) {
		z, err := Leer(strings.NewReader(s))
		if err != nil {
			return
		}
		for _, x := range z {
			x.Buscar(z, Aprender(z))
			x.Dibujar(&bytes.Buffer{})
		}
	})
}
