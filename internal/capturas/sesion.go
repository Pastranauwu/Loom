//go:build !windows

package capturas

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pastranauwu/loom/internal/idioma"
)

// sesion es un solo navegador para todas las rutas y tamaños, manejado por
// el protocolo de DevTools sobre --remote-debugging-pipe (JSON terminado en
// \0 por los fd 3 y 4; sin websocket ni dependencias). Es lo que permite
// iniciar sesión una vez: con un perfil nuevo por captura, una app con login
// solo se fotografía el login.
type sesion struct {
	cmd            *exec.Cmd
	in             *os.File
	msgs           chan mensaje
	perfil, sid    string
	id             int
	cargado        bool
	usuario, clave string
	probado        bool
	registro       io.Writer
}

type mensaje struct {
	ID        int                       `json:"id"`
	Method    string                    `json:"method"`
	Result    json.RawMessage           `json:"result"`
	Error     *struct{ Message string } `json:"error"`
	SessionID string                    `json:"sessionId"`
}

// iniciarSesion lanza el navegador y devuelve cómo capturar con él y cómo
// cerrarlo. La cuenta (usuario, clave) se usa si la primera ruta muestra un
// formulario de login; si no entra, se avisa en registro y se captura igual.
func iniciarSesion(ctx context.Context, nav, usuario, clave string, registro io.Writer) (func(url, foto string, ancho, alto int) error, func(), error) {
	perfil, err := os.MkdirTemp("", "loom-nav-")
	if err != nil {
		return nil, nil, err
	}
	// mismos flags que capturar; sin sandbox por lo mismo
	args := []string{"--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--no-first-run", "--no-default-browser-check",
		"--user-data-dir=" + perfil, "--remote-debugging-pipe"}
	if !strings.Contains(filepath.Base(nav), "headless-shell") {
		args = append([]string{"--headless=new"}, args...)
	}
	paraChrome, escribeYo, err := os.Pipe()
	if err != nil {
		os.RemoveAll(perfil)
		return nil, nil, err
	}
	leoYo, escribeChrome, err := os.Pipe()
	if err != nil {
		paraChrome.Close()
		escribeYo.Close()
		os.RemoveAll(perfil)
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, nav, args...)
	cmd.ExtraFiles = []*os.File{paraChrome, escribeChrome}
	s := &sesion{cmd: cmd, in: escribeYo, msgs: make(chan mensaje, 256), perfil: perfil, usuario: usuario, clave: clave, registro: registro}
	cerrar := func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		escribeYo.Close()
		leoYo.Close()
		os.RemoveAll(perfil)
	}
	err = cmd.Start()
	paraChrome.Close()
	escribeChrome.Close()
	if err != nil {
		escribeYo.Close()
		leoYo.Close()
		os.RemoveAll(perfil)
		return nil, nil, err
	}
	go func() {
		defer close(s.msgs)
		r := bufio.NewReader(leoYo)
		for {
			b, err := r.ReadBytes(0)
			if err != nil {
				return
			}
			var m mensaje
			if json.Unmarshal(b[:len(b)-1], &m) == nil {
				select {
				case s.msgs <- m:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	if err := s.abrir(ctx); err != nil {
		cerrar()
		return nil, nil, err
	}
	return s.capturar, cerrar, nil
}

// abrir crea la pestaña y se engancha a ella; los comandos siguientes van
// con su sessionId.
func (s *sesion) abrir(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := s.llamar(ctx, "Target.createTarget", map[string]any{"url": "about:blank"})
	if err != nil {
		return err
	}
	var t struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(r, &t); err != nil {
		return err
	}
	r, err = s.llamar(ctx, "Target.attachToTarget", map[string]any{"targetId": t.TargetID, "flatten": true})
	if err != nil {
		return err
	}
	var a struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(r, &a); err != nil || a.SessionID == "" {
		return errors.New(idioma.T("el navegador no abrió la pestaña"))
	}
	s.sid = a.SessionID
	_, err = s.llamar(ctx, "Page.enable", nil)
	return err
}

// visto anota los eventos que importan.
func (s *sesion) visto(m mensaje) {
	if m.Method == "Page.loadEventFired" && m.SessionID == s.sid {
		s.cargado = true
	}
}

// llamar manda un comando y espera su respuesta; los eventos que lleguen
// en el camino se anotan.
func (s *sesion) llamar(ctx context.Context, metodo string, params any) (json.RawMessage, error) {
	s.id++
	m := map[string]any{"id": s.id, "method": metodo}
	if params != nil {
		m["params"] = params
	}
	if s.sid != "" {
		m["sessionId"] = s.sid
	}
	b, _ := json.Marshal(m)
	if _, err := s.in.Write(append(b, 0)); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case r, ok := <-s.msgs:
			if !ok {
				return nil, errors.New(idioma.T("el navegador se cerró"))
			}
			s.visto(r)
			if r.ID == s.id {
				if r.Error != nil {
					return nil, errors.New(r.Error.Message)
				}
				return r.Result, nil
			}
		}
	}
}

// pausa espera d sin ignorar el contexto; las SPA pintan después del load.
func pausa(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// ir navega y espera la carga (con tope: una página que nunca termina no
// cuelga la corrida) más un asentamiento corto.
func (s *sesion) ir(ctx context.Context, url string) error {
	s.cargado = false
	r, err := s.llamar(ctx, "Page.navigate", map[string]any{"url": url})
	if err != nil {
		return err
	}
	var n struct {
		ErrorText string `json:"errorText"`
	}
	_ = json.Unmarshal(r, &n)
	if n.ErrorText != "" {
		return errors.New(n.ErrorText)
	}
	tope := time.After(15 * time.Second)
	for !s.cargado {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tope:
			s.cargado = true
		case m, ok := <-s.msgs:
			if !ok {
				return errors.New(idioma.T("el navegador se cerró"))
			}
			s.visto(m)
		}
	}
	pausa(ctx, 1500*time.Millisecond)
	return ctx.Err()
}

// evaluar corre JS en la página y devuelve su valor como booleano.
func (s *sesion) evaluar(ctx context.Context, js string) (bool, error) {
	r, err := s.llamar(ctx, "Runtime.evaluate", map[string]any{"expression": js, "awaitPromise": true, "returnByValue": true})
	if err != nil {
		return false, err
	}
	var v struct {
		Result    struct{ Value bool } `json:"result"`
		Excepcion *json.RawMessage     `json:"exceptionDetails"`
	}
	if err := json.Unmarshal(r, &v); err != nil {
		return false, err
	}
	if v.Excepcion != nil {
		return false, errors.New(idioma.T("el script de la página falló"))
	}
	return v.Result.Value, nil
}

const jsHayClave = `(()=>{return [...document.querySelectorAll("input[type=password]")].some(e=>e.getClientRects().length>0)})()`

// jsEntrar llena usuario y clave con el setter nativo (React ignora
// el.value=) y envía el formulario. Devuelve false si no hay campo de clave.
const jsEntrar = `(async (u,c)=>{
 const vis=e=>e.getClientRects().length>0;
 const set=(el,v)=>{Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(el,v);
  el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));};
 const p=[...document.querySelectorAll('input[type=password]')].find(vis);
 if(!p) return false;
 const raiz=p.form||document;
 const us=[...raiz.querySelectorAll('input')].find(e=>vis(e)&&['email','text','tel'].includes(e.type));
 if(us) set(us,u);
 set(p,c);
 await new Promise(r=>setTimeout(r,150));
 const b=raiz.querySelector('[type=submit]')||raiz.querySelector('button');
 if(b) b.click(); else if(p.form) p.form.requestSubmit();
 return true;
})`

// entrar inicia sesión si la página muestra un login. true = no había
// login o ya se entró; false = el formulario sigue ahí. Se intenta una
// sola vez, en la primera página que lo muestre: la hoja de componentes
// va antes que las rutas y suele ser pública.
func (s *sesion) entrar(ctx context.Context) bool {
	hay, err := s.evaluar(ctx, jsHayClave)
	if err != nil || !hay {
		return true
	}
	s.probado = true
	u, _ := json.Marshal(s.usuario)
	c, _ := json.Marshal(s.clave)
	_, _ = s.evaluar(ctx, fmt.Sprintf("%s(%s,%s)", jsEntrar, u, c))
	for fin := time.Now().Add(10 * time.Second); time.Now().Before(fin) && ctx.Err() == nil; {
		pausa(ctx, 500*time.Millisecond)
		if hay, err := s.evaluar(ctx, jsHayClave); err == nil && !hay {
			return true
		}
	}
	return false
}

func (s *sesion) capturar(url, foto string, ancho, alto int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := s.llamar(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{"width": ancho, "height": alto, "deviceScaleFactor": escala(ancho), "mobile": false}); err != nil {
		return err
	}
	if err := s.ir(ctx, url); err != nil {
		return err
	}
	if !s.probado {
		if !s.entrar(ctx) {
			fmt.Fprintf(s.registro, "loom: la cuenta de capturas no pudo entrar · revisa que la semilla cree $SCREENS_USER\n")
		} else if s.probado {
			if err := s.ir(ctx, url); err != nil {
				return err
			}
		}
	}
	r, err := s.llamar(ctx, "Page.captureScreenshot", map[string]any{"format": "png"})
	if err != nil {
		return err
	}
	var d struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(r, &d); err != nil {
		return err
	}
	png, err := base64.StdEncoding.DecodeString(d.Data)
	if err != nil || len(png) == 0 {
		return errors.New(idioma.T("el navegador no escribió la captura"))
	}
	return os.WriteFile(foto, png, 0o644)
}
