package traza

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxTramos evita que un archivo enorme se acabe la memoria.
const MaxTramos = 50_000

var ErrVacio = errors.New("no hay ninguna traza en el archivo")

// Conjunto junta tramos sueltos, en cualquier orden, y los separa por petición.
type Conjunto struct {
	orden  []string
	trazas map[string][]*Tramo
	total  int
}

func (c *Conjunto) Agregar(traza string, t *Tramo) error {
	if traza == "" || t.ID == "" {
		return errors.New("hay un tramo sin identificador")
	}
	// Fuera de estos límites no es una hora, y las cuentas se desbordarían.
	const anio = 366 * 24 * int64(time.Hour)
	if t.Inicio < 0 || t.Inicio > 200*anio || t.Fin < 0 || t.Fin-t.Inicio > anio || t.Inicio-t.Fin > anio {
		return fmt.Errorf("el tramo «%s» tiene una hora imposible", t.Nombre)
	}
	if c.total++; c.total > MaxTramos {
		return fmt.Errorf("son más de %d tramos; divide el archivo", MaxTramos)
	}
	if c.trazas == nil {
		c.trazas = map[string][]*Tramo{}
	}
	if _, ya := c.trazas[traza]; !ya {
		c.orden = append(c.orden, traza)
	}
	c.trazas[traza] = append(c.trazas[traza], t)
	return nil
}

// Trazas arma cada petición. Se llama una sola vez.
func (c *Conjunto) Trazas() []*Traza {
	var z []*Traza
	for _, id := range c.orden {
		z = append(z, armar(id, c.trazas[id]))
	}
	slices.SortStableFunc(z, func(a, b *Traza) int { return porInicio(a.raiz, b.raiz) })
	return z
}

// Leer acepta lo que exportan OpenTelemetry (OTLP en JSON, también una por renglón), Tempo y Jaeger.
func Leer(r io.Reader) ([]*Traza, error) {
	d := json.NewDecoder(r)
	var c Conjunto
	for {
		var doc documento
		err := d.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("no es un JSON de trazas válido: %w", err)
		}
		if doc.Trace != nil {
			doc.ResourceSpans = append(doc.ResourceSpans, doc.Trace.ResourceSpans...)
		}
		for _, rs := range append(doc.ResourceSpans, doc.Batches...) {
			if err := rs.pasar(&c); err != nil {
				return nil, err
			}
		}
		for _, j := range doc.Data {
			if err := j.pasar(&c); err != nil {
				return nil, err
			}
		}
	}
	if c.total == 0 {
		return nil, ErrVacio
	}
	return c.Trazas(), nil
}

type documento struct {
	ResourceSpans []recurso `json:"resourceSpans"`
	Batches       []recurso `json:"batches"`
	Trace         *struct {
		ResourceSpans []recurso `json:"resourceSpans"`
	} `json:"trace"`
	Data []jaeger `json:"data"`
}

type atributo struct {
	Key   string                     `json:"key"`
	Value map[string]json.RawMessage `json:"value"`
}

func datos(as []atributo) map[string]string {
	m := make(map[string]string, len(as))
	for _, a := range as {
		for _, v := range a.Value {
			m[a.Key] = texto(v)
		}
	}
	return m
}

// texto deja las cadenas sin comillas y lo demás como viene.
func texto(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

type recurso struct {
	Resource struct {
		Attributes []atributo `json:"attributes"`
	} `json:"resource"`
	ScopeSpans []struct {
		Spans []struct {
			TraceID           string          `json:"traceId"`
			SpanID            string          `json:"spanId"`
			ParentSpanID      string          `json:"parentSpanId"`
			Name              string          `json:"name"`
			Kind              json.RawMessage `json:"kind"`
			StartTimeUnixNano json.RawMessage `json:"startTimeUnixNano"`
			EndTimeUnixNano   json.RawMessage `json:"endTimeUnixNano"`
			Attributes        []atributo      `json:"attributes"`
			Events            []struct {
				Name       string     `json:"name"`
				Attributes []atributo `json:"attributes"`
			} `json:"events"`
			Status struct {
				Code    json.RawMessage `json:"code"`
				Message string          `json:"message"`
			} `json:"status"`
		} `json:"spans"`
	} `json:"scopeSpans"`
}

func (r recurso) pasar(c *Conjunto) error {
	servicio := cmpOr(datos(r.Resource.Attributes)["service.name"], "sin nombre")
	for _, ss := range r.ScopeSpans {
		for _, s := range ss.Spans {
			t := &Tramo{ID: ident(s.SpanID), Padre: ident(s.ParentSpanID), Nombre: s.Name, Servicio: servicio, Clase: clase(texto(s.Kind)), Datos: datos(s.Attributes)}
			var err error
			if t.Inicio, err = strconv.ParseInt(texto(s.StartTimeUnixNano), 10, 64); err != nil {
				return fmt.Errorf("el tramo «%s» no dice cuándo empezó", s.Name)
			}
			if t.Fin, err = strconv.ParseInt(texto(s.EndTimeUnixNano), 10, 64); err != nil {
				return fmt.Errorf("el tramo «%s» no dice cuándo terminó", s.Name)
			}
			code := texto(s.Status.Code)
			t.Error = code == "2" || code == "STATUS_CODE_ERROR"
			t.Mensaje = s.Status.Message
			for _, e := range s.Events {
				if e.Name == "exception" {
					t.Mensaje = cmpOr(t.Mensaje, datos(e.Attributes)["exception.message"])
				}
			}
			if err := c.Agregar(ident(s.TraceID), t); err != nil {
				return err
			}
		}
	}
	return nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ident pasa a hexadecimal los identificadores que Tempo entrega en base64.
func ident(s string) string {
	if _, err := hex.DecodeString(s); err == nil {
		s = strings.ToLower(s)
	} else if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		s = hex.EncodeToString(b)
	}
	if strings.Trim(s, "0") == "" { // puros ceros quiere decir «sin padre»
		return ""
	}
	return s
}

// Clase traduce el «span kind» de OpenTelemetry, por número o por nombre.
func clase(k string) string {
	switch strings.TrimPrefix(strings.ToUpper(k), "SPAN_KIND_") {
	case "2", "SERVER":
		return Servidor
	case "3", "CLIENT":
		return Cliente
	case "4", "PRODUCER":
		return Productor
	case "5", "CONSUMER":
		return Consumidor
	}
	return Interno
}

type jaeger struct {
	Spans []struct {
		TraceID       string `json:"traceID"`
		SpanID        string `json:"spanID"`
		OperationName string `json:"operationName"`
		References    []struct {
			RefType string `json:"refType"`
			SpanID  string `json:"spanID"`
			TraceID string `json:"traceID"`
		} `json:"references"`
		StartTime int64      `json:"startTime"`
		Duration  int64      `json:"duration"`
		Tags      []etiqueta `json:"tags"`
		ProcessID string     `json:"processID"`
	} `json:"spans"`
	Processes map[string]struct {
		ServiceName string `json:"serviceName"`
	} `json:"processes"`
}

type etiqueta struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

func (j jaeger) pasar(c *Conjunto) error {
	for _, s := range j.Spans {
		if tope := int64(1 << 53); s.StartTime < 0 || s.StartTime > tope || s.Duration < 0 || s.Duration > tope {
			return fmt.Errorf("el tramo «%s» tiene una hora imposible", s.OperationName)
		}
		t := &Tramo{ID: ident(s.SpanID), Nombre: s.OperationName, Servicio: cmpOr(j.Processes[s.ProcessID].ServiceName, "sin nombre"),
			Inicio: s.StartTime * 1000, Fin: (s.StartTime + s.Duration) * 1000, Datos: map[string]string{}}
		for _, r := range s.References {
			if r.RefType == "CHILD_OF" && r.TraceID == s.TraceID {
				t.Padre = ident(r.SpanID)
			}
		}
		for _, e := range s.Tags {
			t.Datos[e.Key] = texto(e.Value)
		}
		t.Clase = clase(t.Datos["span.kind"])
		t.Error = t.Datos["error"] == "true" || t.Datos["otel.status_code"] == "ERROR"
		t.Mensaje = t.Datos["otel.status_description"]
		if err := c.Agregar(ident(s.TraceID), t); err != nil {
			return err
		}
	}
	return nil
}
