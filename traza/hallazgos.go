package traza

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Hallazgo es una explicación posible, con lo que le costó a la petición.
type Hallazgo struct {
	Regla    string   `json:"regla"`
	Servicio string   `json:"servicio"`
	Titulo   string   `json:"titulo"`
	Detalle  string   `json:"detalle"`
	Costo    int64    `json:"costo"`
	Tramos   []string `json:"tramos"`
}

// Normal es lo que cada tipo de tramo suele costarle a una petición sana.
type Normal struct {
	Total  int64
	Propio map[string]int64
}

// Lento es desde cuándo se busca una explicación si no hay con qué comparar.
const Lento = int64(200 * time.Millisecond)

// Aprender saca lo normal de varias peticiones sanas: la mediana de cada tipo de tramo.
func Aprender(sanas []*Traza) *Normal {
	if len(sanas) == 0 {
		return nil
	}
	n := &Normal{Propio: map[string]int64{}}
	var totales []int64
	propios := map[string][]int64{}
	for _, z := range sanas {
		totales = append(totales, z.raiz.Dura())
		for k, v := range z.propios() {
			propios[k] = append(propios[k], v)
		}
	}
	for k, v := range propios {
		n.Propio[k] = mediana(v)
	}
	n.Total = mediana(totales)
	return n
}

func mediana(v []int64) int64 {
	slices.Sort(v)
	return v[len(v)/2]
}

func (z *Traza) propios() map[string]int64 {
	m := map[string]int64{}
	for _, t := range z.Tramos {
		m[t.Clave()] += t.Propio
	}
	return m
}

func ms(n int64) string {
	switch d := time.Duration(n); {
	case d >= time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d >= 10*time.Millisecond:
		return fmt.Sprintf("%d ms", d.Round(time.Millisecond).Milliseconds())
	default:
		return fmt.Sprintf("%.1f ms", float64(d)/1e6)
	}
}

// Buscar explica una petición. «todas» son las demás trazas que llegaron con ella y «normal» puede ser nil.
// El primer hallazgo es el principal sospechoso. Una petición sana no da ninguno.
func (z *Traza) Buscar(todas []*Traza, normal *Normal) []Hallazgo {
	var h []Hallazgo
	total := z.raiz.Dura()
	lenta := total >= Lento
	if normal != nil {
		lenta = total >= 3*normal.Total && total-normal.Total >= int64(20*time.Millisecond)
	}
	explicados := map[*Tramo]bool{}
	if lenta {
		h = append(h, z.reintentos(explicados)...)
		h = append(h, z.repetidas(explicados)...)
		h = append(h, z.esperas(explicados)...)
	}
	h = append(h, z.rotos(todas, explicados)...)
	if lenta {
		h = append(h, z.trabajo(normal, explicados)...)
	}
	slices.SortStableFunc(h, func(a, b Hallazgo) int { return cmp.Compare(b.Costo, a.Costo) })
	// Si la petición falló, lo primero es dónde nació el error. Si terminó bien, va al final, salvo que no haya otra cosa.
	errores := z.errores(explicados)
	if z.raiz.Error {
		return append(errores, h...)
	}
	return append(h, errores...)
}

func ids(ts []*Tramo) []string {
	var v []string
	for _, t := range ts {
		v = append(v, t.ID)
	}
	return v
}

// grupos junta a los hermanos que hacen lo mismo.
func grupos(t *Tramo) [][]*Tramo {
	var orden []string
	m := map[string][]*Tramo{}
	for _, h := range t.hijos {
		k := h.Clave() + "|" + h.Clase
		if m[k] == nil {
			orden = append(orden, k)
		}
		m[k] = append(m[k], h)
	}
	var g [][]*Tramo
	for _, k := range orden {
		if len(m[k]) > 1 {
			g = append(g, m[k])
		}
	}
	return g
}

func descendientes(t *Tramo, f func(*Tramo)) {
	pila := []*Tramo{t}
	for len(pila) > 0 {
		t := pila[len(pila)-1]
		pila = append(pila[:len(pila)-1], t.hijos...)
		f(t)
	}
}

// reintentos: la misma llamada falla y se vuelve a hacer.
func (z *Traza) reintentos(explicados map[*Tramo]bool) []Hallazgo {
	var h []Hallazgo
	for _, p := range z.Tramos {
		for _, g := range grupos(p) {
			fallas := 0
			for i, t := range g[:len(g)-1] {
				if t.Error && g[i+1].Inicio >= t.Fin-holgura {
					fallas++
				}
			}
			costo := g[len(g)-1].Inicio - g[0].Inicio
			if fallas == 0 || costo*5 < z.raiz.Dura() {
				continue
			}
			ultimo := g[len(g)-1]
			final := "La última sí funcionó."
			if ultimo.Error {
				final = "Ninguna funcionó."
			}
			h = append(h, Hallazgo{
				Regla: "reintentos", Servicio: destino(ultimo), Costo: costo, Tramos: ids(g),
				Titulo:  fmt.Sprintf("%s falló y %s insistió", mayuscula(destino(ultimo)), p.Servicio),
				Detalle: fmt.Sprintf("«%s» se intentó %d veces. Entre fallas y esperas se fueron %s. %s", ultimo.Nombre, len(g), ms(costo), final),
			})
			for _, t := range g {
				descendientes(t, func(d *Tramo) {
					if !ultimo.Error || t != ultimo {
						explicados[d] = true
					}
				})
			}
			explicados[p] = true // el tiempo propio del padre es la pausa entre intentos
		}
	}
	return h
}

// repetidas: muchas llamadas iguales, una tras otra, que podían ser una sola.
func (z *Traza) repetidas(explicados map[*Tramo]bool) []Hallazgo {
	const muchas = 5
	var h []Hallazgo
	for _, p := range z.Tramos {
		for _, g := range grupos(p) {
			if len(g) < muchas || explicados[g[0]] {
				continue
			}
			var suma, mayor int64
			seguidas := 1
			for i, t := range g {
				if i > 0 && t.Inicio >= g[i-1].Fin-holgura/100 {
					seguidas++
				}
				suma += t.Dura()
				mayor = max(mayor, t.Dura())
			}
			costo := suma - mayor
			if seguidas*10 < len(g)*9 || costo*5 < z.raiz.Dura() {
				continue
			}
			h = append(h, Hallazgo{
				Regla: "repetidas", Servicio: p.Servicio, Costo: costo, Tramos: ids(g),
				Titulo:  fmt.Sprintf("%s hizo %d veces lo mismo", mayuscula(p.Servicio), len(g)),
				Detalle: fmt.Sprintf("«%s» corrió %d veces, una tras otra. Cada una es rápida, pero juntas suman %s. Pídelo todo de una vez.", g[0].Nombre, len(g), ms(suma)),
			})
			for _, t := range g {
				descendientes(t, func(d *Tramo) { explicados[d] = true })
			}
			explicados[p] = true
		}
	}
	return h
}

// esperas: la llamada salió, pero el otro servicio tardó en empezar a atenderla.
func (z *Traza) esperas(explicados map[*Tramo]bool) []Hallazgo {
	var h []Hallazgo
	for _, c := range z.Tramos {
		if c.Clase != Cliente || c.Propio == 0 || explicados[c] || len(c.hijos) != 1 {
			continue
		}
		s := c.hijos[0]
		if s.Clase != Servidor || s.Servicio == c.Servicio {
			continue
		}
		espera := s.Inicio - c.Inicio
		if s.Ajuste != 0 { // con los relojes movidos solo se sabe el total
			espera = c.Propio
		}
		if espera*5 < z.raiz.Dura() {
			continue
		}
		explicados[c] = true
		h = append(h, Hallazgo{
			Regla: "espera", Servicio: s.Servicio, Costo: espera, Tramos: []string{c.ID, s.ID},
			Titulo:  fmt.Sprintf("%s no alcanzaba a atender", mayuscula(s.Servicio)),
			Detalle: fmt.Sprintf("%s llamó y pasaron %s antes de que %s empezara. Ya con la petición en la mano tardó %s. La espera fue antes de entrar: conexiones o lugares ocupados, o la red.", mayuscula(c.Servicio), ms(espera), s.Servicio, ms(s.Dura())),
		})
	}
	return h
}

func destino(t *Tramo) string {
	for _, h := range t.hijos {
		if h.Servicio != t.Servicio {
			return h.Servicio
		}
	}
	for _, k := range []string{"service.peer.name", "peer.service", "server.address", "net.peer.name", "http.host"} {
		if v := t.Datos[k]; v != "" {
			return v
		}
	}
	return t.Servicio
}

// rotos: el otro servicio sí recibió la llamada, pero empezó una traza nueva.
func (z *Traza) rotos(todas []*Traza, explicados map[*Tramo]bool) []Hallazgo {
	var h []Hallazgo
	for _, c := range z.Tramos {
		if c.Clase != Cliente || len(c.hijos) > 0 {
			continue
		}
		for _, otra := range todas {
			r := otra.raiz
			if otra == z || r.Clase != Servidor || r.Servicio == c.Servicio || r.Inicio < c.Inicio-holgura || r.Fin > c.Fin+holgura || !mismaLlamada(c, r) {
				continue
			}
			explicados[c] = true
			h = append(h, Hallazgo{
				Regla: "hilo-roto", Servicio: c.Servicio, Costo: c.Propio, Tramos: []string{c.ID},
				Titulo:  fmt.Sprintf("El hilo se corta entre %s y %s", c.Servicio, r.Servicio),
				Detalle: fmt.Sprintf("%s llamó sin pasar la cabecera «traceparent». %s sí trabajó: sus tramos están en otra traza, %s, que empezó a la misma hora y tardó %s.", mayuscula(c.Servicio), mayuscula(r.Servicio), recortar(otra.ID), ms(r.Dura())),
			})
			break
		}
	}
	for _, t := range z.Tramos {
		if t.Suelto && t != z.raiz {
			h = append(h, Hallazgo{
				Regla: "faltan-tramos", Servicio: t.Servicio, Tramos: []string{t.ID},
				Titulo:  "Falta un pedazo del hilo",
				Detalle: fmt.Sprintf("«%s», de %s, dice venir de un tramo que no llegó. Puede haberse perdido al enviarse o seguir abierto.", t.Nombre, t.Servicio),
			})
			break
		}
	}
	return h
}

// mismaLlamada compara método y ruta para no unir dos peticiones que solo coincidieron en la hora.
func mismaLlamada(c, s *Tramo) bool {
	metodo := func(t *Tramo) string { return cmpOr(t.Datos["http.request.method"], t.Datos["http.method"]) }
	ruta := func(t *Tramo) string {
		r := cmpOr(cmpOr(t.Datos["url.path"], t.Datos["http.target"]), cmpOr(t.Datos["url.full"], t.Datos["http.url"]))
		if _, resto, hay := strings.Cut(r, "://"); hay {
			_, r, _ = strings.Cut(resto, "/")
			r = "/" + r
		}
		r, _, _ = strings.Cut(r, "?")
		return r
	}
	return metodo(c) != "" && metodo(c) == metodo(s) && ruta(c) != "" && ruta(c) == ruta(s)
}

func recortar(id string) string { return id[:min(8, len(id))] }

// trabajo: el tramo que más tardó por su cuenta o, si se sabe lo normal, el que más se pasó.
func (z *Traza) trabajo(normal *Normal, explicados map[*Tramo]bool) []Hallazgo {
	var peor *Tramo
	var exceso int64
	for _, t := range z.Tramos {
		if explicados[t] {
			continue
		}
		e := t.Propio
		if normal != nil {
			e -= normal.Propio[t.Clave()]
		}
		if e > exceso {
			peor, exceso = t, e
		}
	}
	if peor == nil || exceso*10 < z.raiz.Dura()*3 {
		return nil
	}
	detalle := fmt.Sprintf("«%s» tardó %s por su cuenta, de los %s de la petición.", peor.Nombre, ms(peor.Propio), ms(z.raiz.Dura()))
	if normal != nil {
		if n, hay := normal.Propio[peor.Clave()]; hay {
			detalle += fmt.Sprintf(" Lo normal son %s.", ms(n))
		} else {
			detalle += " En una petición normal no aparece."
		}
	}
	if q := cmpOr(peor.Datos["db.query.text"], peor.Datos["db.statement"]); q != "" {
		detalle += " La consulta: " + q
	}
	return []Hallazgo{{
		Regla: "trabajo-lento", Servicio: peor.Servicio, Costo: exceso, Tramos: []string{peor.ID},
		Titulo: fmt.Sprintf("El tiempo se fue en %s", peor.Servicio), Detalle: detalle,
	}}
}

// errores: dónde nació cada falla. Los tramos de arriba solo la repiten.
func (z *Traza) errores(explicados map[*Tramo]bool) []Hallazgo {
	var h []Hallazgo
	ya := map[string]int{}
	abajo := map[*Tramo]bool{} // tiene un error más abajo; los hijos siempre van después que su padre
	for _, t := range slices.Backward(z.Tramos) {
		if t.padre != nil && (t.Error || abajo[t]) {
			abajo[t.padre] = true
		}
	}
	for _, t := range z.Tramos {
		if !t.Error || explicados[t] || abajo[t] {
			continue
		}
		if i, repetido := ya[t.Clave()]; repetido {
			h[i].Tramos = append(h[i].Tramos, t.ID)
			continue
		}
		ya[t.Clave()] = len(h)
		detalle := fmt.Sprintf("«%s» falló", t.Nombre)
		if t.Mensaje != "" {
			detalle += ": " + t.Mensaje
		}
		detalle += "."
		regla, titulo := "error", fmt.Sprintf("El error nació en %s", t.Servicio)
		if !z.raiz.Error {
			regla, titulo = "error-callado", fmt.Sprintf("Algo falló en %s y nadie se enteró", t.Servicio)
			detalle += " La petición contestó que todo salió bien"
			if t.Fin > z.raiz.Fin {
				detalle += fmt.Sprintf(", y la falla llegó %s después", ms(t.Fin-z.raiz.Fin))
			}
			detalle += "."
		}
		h = append(h, Hallazgo{Regla: regla, Servicio: t.Servicio, Titulo: titulo, Detalle: detalle, Tramos: []string{t.ID}})
	}
	return h
}

func mayuscula(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
