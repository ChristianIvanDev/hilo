package ejemplo

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/ChristianIvanDev/hilo/traza"
)

// Con HILO_CASOS se prueban las trazas recién grabadas en lugar de las del repositorio.
func leer(t *testing.T, caso string) []*traza.Traza {
	t.Helper()
	carpeta := os.Getenv("HILO_CASOS")
	if carpeta == "" {
		carpeta = "../web/public/casos"
	}
	f, err := os.Open(filepath.Join(carpeta, caso+".json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := traza.Leer(f)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestEncuentraAlCulpable(t *testing.T) {
	for caso, quiero := range map[string][2]string{
		"consulta-lenta": {"trabajo-lento", "inventario"},
		"una-por-una":    {"repetidas", "tienda"},
		"reintentos":     {"reintentos", "banco"},
		"pocos-lugares":  {"espera", "pagos"},
		"banco-caido":    {"error", "banco"},
		"aviso-perdido":  {"error-callado", "avisos"},
		"hilo-roto":      {"hilo-roto", "tienda"},
	} {
		var raras []traza.Hallazgo
		var tiempos []string
		for _, a := range traza.Analizar(leer(t, caso), leer(t, "sanas")) {
			tiempos = append(tiempos, fmt.Sprintf("%d ms, normal %d ms", a.Total/1e6, a.Normal/1e6))
			if len(a.Hallazgos) > 0 {
				raras = append(raras, a.Hallazgos[0])
			}
		}
		if len(raras) != 1 || raras[0].Regla != quiero[0] || raras[0].Servicio != quiero[1] {
			t.Errorf("%s (%v): %+v", caso, tiempos, raras)
		}
	}
}

func TestLasSanasNoTienenCulpable(t *testing.T) {
	z := leer(t, "sanas")
	if len(z) != 20 {
		t.Errorf("son %d", len(z))
	}
	for _, a := range traza.Analizar(z, nil) {
		if len(a.Hallazgos) > 0 {
			t.Errorf("%s: %+v", a.ID, a.Hallazgos)
		}
	}
}
