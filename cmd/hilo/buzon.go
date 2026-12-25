package main

import (
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	coleccion "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	comun "go.opentelemetry.io/proto/otlp/common/v1"
	tramos "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/ChristianIvanDev/hilo/traza"
)

const (
	maxCuerpo   = 8 << 20
	maxAbiertas = 200_000 // tramos en espera
	maxSanas    = 50
	maxVecinas  = 500
)

type abierta struct {
	conjunto traza.Conjunto
	tramos   int
	ultimo   time.Time
}

// buzon junta los tramos de cada petición, que llegan por separado, y la explica cuando dejan de llegar.
type buzon struct {
	reposo     time.Duration
	alTerminar func(*traza.Traza, []traza.Hallazgo)

	llave    sync.Mutex
	abiertas map[string]*abierta
	total    int

	// Solo las usa revisar.
	sanas   map[string][]*traza.Traza
	vecinas []*traza.Traza
}

func nuevoBuzon(reposo time.Duration) *buzon {
	return &buzon{reposo: reposo, abiertas: map[string]*abierta{}, sanas: map[string][]*traza.Traza{}}
}

func (b *buzon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/v1/traces" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "usa POST", http.StatusMethodNotAllowed)
		return
	}
	// Un navegador no puede mandar estos tipos a otro sitio sin permiso, y aquí no se da.
	tipo, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if tipo != "application/x-protobuf" && tipo != "application/json" {
		http.Error(w, "usa application/x-protobuf o application/json", http.StatusUnsupportedMediaType)
		return
	}
	var cuerpo io.Reader = http.MaxBytesReader(w, r.Body, maxCuerpo)
	if r.Header.Get("Content-Encoding") == "gzip" {
		z, err := gzip.NewReader(cuerpo)
		if err != nil {
			http.Error(w, "gzip dañado", http.StatusBadRequest)
			return
		}
		cuerpo = z
	}
	datos, err := io.ReadAll(io.LimitReader(cuerpo, maxCuerpo+1))
	if err != nil || len(datos) > maxCuerpo {
		http.Error(w, "el envío es muy grande o llegó incompleto", http.StatusRequestEntityTooLarge)
		return
	}
	nuevos := map[string][]*traza.Tramo{}
	if tipo == "application/json" {
		z, err := traza.Leer(strings.NewReader(string(datos)))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		for _, x := range z {
			for _, t := range x.Tramos {
				nuevos[x.ID] = append(nuevos[x.ID], &traza.Tramo{ID: t.ID, Padre: t.Padre, Nombre: t.Nombre, Servicio: t.Servicio, Clase: t.Clase,
					Inicio: t.Inicio - t.Ajuste, Fin: t.Fin - t.Ajuste, Datos: t.Datos, Error: t.Error, Mensaje: t.Mensaje})
			}
		}
	} else {
		var p coleccion.ExportTraceServiceRequest
		if err := proto.Unmarshal(datos, &p); err != nil {
			http.Error(w, "protobuf dañado", http.StatusBadRequest)
			return
		}
		desdeProto(&p, nuevos)
	}
	if !b.recibir(nuevos) {
		w.Header().Set("Retry-After", "5")
		http.Error(w, "hay demasiados tramos en espera", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", tipo)
	if tipo == "application/json" {
		_ = json.NewEncoder(w).Encode(struct{}{})
	}
}

func (b *buzon) recibir(nuevos map[string][]*traza.Tramo) bool {
	b.llave.Lock()
	defer b.llave.Unlock()
	cuantos := 0
	for _, ts := range nuevos {
		cuantos += len(ts)
	}
	if b.total+cuantos > maxAbiertas {
		return false
	}
	for id, ts := range nuevos {
		a := b.abiertas[id]
		if a == nil {
			a = &abierta{}
			b.abiertas[id] = a
		}
		for _, t := range ts {
			if a.conjunto.Agregar(id, t) == nil {
				a.tramos++
				b.total++
			}
		}
		a.ultimo = time.Now()
	}
	return true
}

func (b *buzon) revisar(ctx context.Context) {
	reloj := time.NewTicker(max(b.reposo/4, 10*time.Millisecond))
	defer reloj.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ahora := <-reloj.C:
			b.terminar(ahora)
		}
	}
}

// terminar cierra las trazas que ya no reciben nada. Primero arma todas, porque una puede ser el pedazo que le falta a otra.
func (b *buzon) terminar(ahora time.Time) {
	b.llave.Lock()
	var listas []*abierta
	for id, a := range b.abiertas {
		if ahora.Sub(a.ultimo) >= b.reposo {
			listas = append(listas, a)
			b.total -= a.tramos
			delete(b.abiertas, id)
		}
	}
	b.llave.Unlock()
	var z []*traza.Traza
	for _, a := range listas {
		z = append(z, a.conjunto.Trazas()...)
	}
	b.vecinas = append(b.vecinas, z...)
	b.vecinas = b.vecinas[max(0, len(b.vecinas)-maxVecinas):]
	for _, x := range z {
		tipo := x.Raiz().Clave()
		var normal *traza.Normal
		if sanas := b.sanas[tipo]; len(sanas) >= traza.MinSanas {
			normal = traza.Aprender(sanas)
		}
		h := x.Buscar(b.vecinas, normal)
		if len(h) == 0 && (len(b.sanas) < 1000 || b.sanas[tipo] != nil) {
			s := append(b.sanas[tipo], x)
			b.sanas[tipo] = s[max(0, len(s)-maxSanas):]
		}
		b.alTerminar(x, h)
	}
}

func guardar(carpeta string, z *traza.Traza) error {
	if _, err := hex.DecodeString(z.ID); err != nil { // el identificador viene de fuera y va en el nombre del archivo
		return fmt.Errorf("la traza %q no se guardó: su identificador no es hexadecimal", z.ID)
	}
	f, err := os.Create(filepath.Join(carpeta, z.ID+".json"))
	if err != nil {
		return err
	}
	if err := traza.Escribir(f, []*traza.Traza{z}); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

var clases = map[tramos.Span_SpanKind]string{
	tramos.Span_SPAN_KIND_SERVER: traza.Servidor, tramos.Span_SPAN_KIND_CLIENT: traza.Cliente,
	tramos.Span_SPAN_KIND_PRODUCER: traza.Productor, tramos.Span_SPAN_KIND_CONSUMER: traza.Consumidor,
}

func valor(v *comun.AnyValue) string {
	switch x := v.GetValue().(type) {
	case *comun.AnyValue_StringValue:
		return x.StringValue
	case *comun.AnyValue_IntValue:
		return fmt.Sprint(x.IntValue)
	case *comun.AnyValue_DoubleValue:
		return fmt.Sprint(x.DoubleValue)
	case *comun.AnyValue_BoolValue:
		return fmt.Sprint(x.BoolValue)
	case nil:
		return ""
	}
	return v.String()
}

func datosDe(as []*comun.KeyValue) map[string]string {
	m := make(map[string]string, len(as))
	for _, a := range as {
		m[a.GetKey()] = valor(a.GetValue())
	}
	return m
}

func desdeProto(p *coleccion.ExportTraceServiceRequest, nuevos map[string][]*traza.Tramo) {
	for _, rs := range p.GetResourceSpans() {
		servicio := datosDe(rs.GetResource().GetAttributes())["service.name"]
		if servicio == "" {
			servicio = "sin nombre"
		}
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				clase := clases[s.GetKind()]
				if clase == "" {
					clase = traza.Interno
				}
				t := &traza.Tramo{
					ID: hex.EncodeToString(s.GetSpanId()), Padre: hex.EncodeToString(s.GetParentSpanId()), Nombre: s.GetName(), Servicio: servicio, Clase: clase,
					Inicio: int64(s.GetStartTimeUnixNano()), Fin: int64(s.GetEndTimeUnixNano()), Datos: datosDe(s.GetAttributes()),
					Error: s.GetStatus().GetCode() == tramos.Status_STATUS_CODE_ERROR, Mensaje: s.GetStatus().GetMessage(),
				}
				for _, e := range s.GetEvents() {
					if e.GetName() == "exception" && t.Mensaje == "" {
						t.Mensaje = datosDe(e.GetAttributes())["exception.message"]
					}
				}
				id := hex.EncodeToString(s.GetTraceId())
				nuevos[id] = append(nuevos[id], t)
			}
		}
	}
}
