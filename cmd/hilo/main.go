// Hilo recibe trazas de OpenTelemetry, o las lee de un archivo, y dice qué hizo lenta o mala a cada petición.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/ChristianIvanDev/hilo/traza"
)

const uso = `Uso:
  hilo leer [-normal sanas.json] [-todas] archivo.json    explica las trazas de un archivo (OTLP, Tempo o Jaeger)
  hilo recibir [-direccion 127.0.0.1:4318] [-todas] [-guardar carpeta]
                                                          las recibe por OTLP/HTTP y las explica al llegar
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, uso)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "leer":
		err = leer(os.Args[2:], os.Stdout)
	case "recibir":
		err = recibir(os.Args[2:])
	default:
		fmt.Fprint(os.Stderr, uso)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "hilo:", err)
		os.Exit(1)
	}
}

func abrir(nombre string) ([]*traza.Traza, error) {
	f, err := os.Open(nombre)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return traza.Leer(f)
}

func leer(args []string, w io.Writer) error {
	o := flag.NewFlagSet("leer", flag.ExitOnError)
	sanas := o.String("normal", "", "archivo con peticiones sanas, para comparar")
	todas := o.Bool("todas", false, "muestra también las que no tienen nada raro")
	_ = o.Parse(args)
	if o.NArg() != 1 {
		return errors.New("falta el archivo de trazas")
	}
	z, err := abrir(o.Arg(0))
	if err != nil {
		return err
	}
	var s []*traza.Traza
	if *sanas != "" {
		if s, err = abrir(*sanas); err != nil {
			return err
		}
	}
	raras := 0
	for _, a := range traza.Analizar(z, s) {
		if len(a.Hallazgos) > 0 {
			raras++
		}
		if len(a.Hallazgos) > 0 || *todas {
			explicar(w, a.Traza, a.Hallazgos)
		}
	}
	fmt.Fprintf(w, "%d trazas, %d con algo que revisar.\n", len(z), raras)
	return nil
}

func explicar(w io.Writer, z *traza.Traza, h []traza.Hallazgo) {
	r := z.Raiz()
	fmt.Fprintf(w, "\n%s %s  %s  %s\n", r.Servicio, r.Nombre, time.Duration(r.Dura()).Round(100*time.Microsecond), z.ID)
	z.Dibujar(w)
	for i, x := range h {
		if i == 0 {
			fmt.Fprintf(w, "→ %s\n  %s\n", x.Titulo, x.Detalle)
		} else {
			fmt.Fprintf(w, "  También: %s\n", x.Titulo)
		}
	}
}

func recibir(args []string) error {
	o := flag.NewFlagSet("recibir", flag.ExitOnError)
	direccion := o.String("direccion", "127.0.0.1:4318", "dónde escuchar")
	todas := o.Bool("todas", false, "muestra también las que no tienen nada raro")
	carpeta := o.String("guardar", "", "carpeta donde dejar cada traza que se muestre")
	reposo := o.Duration("reposo", 3*time.Second, "cuánto esperar sin tramos nuevos para dar una traza por completa")
	_ = o.Parse(args)
	if *carpeta != "" {
		if err := os.MkdirAll(*carpeta, 0o750); err != nil {
			return err
		}
	}
	b := nuevoBuzon(*reposo)
	b.alTerminar = func(z *traza.Traza, h []traza.Hallazgo) {
		if len(h) == 0 && !*todas {
			return
		}
		explicar(os.Stdout, z, h)
		if *carpeta != "" {
			if err := guardar(*carpeta, z); err != nil {
				fmt.Fprintln(os.Stderr, "hilo:", err)
			}
		}
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	defer parar()
	oido, err := net.Listen("tcp", *direccion)
	if err != nil {
		return err
	}
	s := &http.Server{Handler: b, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	go b.revisar(ctx)
	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()
	fmt.Fprintf(os.Stderr, "Esperando trazas en http://%s/v1/traces\n", oido.Addr())
	if err := s.Serve(oido); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
