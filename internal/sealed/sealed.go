// Package sealed manages the hidden test suite storage of the blind examiner.
// The sealed dir lives in the main repo (.loom/sealed/<id>/), NOT
// in the worktree — the worktree is the implementer's domain.
package sealed

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Pastranauwu/loom/internal/idioma"
	"os"
	"path/filepath"
)

const fileName = "suite_oculta.json"

// Archivo es un archivo de prueba (oculta o visible) dentro del sello.
type Archivo struct {
	Archivo string `json:"archivo"`
	Content string `json:"content"`
}

// SuiteOculta is what gets stored for a task.
type SuiteOculta struct {
	Hash    string `json:"hash"`              // sha256 of hidden suite(s) for integrity check
	Content string `json:"content,omitempty"` // the hidden test file content (single-file format)
	Archivo string `json:"archivo,omitempty"` // relative path within the room to write this file

	// Archivos guarda dos o más suites ocultas en orden cuando listo_cuando
	// nombra varios archivos de prueba. Con una sola se colapsa a
	// Content/Archivo para mantener el formato y el hash previos.
	Archivos []Archivo `json:"archivos,omitempty"`

	// Visible y ArchivoVisible (o ArchivosVisibles con varias) los llena solo
	// `loom task seal`. El examinador automático escribe sus suites visibles
	// directo en el cuarto porque corre con el cuarto ya creado; la manual se
	// sella antes de que exista, así que espera acá hasta que el bucle lo cree.
	// Quedan fuera del hash: lo que la esclusa de salida verifica es la oculta.
	Visible          string    `json:"visible,omitempty"`
	ArchivoVisible   string    `json:"archivo_visible,omitempty"`
	ArchivosVisibles []Archivo `json:"visibles,omitempty"`
}

// Ocultas devuelve todas las suites ocultas selladas, normalizando el formato
// de un solo archivo a una lista de uno.
func (s SuiteOculta) Ocultas() []Archivo {
	if len(s.Archivos) > 0 {
		return s.Archivos
	}
	if s.Archivo != "" || s.Content != "" {
		return []Archivo{{Archivo: s.Archivo, Content: s.Content}}
	}
	return nil
}

// Visibles devuelve todas las suites visibles guardadas por `loom task seal`,
// normalizando el formato de un solo archivo a una lista de uno.
func (s SuiteOculta) Visibles() []Archivo {
	if len(s.ArchivosVisibles) > 0 {
		return s.ArchivosVisibles
	}
	if s.ArchivoVisible != "" || s.Visible != "" {
		return []Archivo{{Archivo: s.ArchivoVisible, Content: s.Visible}}
	}
	return nil
}

func hashSuite(s SuiteOculta) string {
	if len(s.Archivos) == 0 {
		return fmt.Sprintf("%x", sha256.Sum256([]byte(s.Content)))
	}
	h := sha256.New()
	for i, a := range s.Archivos {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write([]byte(a.Archivo + "\n" + a.Content))
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Dir returns .loom/sealed/<id>/ in root.
func Dir(root, id string) string {
	return filepath.Join(root, ".loom", "sealed", id)
}

// Write seals the hidden suite for a task. Overwrites any prior sealed suite.
func Write(root, id string, s SuiteOculta) error {
	if len(s.Archivos) == 1 {
		s.Archivo = s.Archivos[0].Archivo
		s.Content = s.Archivos[0].Content
		s.Archivos = nil
	} else if len(s.Archivos) > 1 {
		s.Archivo = ""
		s.Content = ""
	}
	if len(s.ArchivosVisibles) == 1 {
		s.ArchivoVisible = s.ArchivosVisibles[0].Archivo
		s.Visible = s.ArchivosVisibles[0].Content
		s.ArchivosVisibles = nil
	} else if len(s.ArchivosVisibles) > 1 {
		s.ArchivoVisible = ""
		s.Visible = ""
	}
	s.Hash = hashSuite(s)
	if err := os.MkdirAll(Dir(root, id), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(Dir(root, id), fileName), append(data, '\n'), 0o644)
}

// Read loads the sealed suite. Returns os.ErrNotExist if never sealed.
//
// Verifies the hash to detect accidental corruption — y SOLO eso. El hash
// se guarda en el mismo JSON que el contenido, así que quien pueda
// escribir el archivo puede recalcularlo: no distingue una manipulación
// deliberada de un archivo intacto.
//
// ponytail: integridad, no antimanipulación. Lo que de verdad separa al
// agente de la suite es que esta vive en .loom/sealed/ del repo
// principal y el agente trabaja en .loom/rooms/<id>/, y que
// revertFueraDeAlcance deshace lo que se salga de tocar_solo — pero solo
// DENTRO del cuarto. Un agente con shell que suba por encima del cuarto
// llega a este archivo y nadie lo revierte. Cerrarlo de verdad pide
// confinar el sistema de archivos del agente (contenedor, bwrap o
// equivalente); firmar el hash con una clave fuera del repo solo mueve el
// problema a dónde vive la clave.
func Read(root, id string) (SuiteOculta, error) {
	data, err := os.ReadFile(filepath.Join(Dir(root, id), fileName))
	if errors.Is(err, os.ErrNotExist) {
		return SuiteOculta{}, os.ErrNotExist
	}
	if err != nil {
		return SuiteOculta{}, err
	}
	var s SuiteOculta
	if err := json.Unmarshal(data, &s); err != nil {
		return SuiteOculta{}, fmt.Errorf(idioma.T("suite sellada corrupta · %s"), err)
	}
	got := hashSuite(s)
	if got != s.Hash {
		return SuiteOculta{}, fmt.Errorf(idioma.T("suite sellada corrupta · hash no coincide"))
	}
	return s, nil
}

// Burn removes the sealed directory. Called by ship after the hidden run.
func Burn(root, id string) error {
	return os.RemoveAll(Dir(root, id))
}

// Exists reports whether a sealed suite exists for id.
func Exists(root, id string) bool {
	_, err := os.Stat(filepath.Join(Dir(root, id), fileName))
	return err == nil
}
