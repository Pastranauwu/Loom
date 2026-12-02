//go:build !windows

package capturas

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// Una app con login: sin la cuenta de capturas "/" redirige a /login. La
// sesión debe entrar y fotografiar "/" ya autenticada.
func TestSesionEntraAlLogin(t *testing.T) {
	nav := Navegador()
	if nav == "" {
		t.Skip("sin navegador headless")
	}
	var conCookie atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		switch {
		case r.URL.Path == "/login" && r.Method == http.MethodPost:
			_ = r.ParseForm()
			if r.Form.Get("email") == UsuarioCapturas && r.Form.Get("password") == ClaveCapturas {
				http.SetCookie(w, &http.Cookie{Name: "s", Value: "1", Path: "/"})
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			http.Error(w, "no", http.StatusUnauthorized)
		case r.URL.Path == "/login":
			_, _ = w.Write([]byte(`<form method=post><input type=email name=email><input type=password name=password><button>Entrar</button></form>`))
		default:
			if _, err := r.Cookie("s"); err != nil {
				http.Redirect(w, r, "/login", http.StatusFound)
				return
			}
			conCookie.Store(true)
			_, _ = w.Write([]byte(`<h1>Panel</h1>`))
		}
	}))
	defer srv.Close()

	var reg strings.Builder
	cap, cerrar, err := iniciarSesion(context.Background(), nav, UsuarioCapturas, ClaveCapturas, &reg)
	if err != nil {
		t.Fatal(err)
	}
	defer cerrar()
	foto := filepath.Join(t.TempDir(), "inicio.png")
	if err := cap(srv.URL+"/", foto, 390, 844); err != nil {
		t.Fatal(err)
	}
	if !conCookie.Load() {
		t.Fatalf("/ no se sirvió con sesión · registro: %s", reg.String())
	}
	if st, err := os.Stat(foto); err != nil || st.Size() == 0 {
		t.Fatalf("falta el PNG: %v", err)
	}
}
