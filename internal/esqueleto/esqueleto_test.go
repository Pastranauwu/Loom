package esqueleto

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Pastranauwu/loom/internal/plan"
	"github.com/Pastranauwu/loom/internal/room"
)

func escribir(t *testing.T, dir, rel, contenido string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(contenido), 0o644); err != nil {
		t.Fatal(err)
	}
}

// un plano de python: tipos declarados, un stub con contrato y casos, y
// uno que el arquitecto implementó cuando no le tocaba
func planoPython(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("sin python3")
	}
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	escribir(t, dir, Documento, "# arquitectura\n")
	escribir(t, dir, "calc/__init__.py", "\"\"\"Operaciones aritméticas de la calculadora.\"\"\"\n")
	escribir(t, dir, "calc/suma.py", "def suma(a: int, b: int) -> int:\n    \"\"\"Suma a y b.\n\n    Idea: a + b, sin validar.\n    Casos: suma(2, 3) -> 5; suma(-1, 1) -> 0\n    \"\"\"\n    raise NotImplementedError(\""+Marca+"\")\n")
	escribir(t, dir, "calc/resta.py", "def resta(a: int, b: int) -> int:\n    return a - b\n")
	escribir(t, dir, "calc/mult.py", "def mult(a: int, b: int) -> int:\n    raise NotImplementedError(\""+Marca+"\")\n")
	return dir
}

func tarea(titulo, listo string, tocar ...string) plan.Borrador {
	return plan.Borrador{Titulo: titulo, ListoCuando: listo, TocarSolo: tocar}
}

func TestProblemasAceptaUnPlanoConStubsYCasos(t *testing.T) {
	dir := planoPython(t)
	r := Resultado{
		Verificar:   "python3 -m compileall -q calc",
		Integracion: "python3 -m unittest tests/test_e2e.py",
		Tareas: []plan.Borrador{
			tarea("suma", "python3 -m unittest tests/test_suma.py", "calc/suma.py", "tests/test_suma.py"),
			tarea("punta a punta", "python3 -m unittest tests/test_e2e.py", "tests/test_e2e.py"),
		},
	}
	if ps := Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute}, r); len(ps) > 0 {
		t.Fatalf("plano bueno rechazado: %v", ps)
	}
}

func TestProblemasDetectaCadaFormaDePlanoMalo(t *testing.T) {
	dir := planoPython(t)
	r := Resultado{
		Verificar:   "python3 -c 'raise SystemExit(1)'",
		Integracion: "python3 -m unittest tests/test_e2e.py",
		Tareas: []plan.Borrador{
			tarea("no existe", "python3 -m unittest tests/test_div.py", "calc/div.py", "tests/test_div.py"),
			tarea("ya implementada", "python3 -m unittest tests/test_resta.py", "calc/resta.py", "tests/test_resta.py"),
			tarea("sin casos", "python3 -m unittest tests/test_mult.py", "calc/mult.py", "tests/test_mult.py"),
		},
	}
	todo := strings.Join(Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute}, r), "\n")
	for _, quiero := range []string{
		"\"verify\"",
		"calc/div.py does not exist",
		"calc/resta.py is new and has no stub",
		"has no \"Cases:\"",
		"has no \"Idea:\"",
		"the final task",
	} {
		if !strings.Contains(todo, quiero) {
			t.Errorf("falta %q en:\n%s", quiero, todo)
		}
	}
	os.Remove(filepath.Join(dir, Documento))
	if ps := Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute}, r); !strings.Contains(strings.Join(ps, "\n"), Documento) {
		t.Errorf("sin %s no se quejó: %v", Documento, ps)
	}
}

func TestParseLeeVerificarEIntegracion(t *testing.T) {
	r, err := Parse("listo:\n```json\n{\"verificar\": \"go vet ./...\", \"integracion\": \"go test ./e2e/...\", \"arquitectura\": \"hexagonal\nen dos líneas\", \"tareas\": [{\"titulo\": \"a\", \"listo_cuando\": \"go test ./a/...\", \"tocar_solo\": [\"a/a.go\"], \"como\": \"rellena\"}]}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if r.Verificar != "go vet ./..." || r.Integracion != "go test ./e2e/..." || len(r.Tareas) != 1 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Tareas[0].Como, "hexagonal") {
		t.Errorf("la arquitectura no llegó a las notas: %q", r.Tareas[0].Como)
	}
}

// cambiar código que ya funciona no exige stub: el contrato va en "como"
func TestProblemasAceptaCambiosACodigoExistente(t *testing.T) {
	dir := planoPython(t)
	for _, c := range [][]string{{"add", "calc/resta.py"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	cambio := tarea("resta con negativos", "python3 -m unittest tests/test_resta_neg.py", "calc/resta.py", "tests/test_resta_neg.py")
	cambio.Como = "resta acepta y devuelve negativos. Casos: resta(1, 3) -> -2"
	r := Resultado{Verificar: "python3 -m compileall -q calc", Tareas: []plan.Borrador{cambio}}
	v := Verificacion{Dir: dir, Base: "HEAD", Timeout: time.Minute}
	if ps := Problemas(context.Background(), v, r); len(ps) > 0 {
		t.Fatalf("un cambio con casos fue rechazado: %v", ps)
	}
	r.Tareas[0].Como = "resta acepta negativos"
	if ps := strings.Join(Problemas(context.Background(), v, r), "\n"); !strings.Contains(ps, "already exists") {
		t.Errorf("un cambio sin casos pasó: %q", ps)
	}
}

// una prueba que ya existe solo se descongela diciendo qué quedó obsoleto
func TestProblemasExigeObsoletoParaTocarUnaPruebaExistente(t *testing.T) {
	dir := planoPython(t)
	escribir(t, dir, "tests/test_resta.py", "# casos viejos\n")
	for _, c := range [][]string{{"add", "calc/resta.py", "tests/test_resta.py"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-qm", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	cambio := tarea("resta con negativos", "python3 -m unittest tests/test_resta_neg.py", "calc/resta.py", "tests/test_resta_neg.py", "tests/test_resta.py")
	cambio.Como = "resta acepta y devuelve negativos. Casos: resta(1, 3) -> -2"
	r := Resultado{Verificar: "python3 -m compileall -q calc", Tareas: []plan.Borrador{cambio}}
	v := Verificacion{Dir: dir, Base: "HEAD", Timeout: time.Minute}
	if ps := strings.Join(Problemas(context.Background(), v, r), "\n"); !strings.Contains(ps, "Obsolete:") || !strings.Contains(ps, "tests/test_resta.py") {
		t.Errorf("dejó tocar una prueba existente sin decir qué queda obsoleto: %q", ps)
	}
	r.Tareas[0].Como += " Obsoleto: test_resta_rechaza_negativos ya no aplica, ahora devuelve el negativo."
	if ps := Problemas(context.Background(), v, r); len(ps) > 0 {
		t.Errorf("con Obsoleto: declarado debía pasar: %v", ps)
	}
}

func TestProblemasExigeComposeYDockerignore(t *testing.T) {
	dir := planoPython(t)
	r := Resultado{Verificar: "true", Tareas: []plan.Borrador{tarea("suma", "true", "calc/suma.py")}}
	todo := strings.Join(Problemas(context.Background(), Verificacion{Dir: dir, Docker: true, Timeout: time.Minute}, r), "\n")
	if !strings.Contains(todo, "compose.yaml") || !strings.Contains(todo, ".dockerignore") {
		t.Errorf("sin compose ni .dockerignore no se quejó: %q", todo)
	}
}

// en un proyecto existente la prueba de punta a punta ya pasa: usarla
// como listo_cuando deja a la tarea final rechazada por la esclusa; sin
// tarea final vale como regresión (un cambio solo visual)
func TestIntegracionQueYaPasaEsRegresionNoTareaFinal(t *testing.T) {
	dir := planoPython(t)
	r := Resultado{
		Verificar:   "python3 -m compileall -q calc",
		Integracion: "true",
		Tareas:      []plan.Borrador{tarea("punta a punta", "true", "tests/test_e2e.py")},
	}
	v := Verificacion{Dir: dir, Timeout: time.Minute}
	if ps := strings.Join(Problemas(context.Background(), v, r), "\n"); !strings.Contains(ps, "already passes today") {
		t.Errorf("una tarea final con una integración que ya pasa no se rechazó: %q", ps)
	}
	r.Tareas = []plan.Borrador{tarea("suma", "python3 -m unittest tests/test_suma.py", "calc/suma.py", "tests/test_suma.py")}
	if ps := strings.Join(Problemas(context.Background(), v, r), "\n"); strings.Contains(ps, "integration") {
		t.Errorf("una integración que ya pasa, sin tarea final, es regresión válida: %q", ps)
	}
}

// "no hay nada que cambiar" es una respuesta válida del arquitecto
func TestParseAceptaUnPlanSinTareas(t *testing.T) {
	r, err := Parse(`{"verificar": "true", "arquitectura": "igual", "tareas": []}`)
	if err != nil || len(r.Tareas) != 0 || r.Verificar != "true" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestTieneMarcaAceptaLaAnterior(t *testing.T) {
	if !TieneMarca("raise NotImplementedError(\""+Marca+"\")") || !TieneMarca("throw new Error('devclean: sin implementar')") || TieneMarca("return 1") {
		t.Error("TieneMarca debe aceptar ambos nombres")
	}
}

func TestProblemasNormalizaBloquesYRechazaTsconfigObsoleto(t *testing.T) {
	dir := planoPython(t)
	escribir(t, dir, "web/parse.ts", "/**\n * Parses the input.\n * Idea: split.\n * Cases: parse(\"\") -> []\n */\nexport function parse(s: string): string[] { throw new Error(\""+Marca+"\") }\n")
	escribir(t, dir, "tsconfig.json", `{"compilerOptions": {"moduleResolution": "node"}}`)
	r := Resultado{Verificar: "true", Tareas: []plan.Borrador{tarea("parse", "npx vitest run web", "web/parse.ts")}}
	todo := strings.Join(Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute}, r), "\n")
	if !strings.Contains(todo, `deprecated TypeScript config: tsconfig.json: moduleResolution "node"`) {
		t.Errorf("falta el tsconfig obsoleto en:\n%s", todo)
	}
	// el bloque /** se normaliza a // antes de verificar: no cuesta ronda
	if strings.Contains(todo, "/** ... */") {
		t.Errorf("el bloque /** cuesta ronda:\n%s", todo)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "web/parse.ts")); strings.Contains(string(b), "/**") {
		t.Errorf("web/parse.ts sin normalizar:\n%s", b)
	}
}

func TestSinCambiosYEsCodigo(t *testing.T) {
	if !SinCambios("Arreglé el guion.\n```json\n{\"unchanged\": true}\n```") {
		t.Error("{unchanged: true} es sin cambios")
	}
	if SinCambios(`{"unchanged": true, "tasks": []}`) || SinCambios(`{"verify": "go vet ./..."}`) {
		t.Error("con tareas o sin la llave es un JSON completo")
	}
	if EsCodigo("templates/base.html") || EsCodigo("static/a.css") || !EsCodigo("static/js/panel.js") {
		t.Error("EsCodigo mal clasificado")
	}
}

func TestProblemasExigeEncabezadoEnModulosNuevos(t *testing.T) {
	dir := planoPython(t)
	escribir(t, dir, "conv/__init__.py", "")
	escribir(t, dir, "conv/grados.py", "def c_a_f(c: float) -> float:\n    raise NotImplementedError(\""+Marca+"\")\n")
	escribir(t, dir, "calc/migrations/0001.py", "x = 1\n")
	r := Resultado{Verificar: "python3 -m compileall -q calc conv"}
	todo := strings.Join(Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute}, r), "\n")
	if !strings.Contains(todo, "without a purpose header: conv;") {
		t.Errorf("conv es nuevo y no dice para qué es; calc sí y migrations es andamio:\n%s", todo)
	}
}

func TestProblemasNoExigeStubEnZonaVedada(t *testing.T) {
	dir := planoPython(t)
	r := Resultado{
		Verificar:   "python3 -m compileall -q calc",
		Integracion: "python3 -m unittest tests/test_e2e.py",
		Tareas: []plan.Borrador{
			tarea("suma", "python3 -m unittest tests/test_suma.py", "calc/suma.py", "tests/test_suma.py", "vendor/lib.py"),
			tarea("punta a punta", "python3 -m unittest tests/test_e2e.py", "tests/test_e2e.py"),
		},
	}
	ps := Problemas(context.Background(), Verificacion{Dir: dir, Timeout: time.Minute, Zonas: []string{"vendor/**"}}, r)
	todo := strings.Join(ps, "\n")
	if len(ps) != 1 || !strings.Contains(todo, "forbidden zone") || strings.Contains(todo, "you create the stub") {
		t.Fatalf("quiero solo el aviso de zona vedada: %v", ps)
	}
}

func TestUnaMigracionNoEsStub(t *testing.T) {
	if EsCodigo("core/migrations/0003_catalogo.py") || !EsCodigo("core/models.py") {
		t.Error("una migración no admite stub; un módulo sí")
	}
}

func TestDemasiadasSoloPasadoElTope(t *testing.T) {
	if p := Demasiadas(Resultado{Tareas: make([]plan.Borrador, TopeTareas)}); p != "" {
		t.Errorf("en el tope no es problema: %s", p)
	}
	if Demasiadas(Resultado{Tareas: make([]plan.Borrador, TopeTareas+1)}) == "" {
		t.Error("un plano pasado del tope no pidió fusionar")
	}
}

// Con cargo real: los stubs de un crate disparan unused_variables y
// dead_code, y el verify estricto no pasaba nunca.
func TestProblemasAceptaUnPlanoRustConCargoReal(t *testing.T) {
	if _, err := exec.LookPath("cargo"); err != nil {
		t.Skip("sin cargo")
	}
	dir := t.TempDir()
	escribir(t, dir, "ARCHITECTURE.md", "# calc\n")
	escribir(t, dir, "Cargo.toml", "[package]\nname = \"calc\"\nversion = \"0.1.0\"\nedition = \"2021\"\n")
	escribir(t, dir, "src/lib.rs", "// Crate calc: aritmética de ejemplo.\npub mod suma;\n")
	escribir(t, dir, "src/suma.rs", "// Suma con desborde controlado.\n// Idea: checked_add.\n// Cases: (1, 2) -> Ok(3)\n#[derive(Debug, PartialEq)]\npub struct Desborde;\n\npub fn suma(a: i32, b: i32) -> Result<i32, Desborde> {\n    unimplemented!(\""+Marca+"\")\n}\n\nfn ayuda(x: i32) -> i32 {\n    unimplemented!(\""+Marca+"\")\n}\n")
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	r := Resultado{
		Verificar:   "cargo check && cargo clippy -- -D warnings",
		Integracion: "cargo test --test e2e",
		Tareas: []plan.Borrador{
			tarea("suma", "cargo test --test suma", "src/suma.rs", "tests/suma.rs"),
			tarea("punta a punta", "cargo test --test e2e", "tests/e2e.rs"),
		},
	}
	ps := Problemas(context.Background(), Verificacion{Dir: dir, Timeout: 5 * time.Minute, Env: room.Entorno(dir)}, r)
	if len(ps) > 0 {
		t.Fatalf("plano Rust bueno rechazado: %v", ps)
	}
}

func TestProblemasDocumento(t *testing.T) {
	previo := "# Arquitectura\n\n## Módulos\nx\n\n## Rendimiento v4\ny\n"
	if p := problemasDocumento(previo, previo+"\n## Pagos\nz\n"); len(p) != 0 {
		t.Fatalf("sección normal marcada: %v", p)
	}
	if p := problemasDocumento(previo, previo+"\n## Cambios v5.1\nz\n"); len(p) != 1 {
		t.Fatalf("sección por versión sin marcar: %v", p)
	}
	if p := problemasDocumento(previo, previo+"\n### What's new\nz\n"); len(p) != 1 {
		t.Fatalf("registro de cambios sin marcar: %v", p)
	}
	if p := problemasDocumento(previo, previo+"\n## Versión 3\nz\n"); len(p) != 1 {
		t.Fatalf("registro de cambios sin marcar: %v", p)
	}
	grande := previo + strings.Repeat("a", TopeDocumento)
	if p := problemasDocumento(previo, grande); len(p) != 1 {
		t.Fatalf("crecimiento sin marcar: %v", p)
	}
	if p := problemasDocumento(grande, grande); len(p) != 0 {
		t.Fatalf("documento grande que no crece marcado: %v", p)
	}
	if p := problemasDocumento(grande, grande+"b"); len(p) != 1 {
		t.Fatalf("documento grande que crece sin marcar: %v", p)
	}
}
