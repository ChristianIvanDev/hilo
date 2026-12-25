// Package traza lee trazas de OpenTelemetry y Jaeger y busca en ellas qué hizo lenta o mala a una petición.
package traza

import (
	"cmp"
	"slices"
)

// Tramo es un pedazo del trabajo: un «span». Los tiempos van en nanosegundos.
type Tramo struct {
	ID       string            `json:"id"`
	Padre    string            `json:"padre,omitempty"`
	Nombre   string            `json:"nombre"`
	Servicio string            `json:"servicio"`
	Clase    string            `json:"clase"`
	Inicio   int64             `json:"inicio"`
	Fin      int64             `json:"fin"`
	Datos    map[string]string `json:"datos,omitempty"`
	Error    bool              `json:"error,omitempty"`
	Mensaje  string            `json:"mensaje,omitempty"`

	// Lo que sigue lo calcula este paquete.
	Nivel  int   `json:"nivel"`
	Propio int64 `json:"propio"`           // lo que la petición esperó por este tramo y no por otro
	Suelto bool  `json:"suelto,omitempty"` // su padre no llegó
	Ajuste int64 `json:"ajuste,omitempty"` // cuánto se movió porque los relojes no coincidían

	padre *Tramo
	hijos []*Tramo
}

const (
	Interno    = "interno"
	Servidor   = "servidor"
	Cliente    = "cliente"
	Productor  = "productor"
	Consumidor = "consumidor"
)

func (t *Tramo) Dura() int64 { return t.Fin - t.Inicio }

// Clave junta los tramos que hacen lo mismo en distintas peticiones.
func (t *Tramo) Clave() string { return t.Servicio + " · " + t.Nombre }

// Parte es un trozo del camino que determinó cuánto tardó la petición.
type Parte struct {
	Tramo string `json:"tramo"`
	De    int64  `json:"de"`
	A     int64  `json:"a"`
}

// Traza es una petición completa, con sus tramos en el orden en que se leen.
type Traza struct {
	ID     string   `json:"id"`
	Tramos []*Tramo `json:"tramos"`
	Camino []Parte  `json:"camino"`

	raiz *Tramo
}

// Raiz es el tramo donde empezó la petición.
func (z *Traza) Raiz() *Tramo { return z.raiz }

func porInicio(a, b *Tramo) int {
	return cmp.Or(cmp.Compare(a.Inicio, b.Inicio), cmp.Compare(b.Fin, a.Fin), cmp.Compare(a.ID, b.ID))
}

// armar une cada tramo con su padre, acomoda los relojes y calcula el camino.
func armar(id string, tramos []*Tramo) *Traza {
	porID := make(map[string]*Tramo, len(tramos))
	unicos := tramos[:0]
	for _, t := range tramos {
		if porID[t.ID] != nil { // quien exporta puede repetir un envío
			continue
		}
		t.Fin = max(t.Fin, t.Inicio)
		porID[t.ID] = t
		unicos = append(unicos, t)
	}
	slices.SortFunc(unicos, porInicio)
	z := &Traza{ID: id}
	var raices []*Tramo
	for _, t := range unicos {
		p := porID[t.Padre]
		if p == nil || p == t {
			t.Suelto = t.Padre != ""
			raices = append(raices, t)
			continue
		}
		t.padre = p
		p.hijos = append(p.hijos, t)
	}
	visto := make(map[*Tramo]bool, len(unicos))
	recorrer := func(raiz *Tramo) {
		pila := []*Tramo{raiz}
		for len(pila) > 0 {
			t := pila[len(pila)-1]
			pila = pila[:len(pila)-1]
			visto[t] = true
			z.Tramos = append(z.Tramos, t)
			for _, h := range t.hijos {
				h.mover(t.Ajuste)
				acomodar(t, h)
			}
			slices.SortFunc(t.hijos, porInicio)
			for _, h := range slices.Backward(t.hijos) {
				h.Nivel = t.Nivel + 1
				pila = append(pila, h)
			}
		}
	}
	for _, r := range raices {
		recorrer(r)
	}
	// Lo que quedó sin ver está en un ciclo: se corta en el primero que aparezca.
	for _, t := range unicos {
		if !visto[t] {
			t.padre.hijos = slices.DeleteFunc(t.padre.hijos, func(h *Tramo) bool { return h == t })
			t.padre, t.Suelto = nil, true
			raices = append(raices, t)
			recorrer(t)
		}
	}
	z.raiz = slices.MinFunc(raices, func(a, b *Tramo) int {
		if a.Suelto != b.Suelto {
			if a.Suelto {
				return 1
			}
			return -1
		}
		if a.Suelto { // sin principio, el más largo es el que mejor cuenta la historia
			return cmp.Compare(b.Dura(), a.Dura())
		}
		return porInicio(a, b)
	})
	z.trazarCamino()
	return z
}

// acomodar corrige el reloj de otra máquina: quien contesta no puede empezar antes que quien pregunta, ni acabar después.
func acomodar(p, h *Tramo) {
	if p.Clase != Cliente || h.Clase != Servidor || p.Servicio == h.Servicio || h.Dura() > p.Dura() {
		return
	}
	if h.Inicio >= p.Inicio && h.Fin <= p.Fin {
		return
	}
	h.mover(p.Inicio + (p.Dura()-h.Dura())/2 - h.Inicio)
}

func (t *Tramo) mover(cuanto int64) {
	t.Inicio += cuanto
	t.Fin += cuanto
	t.Ajuste += cuanto
}

// Los relojes de un mismo equipo no son exactos: un hijo puede asomarse un poco fuera de su padre.
const holgura = 1_000_000

// trazarCamino camina desde el final hacia atrás. En cada momento, la petición esperaba al último hijo que terminó.
// Las partes cubren la petición completa, sin huecos ni encimarse.
func (z *Traza) trazarCamino() {
	var visitar func(t *Tramo, desde, hasta int64)
	visitar = func(t *Tramo, desde, hasta int64) {
		agregar := func(de, a int64) {
			if a > de {
				t.Propio += a - de
				z.Camino = append(z.Camino, Parte{t.ID, de, a})
			}
		}
		hijos := slices.Clone(t.hijos)
		slices.SortFunc(hijos, func(a, b *Tramo) int { return cmp.Or(cmp.Compare(b.Fin, a.Fin), porInicio(a, b)) })
		for _, h := range hijos {
			de, a := max(h.Inicio, desde), min(h.Fin, hasta)
			if h.Fin > hasta+holgura || a <= de { // nadie lo esperó
				continue
			}
			agregar(a, hasta)
			visitar(h, de, a)
			hasta = de
		}
		agregar(desde, hasta)
	}
	visitar(z.raiz, z.raiz.Inicio, z.raiz.Fin)
	slices.Reverse(z.Camino)
}
