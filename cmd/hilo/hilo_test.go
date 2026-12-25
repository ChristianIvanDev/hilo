package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	coleccion "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	comun "go.opentelemetry.io/proto/otlp/common/v1"
	recursos "go.opentelemetry.io/proto/otlp/resource/v1"
	tramos "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/ChristianIvanDev/hilo/traza"
)

func bloque(servicio string, s ...*tramos.Span) *tramos.ResourceSpans {
	return &tramos.ResourceSpans{
		Resource:   &recursos.Resource{Attributes: []*comun.KeyValue{{Key: "service.name", Value: &comun.AnyValue{Value: &comun.AnyValue_StringValue{StringValue: servicio}}}}},
		ScopeSpans: []*tramos.ScopeSpans{{Spans: s}},
	}
}

func tramo(traza, id, padre byte, nombre string, clase tramos.Span_SpanKind, de, a uint64) *tramos.Span {
	s := &tramos.Span{TraceId: bytes.Repeat([]byte{traza}, 16), SpanId: bytes.Repeat([]byte{id}, 8), Name: nombre, Kind: clase, StartTimeUnixNano: de * 1e6, EndTimeUnixNano: a * 1e6}
	if padre != 0 {
		s.ParentSpanId = bytes.Repeat([]byte{padre}, 8)
	}
	return s
}

func mandar(b http.Handler, tipo, codificado string, cuerpo []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/v1/traces", bytes.NewReader(cuerpo))
	r.Header.Set("Content-Type", tipo)
	r.Header.Set("Content-Encoding", codificado)
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w
}

func empacar(t *testing.T, rs ...*tramos.ResourceSpans) []byte {
	t.Helper()
	d, err := proto.Marshal(&coleccion.ExportTraceServiceRequest{ResourceSpans: rs})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func comprimir(d []byte) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write(d)
	_ = z.Close()
	return b.Bytes()
}

const servidor, cliente = tramos.Span_SPAN_KIND_SERVER, tramos.Span_SPAN_KIND_CLIENT

func TestJuntaLoQueLlegaPorPartesYLoExplica(t *testing.T) {
	carpeta := t.TempDir()
	var vistas []string
	b := nuevoBuzon(time.Second)
	b.alTerminar = func(z *traza.Traza, h []traza.Hallazgo) {
		vistas = append(vistas, fmt.Sprintf("%s %d %d", z.ID[:2], len(z.Tramos), len(h)))
		if err := guardar(carpeta, z); err != nil {
			t.Error(err)
		}
	}
	// Primero llega el servicio de abajo, en gzip; luego el de arriba.
	for _, d := range [][]byte{empacar(t, bloque("pagos", tramo(1, 2, 1, "cobro", servidor, 10, 900))), empacar(t, bloque("tienda", tramo(1, 1, 0, "pedido", servidor, 0, 950)))} {
		if w := mandar(b, "application/x-protobuf", "gzip", comprimir(d)); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	b.terminar(time.Now())
	if len(vistas) != 0 {
		t.Fatal("la cerró antes de tiempo", vistas)
	}
	b.terminar(time.Now().Add(2 * time.Second))
	if len(vistas) != 1 || vistas[0] != "01 2 1" || b.total != 0 || len(b.abiertas) != 0 {
		t.Fatal(vistas, b.total)
	}
	z, err := abrir(filepath.Join(carpeta, strings.Repeat("01", 16)+".json"))
	if err != nil || len(z[0].Tramos) != 2 {
		t.Fatal(z, err)
	}
}

func TestAprendeLoNormalAlVuelo(t *testing.T) {
	b := nuevoBuzon(time.Second)
	var ultimo []traza.Hallazgo
	b.alTerminar = func(_ *traza.Traza, h []traza.Hallazgo) { ultimo = h }
	pedir := func(id byte, dura uint64) {
		mandar(b, "application/x-protobuf", "", empacar(t, bloque("tienda", tramo(id, 1, 0, "pedido", servidor, 0, dura))))
		b.terminar(time.Now().Add(2 * time.Second))
	}
	pedir(1, 150)
	for i := range byte(12) {
		pedir(10+i, 20)
	}
	if len(ultimo) != 0 {
		t.Fatal(ultimo)
	}
	pedir(50, 150) // la primera vez esto era normal
	if len(ultimo) != 1 || !strings.Contains(ultimo[0].Detalle, "Lo normal son 20 ms") {
		t.Fatal(ultimo)
	}
}

func TestLoQueNoAcepta(t *testing.T) {
	b := nuevoBuzon(time.Second)
	sano := empacar(t, bloque("x", tramo(1, 1, 0, "a", servidor, 0, 1)))
	for nombre, c := range map[string]struct {
		tipo, codificado string
		cuerpo           []byte
		quiero           int
	}{
		"texto de un navegador": {"text/plain", "", []byte("{}"), 415},
		"protobuf dañado":       {"application/x-protobuf", "", []byte("hola"), 400},
		"json dañado":           {"application/json", "", []byte("{"), 400},
		"gzip dañado":           {"application/x-protobuf", "gzip", sano, 400},
		"muy grande":            {"application/x-protobuf", "", make([]byte, maxCuerpo+1), 413},
		"bomba de gzip":         {"application/x-protobuf", "gzip", comprimir(make([]byte, maxCuerpo*4)), 413},
	} {
		if w := mandar(b, c.tipo, c.codificado, c.cuerpo); w.Code != c.quiero {
			t.Errorf("%s: %d %s", nombre, w.Code, w.Body)
		}
	}
	var antes, despues runtime.MemStats
	bomba := comprimir(make([]byte, maxCuerpo*8))
	runtime.ReadMemStats(&antes)
	mandar(b, "application/x-protobuf", "gzip", bomba)
	runtime.ReadMemStats(&despues)
	if n := (despues.TotalAlloc - antes.TotalAlloc) >> 20; n > 100 {
		t.Errorf("la bomba ocupó %d MB", n)
	}
	b.total = maxAbiertas
	if w := mandar(b, "application/x-protobuf", "", sano); w.Code != 503 || w.Header().Get("Retry-After") == "" {
		t.Error("lleno:", w.Code)
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, httptest.NewRequest("GET", "/v1/traces", nil))
	if w.Code != 405 || w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error(w.Code, w.Header())
	}
}

func TestNoEscribeFueraDeLaCarpeta(t *testing.T) {
	z, err := traza.Leer(strings.NewReader(`{"resourceSpans":[{"scopeSpans":[{"spans":[{"traceId":"../../fuera","spanId":"01","name":"a","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := guardar(t.TempDir(), z[0]); err == nil {
		t.Error("la guardó")
	}
}

func TestRecibeVariosALaVez(t *testing.T) {
	b := nuevoBuzon(20 * time.Millisecond)
	hechas := make(chan int, 200)
	b.alTerminar = func(z *traza.Traza, _ []traza.Hallazgo) { hechas <- len(z.Tramos) }
	ctx, parar := context.WithCancel(context.Background())
	defer parar()
	go b.revisar(ctx)
	listos := make(chan struct{})
	for i := range byte(200) {
		d := empacar(t, bloque("tienda", tramo(i+1, 1, 0, "a", servidor, 0, 9), tramo(i+1, 2, 1, "b", cliente, 1, 8)))
		go func() { <-listos; mandar(b, "application/x-protobuf", "", d) }()
	}
	close(listos)
	for range 200 {
		select {
		case n := <-hechas:
			if n != 2 {
				t.Error("tramos:", n)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no terminaron")
		}
	}
}

func TestLeer(t *testing.T) {
	const casos = "../../web/public/casos/"
	var b bytes.Buffer
	if err := leer([]string{"-normal", casos + "sanas.json", casos + "pocos-lugares.json"}, &b); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"→ Pagos no alcanzaba a atender", "█", "1 trazas, 1 con algo que revisar."} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("falta %q en\n%s", s, b.String())
		}
	}
	malo := filepath.Join(t.TempDir(), "x.json")
	_ = os.WriteFile(malo, []byte("{}"), 0o600)
	for _, args := range [][]string{{}, {"no-existe.json"}, {malo}, {"-normal", malo, casos + "sanas.json"}} {
		if leer(args, &b) == nil {
			t.Error("aceptó", args)
		}
	}
}
