//go:build js && wasm

// El mismo analizador, para la página.
package main

import (
	"encoding/json"
	"strings"
	"syscall/js"

	"github.com/ChristianIvanDev/hilo/traza"
)

func analizar(_ js.Value, args []js.Value) any {
	var salida struct {
		Trazas []traza.Analisis `json:"trazas"`
		Error  string           `json:"error,omitempty"`
	}
	z, err := traza.Leer(strings.NewReader(args[0].String()))
	var sanas []*traza.Traza
	if err == nil && args[1].Truthy() {
		sanas, err = traza.Leer(strings.NewReader(args[1].String()))
	}
	if err != nil {
		salida.Error = err.Error()
	} else {
		salida.Trazas = traza.Analizar(z, sanas)
	}
	b, _ := json.Marshal(salida)
	return string(b)
}

func main() {
	js.Global().Set("hiloAnalizar", js.FuncOf(analizar))
	select {}
}
