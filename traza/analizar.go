package traza

// Analisis es una traza con su explicación.
type Analisis struct {
	*Traza
	Hallazgos []Hallazgo `json:"hallazgos"`
	Total     int64      `json:"total"`
	Normal    int64      `json:"normal,omitempty"` // cuánto suele tardar, si se sabe
}

// MinSanas es con cuántas peticiones sanas del mismo tipo se empieza a confiar en lo normal.
const MinSanas = 10

// Analizar explica todas las trazas. Lo normal sale de «sanas» o, si no hay, de las que en el mismo grupo no tengan nada raro.
func Analizar(trazas, sanas []*Traza) []Analisis {
	buenas := map[string][]*Traza{}
	for _, z := range sanas {
		buenas[z.raiz.Clave()] = append(buenas[z.raiz.Clave()], z)
	}
	if len(sanas) == 0 {
		for _, z := range trazas {
			if len(z.Buscar(trazas, nil)) == 0 {
				buenas[z.raiz.Clave()] = append(buenas[z.raiz.Clave()], z)
			}
		}
	}
	normales := map[string]*Normal{}
	for k, v := range buenas {
		if len(v) >= MinSanas || len(sanas) > 0 {
			normales[k] = Aprender(v)
		}
	}
	salida := []Analisis{}
	for _, z := range trazas {
		a := Analisis{Traza: z, Total: z.raiz.Dura(), Hallazgos: []Hallazgo{}}
		n := normales[z.raiz.Clave()]
		if n != nil {
			a.Normal = n.Total
		}
		a.Hallazgos = append(a.Hallazgos, z.Buscar(trazas, n)...)
		salida = append(salida, a)
	}
	return salida
}
