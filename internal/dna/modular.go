package dna

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// ModularMonolith is the built-in archetype of modules under modules/<name>/
// with layers and one public gate; internal/fronteras checks its boundaries.
const ModularMonolith = "modular-monolith"

// palabrasSinModulos are the words that mark a spec as a CLI or a library:
// a new project that describes one does not get the modular monolith.
var palabrasSinModulos = []string{"cli", "command-line", "librería", "library", "sdk", "paquete", "package"}

// MonolitoPorDefecto dice si un repo nuevo cuyos textos no nombran ningún
// CLI ni librería estrena modular-monolith; la palabra debe ir entera.
func MonolitoPorDefecto(esVacio bool, textos ...string) bool {
	if !esVacio {
		return false
	}
	for _, texto := range textos {
		texto = strings.ToLower(texto)
		for _, palabra := range palabrasSinModulos {
			if contienePalabra(texto, palabra) {
				return false
			}
		}
	}
	return true
}

func contienePalabra(texto, palabra string) bool {
	for pos := 0; pos <= len(texto); {
		j := strings.Index(texto[pos:], palabra)
		if j < 0 {
			return false
		}
		ini := pos + j
		fin := ini + len(palabra)
		antes := ini == 0
		if !antes {
			r, _ := utf8.DecodeLastRuneInString(texto[:ini])
			antes = !letraODigito(r)
		}
		despues := fin == len(texto)
		if !despues {
			r, _ := utf8.DecodeRuneInString(texto[fin:])
			despues = !letraODigito(r)
		}
		if antes && despues {
			return true
		}
		pos = ini + 1
	}
	return false
}

func letraODigito(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
