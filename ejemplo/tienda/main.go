// Los servicios en Go de la tienda de ejemplo: «tienda», «pagos» y «banco». Cada uno corre en su propio proceso.
//
// Las fallas se piden en la cabecera «baggage» (falla=lenta), que OpenTelemetry pasa de un servicio a otro, y solo con HILO_FALLAS=1.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/baggage"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	otrace "go.opentelemetry.io/otel/trace"
)

var (
	inventario = os.Getenv("INVENTARIO")
	pagos      = os.Getenv("PAGOS")
	banco      = os.Getenv("BANCO")
	avisos     = os.Getenv("AVISOS")
)

func falla(ctx context.Context) string {
	if os.Getenv("HILO_FALLAS") != "1" {
		return ""
	}
	return baggage.FromContext(ctx).Member("falla").Value()
}

type nombreDeLlamada struct{}

func nombrar(_ string, r *http.Request) string {
	if n, ok := r.Context().Value(nombreDeLlamada{}).(string); ok {
		return n
	}
	return r.Method + " " + r.URL.Path
}

func cliente(p propagation.TextMapPropagator) *http.Client {
	return &http.Client{Timeout: 10 * time.Second, Transport: otelhttp.NewTransport(http.DefaultTransport, otelhttp.WithSpanNameFormatter(nombrar), otelhttp.WithPropagators(p))}
}

var conHilo, sinHilo *http.Client

// llamar hace la petición y falla si no contestan bien.
func llamar(ctx context.Context, c *http.Client, metodo, url string, mandar, recibir any) error {
	cuerpo, err := json.Marshal(mandar)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, metodo, url, bytes.NewReader(cuerpo))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/json")
	res, err := c.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	datos, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("contestó %d", res.StatusCode)
	}
	if recibir == nil {
		return nil
	}
	return json.Unmarshal(datos, recibir)
}

type pedido struct {
	Articulos []int  `json:"articulos"`
	Correo    string `json:"correo"`
}

func contestar(w http.ResponseWriter, estado int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(estado)
	_ = json.NewEncoder(w).Encode(v)
}

func comprar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	traza := otrace.SpanContextFromContext(ctx).TraceID().String() // para que quien se queje pueda decir cuál fue
	var p pedido
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&p) != nil || len(p.Articulos) == 0 || len(p.Articulos) > 100 {
		contestar(w, 400, map[string]string{"error": "faltan los artículos"})
		return
	}
	importe, err := precios(ctx, p.Articulos)
	if err != nil {
		contestar(w, 502, map[string]string{"error": "no se pudo revisar el inventario", "traza": traza})
		return
	}
	c := conHilo
	if falla(ctx) == "hilo-roto" {
		c = sinHilo
	}
	var cobro struct{ Folio string }
	if err := llamar(ctx, c, "POST", pagos+"/cobros", map[string]int{"importe": importe}, &cobro); err != nil {
		contestar(w, 502, map[string]string{"error": "no se pudo cobrar", "traza": traza})
		return
	}
	if err := llamar(ctx, conHilo, "POST", avisos+"/avisos", map[string]string{"correo": p.Correo, "folio": cobro.Folio}, nil); err != nil {
		log.Print("aviso: ", err)
	}
	contestar(w, 201, map[string]any{"folio": cobro.Folio, "importe": importe, "traza": traza})
}

func precios(ctx context.Context, articulos []int) (int, error) {
	type existencia struct{ Precio int }
	suma := 0
	if falla(ctx) == "una-por-una" {
		ctx = context.WithValue(ctx, nombreDeLlamada{}, "GET /existencias/{articulo}")
		for _, a := range articulos {
			var e existencia
			if err := llamar(ctx, conHilo, "GET", fmt.Sprintf("%s/existencias/%d", inventario, a), nil, &e); err != nil {
				return 0, err
			}
			suma += e.Precio
		}
		return suma, nil
	}
	var es []existencia
	if err := llamar(ctx, conHilo, "POST", inventario+"/existencias", map[string][]int{"articulos": articulos}, &es); err != nil {
		return 0, err
	}
	for _, e := range es {
		suma += e.Precio
	}
	return suma, nil
}

func cobrar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if falla(ctx) == "ocupar" { // un cobro que no suelta su lugar
		otrace.SpanFromContext(ctx).SetAttributes(attribute.String("falla", "ocupar"))
		time.Sleep(700 * time.Millisecond)
		contestar(w, 201, map[string]string{"folio": "ocupado"})
		return
	}
	var err error
	for intento := range 3 {
		if intento > 0 {
			time.Sleep(time.Duration(intento) * 200 * time.Millisecond)
		}
		if err = llamar(ctx, conHilo, "POST", banco+"/cargos", map[string]int{"intento": intento}, nil); err == nil {
			contestar(w, 201, map[string]string{"folio": otrace.SpanContextFromContext(ctx).SpanID().String()})
			return
		}
		if falla(ctx) != "reintentos" {
			break
		}
	}
	contestar(w, 502, map[string]string{"error": err.Error()})
}

func cargar(w http.ResponseWriter, r *http.Request) {
	ctx, s := otel.Tracer("banco").Start(r.Context(), "autorizar cargo")
	defer s.End()
	var p struct{ Intento int }
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&p)
	time.Sleep(8 * time.Millisecond)
	switch {
	case falla(ctx) == "reintentos" && p.Intento < 2:
		http.Error(w, "saturado", http.StatusServiceUnavailable)
	case falla(ctx) == "banco-caido":
		err := errors.New("la tabla «cuentas» está bloqueada por el corte del día")
		s.RecordError(err)
		s.SetStatus(codes.Error, err.Error())
		http.Error(w, "error interno", http.StatusInternalServerError)
	default:
		contestar(w, 201, map[string]bool{"autorizado": true})
	}
}

// conLugares atiende solo a unos cuantos a la vez. Está antes de OpenTelemetry, así que la espera no aparece en ningún tramo.
func conLugares(n int, h http.Handler) http.Handler {
	lugares := make(chan struct{}, n)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lugares <- struct{}{}
		defer func() { <-lugares }()
		h.ServeHTTP(w, r)
	})
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("uso: tienda <tienda|pagos|banco> <dirección>")
	}
	servicio, direccion := os.Args[1], os.Args[2]
	ctx := context.Background()
	exp, err := otlptracehttp.New(ctx) // la dirección va en OTEL_EXPORTER_OTLP_ENDPOINT
	if err != nil {
		log.Fatal(err)
	}
	tp := trace.NewTracerProvider(trace.WithBatcher(exp, trace.WithBatchTimeout(300*time.Millisecond)), trace.WithResource(resource.NewSchemaless(attribute.String("service.name", servicio))))
	otel.SetTracerProvider(tp)
	todo := propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
	otel.SetTextMapPropagator(todo)
	conHilo, sinHilo = cliente(todo), cliente(propagation.NewCompositeTextMapPropagator())

	rutas := http.NewServeMux()
	rutas.HandleFunc("GET /salud", func(w http.ResponseWriter, _ *http.Request) {})
	poner := func(ruta string, f http.HandlerFunc) {
		rutas.Handle("POST "+ruta, otelhttp.NewHandler(f, "POST "+ruta))
	}
	switch servicio {
	case "tienda":
		poner("/pedidos", comprar)
	case "pagos":
		rutas.Handle("POST /cobros", conLugares(2, otelhttp.NewHandler(http.HandlerFunc(cobrar), "POST /cobros")))
	case "banco":
		poner("/cargos", cargar)
	default:
		log.Fatal("no conozco el servicio ", servicio)
	}
	s := &http.Server{Addr: direccion, Handler: rutas, ReadHeaderTimeout: 5 * time.Second}
	// Al cerrar la entrada estándar termina y manda lo pendiente. Funciona igual en Windows y en Linux.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		_ = s.Shutdown(ctx)
	}()
	if err := s.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	fin, cancelar := context.WithTimeout(ctx, 5*time.Second)
	defer cancelar()
	_ = tp.Shutdown(fin)
}
