package sealed

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteYReadDanLaVuelta(t *testing.T) {
	root := t.TempDir()
	s := SuiteOculta{
		Content:        "func TestOculto(t *testing.T) {}",
		Archivo:        "internal/export/oculto_test.go",
		Visible:        "func TestVisible(t *testing.T) {}",
		ArchivoVisible: "internal/export/visible_test.go",
	}
	if err := Write(root, "T-001", s); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if !Exists(root, "T-001") {
		t.Error("Exists dijo que no después de Write")
	}
	got, err := Read(root, "T-001")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Content != s.Content || got.Archivo != s.Archivo {
		t.Errorf("Read = %+v", got)
	}
	// visible y archivo_visible viajan igual aunque queden fuera del hash
	if got.Visible != s.Visible || got.ArchivoVisible != s.ArchivoVisible {
		t.Errorf("la suite visible no dio la vuelta: %+v", got)
	}
	// Write calcula el hash; el llamador no lo pone
	if got.Hash == "" {
		t.Error("Write no calculó el hash")
	}
}

// La suite sellada vive en el repo principal, NUNCA en el cuarto: el
// cuarto es dominio del implementador y ahí la vería.
func TestElDirectorioSelladoNoEstaEnElCuarto(t *testing.T) {
	d := Dir("/repo", "T-001")
	if d != filepath.Join("/repo", ".loom", "sealed", "T-001") {
		t.Errorf("Dir = %q", d)
	}
	if strings.Contains(d, "rooms") {
		t.Errorf("el directorio sellado cayó dentro del cuarto: %q", d)
	}
}

func TestReadSinSellarDiceQueNoExiste(t *testing.T) {
	if _, err := Read(t.TempDir(), "T-404"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Read sin sellar = %v, quiero os.ErrNotExist", err)
	}
}

// El hash detecta corrupción accidental, que es para lo único que está
// (ver el comentario de Read). Si alguien edita el contenido sin tocar el
// hash, Read no devuelve una suite a medias.
func TestContenidoCambiadoSinTocarElHashNoPasa(t *testing.T) {
	root := t.TempDir()
	if err := Write(root, "T-001", SuiteOculta{Content: "original"}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(Dir(root, "T-001"), fileName)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var s SuiteOculta
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	s.Content = "otra cosa" // el hash se queda con el del original
	nuevo, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, nuevo, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(root, "T-001"); err == nil {
		t.Error("Read aceptó una suite con el hash desalineado")
	}
}

func TestBurnBorraElDirectorioYEsIdempotente(t *testing.T) {
	root := t.TempDir()
	if err := Write(root, "T-001", SuiteOculta{Content: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := Burn(root, "T-001"); err != nil {
		t.Fatalf("Burn: %v", err)
	}
	if Exists(root, "T-001") {
		t.Error("Exists dijo que sí después de Burn")
	}
	// ship puede llamarlo dos veces; la segunda no debe fallar
	if err := Burn(root, "T-001"); err != nil {
		t.Errorf("Burn dos veces: %v", err)
	}
}

func TestWriteYReadMultiplesArchivos(t *testing.T) {
	root := t.TempDir()
	s := SuiteOculta{
		Archivos: []Archivo{
			{Archivo: "tests/loom_hidden_a.test.js", Content: "test('a', () => {});\n"},
			{Archivo: "tests/loom_hidden_b.test.js", Content: "test('b', () => {});\n"},
		},
		ArchivosVisibles: []Archivo{
			{Archivo: "tests/a.test.js", Content: "test('va', () => {});\n"},
			{Archivo: "tests/b.test.js", Content: "test('vb', () => {});\n"},
		},
	}
	if err := Write(root, "T-002", s); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := Read(root, "T-002")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if len(got.Ocultas()) != 2 || got.Ocultas()[1].Archivo != "tests/loom_hidden_b.test.js" {
		t.Fatalf("Ocultas = %+v", got.Ocultas())
	}
	if len(got.Visibles()) != 2 || got.Visibles()[1].Archivo != "tests/b.test.js" {
		t.Fatalf("Visibles = %+v", got.Visibles())
	}

	// alterar contenido o ruta del segundo archivo invalida el hash
	p := filepath.Join(Dir(root, "T-002"), fileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var mut SuiteOculta
	if err := json.Unmarshal(raw, &mut); err != nil {
		t.Fatal(err)
	}
	mut.Archivos[1].Content = "alterado"
	b, _ := json.Marshal(mut)
	_ = os.WriteFile(p, b, 0o644)
	if _, err := Read(root, "T-002"); err == nil {
		t.Error("Read aceptó un segundo archivo alterado")
	}
}

func TestOcultasYVisiblesNormalizanUnSoloArchivo(t *testing.T) {
	root := t.TempDir()
	s := SuiteOculta{
		Archivos:         []Archivo{{Archivo: "tests/h.test.js", Content: "h"}},
		ArchivosVisibles: []Archivo{{Archivo: "tests/v.test.js", Content: "v"}},
	}
	if err := Write(root, "T-003", s); err != nil {
		t.Fatal(err)
	}
	got, err := Read(root, "T-003")
	if err != nil {
		t.Fatal(err)
	}
	if got.Archivo != "tests/h.test.js" || got.Content != "h" {
		t.Errorf("un solo archivo debe conservar los campos planos: %+v", got)
	}
	if len(got.Ocultas()) != 1 || got.Ocultas()[0].Archivo != "tests/h.test.js" {
		t.Errorf("Ocultas = %+v", got.Ocultas())
	}
	if len(got.Visibles()) != 1 || got.Visibles()[0].Archivo != "tests/v.test.js" {
		t.Errorf("Visibles = %+v", got.Visibles())
	}
}
