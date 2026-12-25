package traza

import (
	"fmt"
	"io"
	"strings"
)

// Dibujar pone la petición como texto: una barra por tramo. Lo lleno es lo que la petición esperó por él.
func (z *Traza) Dibujar(w io.Writer) {
	const ancho = 48
	de, a := z.raiz.Inicio, z.raiz.Fin
	for _, t := range z.Tramos {
		a = max(a, t.Fin)
		de = min(de, t.Inicio)
	}
	total := max(a-de, 1)
	col := func(n int64) int { return min(int(float64(n-de)/float64(total)*ancho), ancho) }
	camino := map[string][]Parte{}
	for _, p := range z.Camino {
		camino[p.Tramo] = append(camino[p.Tramo], p)
	}
	const tope = 60
	for i, t := range z.Tramos {
		if i == tope {
			fmt.Fprintf(w, "… y %d tramos más\n", len(z.Tramos)-tope)
			break
		}
		barra := []rune(strings.Repeat(" ", ancho+1))
		for x := col(t.Inicio); x <= col(t.Fin); x++ {
			barra[x] = '░'
		}
		for _, p := range camino[t.ID] {
			for x := col(p.De); x <= col(p.A) && p.A-p.De > total/ancho/2; x++ {
				barra[x] = '█'
			}
		}
		marca := " "
		if t.Error {
			marca = "✗"
		}
		nombre := []rune(strings.Repeat("  ", min(t.Nivel, 8)) + t.Servicio + " " + t.Nombre)
		if len(nombre) > 42 {
			nombre = append(nombre[:41], '…')
		}
		fmt.Fprintf(w, "%s %-42s │%s│ %8s\n", marca, string(nombre), string(barra), ms(t.Dura()))
	}
}
