package task

import (
	"regexp"
	"strconv"
	"strings"
)

// parseTestCounts extrae tests_pasaron/tests_fallaron de la salida de
// listo_cuando. Si el formato no se reconoce, ambos quedan en nil (null
// en JSON) y solo cuenta el código de salida. No inventar números.
var (
	passedRE  = regexp.MustCompile(`(\d+)\s+passed`)
	failedRE  = regexp.MustCompile(`(\d+)\s+failed`)
	passingRE = regexp.MustCompile(`(\d+)\s+passing`)
	failingRE = regexp.MustCompile(`(\d+)\s+failing`)
	// vitest y jest cuentan archivos en otra línea ("Test Files  1 passed")
	archivosRE = regexp.MustCompile(`(?m)^.*Test (Files|Suites).*$`)
	// go test -v: una línea por prueba de primer nivel
	goPassRE = regexp.MustCompile(`(?m)^--- PASS:`)
	goFailRE = regexp.MustCompile(`(?m)^--- FAIL:`)
	goRunRE  = regexp.MustCompile(`(?m)^=== RUN`)
	// cargo imprime un "test result:" por binario (lib, cada tests/*.rs,
	// doc-tests): el primero puede ser 0 aunque los demás corran.
	cargoRE = regexp.MustCompile(`test result: \w+\. (\d+) passed; (\d+) failed`)
)

// ParseTestCounts parses test pass/fail counts from test runner output.
// Returns (nil, nil) when the format is not recognized — callers must
// not invent numbers.
func ParseTestCounts(salida string) (pasaron, fallaron *int) {
	if ms := cargoRE.FindAllStringSubmatch(salida, -1); ms != nil {
		p, f := 0, 0
		for _, m := range ms {
			a, _ := strconv.Atoi(m[1])
			b, _ := strconv.Atoi(m[2])
			p, f = p+a, f+b
		}
		return &p, &f
	}
	// go test sin -v no lista las que pasan: sin "=== RUN" no hay número
	if goRunRE.MatchString(salida) {
		p, f := len(goPassRE.FindAllString(salida, -1)), len(goFailRE.FindAllString(salida, -1))
		return &p, &f
	}
	// pytest, jest y vitest: "5 passed", "4 failed, 5 passed". Un verde
	// omite "failed"; el resumen va al final, por eso el último.
	resumen := archivosRE.ReplaceAllString(salida, "")
	if p, f, ok := ultimos(passedRE, failedRE, resumen); ok {
		return &p, &f
	}
	// mocha: "5 passing" y "2 failing"
	if p, f, ok := ultimos(passingRE, failingRE, salida); ok {
		return &p, &f
	}
	return nil, nil
}

// ultimos lee el último contador de cada patrón; el que falta es cero,
// porque los runners solo lo imprimen cuando es distinto de cero.
func ultimos(reP, reF *regexp.Regexp, salida string) (p, f int, ok bool) {
	p, okP := contar(reP, salida)
	f, okF := contar(reF, salida)
	return p, f, okP || okF
}

func contar(re *regexp.Regexp, salida string) (int, bool) {
	ms := re.FindAllStringSubmatch(salida, -1)
	if ms == nil {
		return 0, false
	}
	n, err := strconv.Atoi(ms[len(ms)-1][1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// vacuoRE reconoce la salida con que un runner avisa que no había nada
// que correr; corrioRE, la evidencia de que alguna prueba sí corrió.
var (
	vacuoRE  = regexp.MustCompile(`(?i)\[no test files\]|no tests to run|no tests ran|no tests found|collected 0 items`)
	corrioRE = regexp.MustCompile(`(?m)^(ok\s|--- PASS|--- FAIL|PASS|FAIL|OK\b)|\d+\s+(passed|passing|failed|failing)`)
)

// SinPruebas reporta si un comando que salió con 0 lo hizo sin ejecutar
// ninguna prueba. `go test ./pkg/...` sobre un paquete sin archivos de
// prueba devuelve 0, así que un verde así no prueba nada: el agente
// escribió sus pruebas y la reversión de alcance las quitó, o el
// examinador ciego degradó y nunca hubo suite. Quien decide verde por
// código de salida tiene que descartar ese caso.
//
// Solo cuenta como vacío si el runner avisó Y no hay rastro de ninguna
// prueba ejecutada: una corrida multi-paquete donde otros paquetes sí
// corrieron pruebas es verde legítimo.
func SinPruebas(salida string) bool {
	// cargo: un filtro que no encuentra nada sale con 0 y "running 0 tests"
	// en cada binario; no hay otro aviso
	if cargoRE.MatchString(salida) {
		p, f := ParseTestCounts(salida)
		return *p+*f == 0
	}
	if !vacuoRE.MatchString(salida) {
		return false
	}
	if p, _ := ParseTestCounts(salida); p != nil && *p > 0 {
		return false
	}
	// go 1.22+ marca el paquete filtrado en su propia línea de "ok":
	// "ok  pkg 0.003s [no tests to run]" no es rastro de que algo corrió
	var limpia []string
	for _, l := range strings.Split(salida, "\n") {
		if !vacuoRE.MatchString(l) {
			limpia = append(limpia, l)
		}
	}
	return !corrioRE.MatchString(strings.Join(limpia, "\n"))
}

// filtroVacioRE reconoce un filtro de pruebas que no encontró nada; no
// incluye "[no test files]", que en un ./... es ruido legítimo.
var filtroVacioRE = regexp.MustCompile(`(?i)no tests to run|no tests ran|no tests found|collected 0 items`)

// FiltroSinPrueba reporta si alguna parte de la salida es un filtro de
// pruebas que no encontró la prueba pedida (go test -run TestNueva antes
// de escribirla). En un listo_cuando con varios comandos, las pruebas
// viejas que sí corren no prueban que la nueva exista.
func FiltroSinPrueba(salida string) bool { return filtroVacioRE.MatchString(salida) }

// noCorrioRE reconoce la salida de un runner que no llegó a ejecutar la
// prueba pedida: el archivo no existe o el filtro no encontró nada.
var noCorrioRE = regexp.MustCompile(`(?i)no test files found|no tests? found|no tests ran|file or directory not found|matched no packages|no go files in|cannot find module .*\.(test|spec)\.|collected 0 items`)

// PruebaNoCorrio reporta si listo_cuando falló sin llegar a probar el
// código: comando inexistente (127), pytest sin archivo o sin pruebas
// (4 y 5) o un runner que avisa que no encontró nada. Ese rojo no lo
// arregla un modelo más caro: falta la prueba o el contrato apunta mal.
func PruebaNoCorrio(cmd string, code *int, salida string) bool {
	if code == nil || *code == 127 {
		return true
	}
	if *code == 0 {
		return false
	}
	if strings.Contains(cmd, "pytest") && (*code == 4 || *code == 5) {
		return true
	}
	return noCorrioRE.MatchString(salida)
}
