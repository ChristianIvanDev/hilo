package traza

import (
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strconv"
)

type par map[string]any

func atributos(m map[string]string) []par {
	as := []par{}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		as = append(as, par{"key": k, "value": par{"stringValue": m[k]}})
	}
	return as
}

var numeroDeClase = map[string]int{Interno: 1, Servidor: 2, Cliente: 3, Productor: 4, Consumidor: 5}

// Escribir guarda las trazas en OTLP JSON, con las horas que mandó cada servicio. Los atributos quedan como texto.
func Escribir(w io.Writer, trazas []*Traza) error {
	recursos := []par{}
	for _, z := range trazas {
		porServicio := map[string][]par{}
		var orden []string
		for _, t := range z.Tramos {
			s := par{
				"traceId": z.ID, "spanId": t.ID, "name": t.Nombre, "kind": numeroDeClase[t.Clase],
				"startTimeUnixNano": strconv.FormatInt(t.Inicio-t.Ajuste, 10), "endTimeUnixNano": strconv.FormatInt(t.Fin-t.Ajuste, 10),
				"attributes": atributos(t.Datos),
			}
			if t.Padre != "" {
				s["parentSpanId"] = t.Padre
			}
			if t.Error {
				s["status"] = par{"code": 2, "message": t.Mensaje}
			}
			if porServicio[t.Servicio] == nil {
				orden = append(orden, t.Servicio)
			}
			porServicio[t.Servicio] = append(porServicio[t.Servicio], s)
		}
		for _, n := range orden {
			recursos = append(recursos, par{
				"resource":   par{"attributes": atributos(map[string]string{"service.name": n})},
				"scopeSpans": []par{{"spans": porServicio[n]}},
			})
		}
	}
	return json.NewEncoder(w).Encode(par{"resourceSpans": recursos})
}
