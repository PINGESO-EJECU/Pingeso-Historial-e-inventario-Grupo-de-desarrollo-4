// Comando mock-externos: simula Ventas (Grupo 9), Stock (Grupo 8) e Identidad (Grupo 6)
// para desarrollo local mientras esos servicios no estén disponibles. NO se despliega.
//
// Además de los endpoints de los contratos temporales expone, solo para desarrollo:
//
//	GET /dev/token?perfil=administrador   emite un JWT y lo deja en la cookie "sesion"
package main

import (
	"encoding/json"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"historial-inventario/apps/api/internal/mockexternos"
)

func main() {
	puerto := flag.String("puerto", "5149", "puerto local del mock")
	host := flag.String("host", "127.0.0.1", "interfaz donde escucha (0.0.0.0 dentro de un contenedor)")
	flag.Parse()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("servicio", "mock-externos")

	m := mockexternos.Nuevo(mockexternos.DatosDemo(), "semilla-desarrollo-local")
	mux := http.NewServeMux()
	mux.Handle("/", m.Handler())
	mux.HandleFunc("GET /dev/token", func(w http.ResponseWriter, r *http.Request) {
		perfil := r.URL.Query().Get("perfil")
		if perfil == "" {
			perfil = "administrador"
		}
		permisos, ok := mockexternos.Perfiles[perfil]
		if !ok {
			http.Error(w, "perfil desconocido; use uno de: administrador, contador, bodeguero, vendedor, sin-permisos",
				http.StatusBadRequest)
			return
		}
		token := m.TokenPerfil(perfil)
		// Las cookies no distinguen puerto: la API en localhost:5141 también la recibe.
		http.SetCookie(w, &http.Cookie{
			Name: "sesion", Value: token, Path: "/", HttpOnly: true, Secure: true,
			SameSite: http.SameSiteLaxMode, MaxAge: 8 * 3600,
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"perfil": perfil, "permisos": permisos, "token": token})
	})

	srv := &http.Server{Addr: net.JoinHostPort(*host, *puerto), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	logger.Info("mock escuchando", "url", "http://localhost:"+*puerto,
		"token", "GET /dev/token?perfil=administrador")
	if err := srv.ListenAndServe(); err != nil {
		logger.Error("mock terminó", "error", err.Error())
		os.Exit(1)
	}
}
