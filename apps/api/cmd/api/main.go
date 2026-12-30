// Comando api: servicio de Historial e inventario (Grupo 4).
//
//	api              levanta el servidor HTTP (configuración por variables de entorno)
//	api openapi [archivo]      escribe el contrato OpenAPI 3.1 (en stdout si no hay archivo)
//	api openapi-3.0 [archivo]  escribe el contrato degradado a OpenAPI 3.0.3 (para oapi-codegen)
//	api openapi-html [archivo] escribe una página HTML de referencia con el contrato incluido
//	api healthcheck            consulta GET /healthz local (para HEALTHCHECK de la imagen, que no tiene shell)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"historial-inventario/apps/api/internal/api"
	"historial-inventario/apps/api/internal/auth"
	"historial-inventario/apps/api/internal/config"
	"historial-inventario/apps/api/internal/externos"
	"historial-inventario/apps/api/internal/externos/productos"
	"historial-inventario/apps/api/internal/externos/stock"
	"historial-inventario/apps/api/internal/externos/ventas"
	"historial-inventario/apps/api/internal/service"
	"historial-inventario/apps/api/internal/store"
)

const nombreServicio = "historial-inventario"

// version se fija al compilar: -ldflags="-X main.version=$VERSION".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if len(os.Args) > 1 {
		if err := exportarContrato(os.Args[1], os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("servicio", nombreServicio, "version", version)
	slog.SetDefault(logger)
	if err := ejecutar(); err != nil {
		logger.Error("el servicio terminó con error", "error", err.Error())
		os.Exit(1)
	}
}

// healthcheck consulta /healthz del propio proceso. La imagen de runtime es distroless (sin
// shell ni curl), así que el HEALTHCHECK de Docker y de Compose invoca este subcomando.
func healthcheck() int {
	puerto := os.Getenv("API_PORT")
	if puerto == "" {
		puerto = "8080"
	}
	cliente := http.Client{Timeout: 3 * time.Second}
	resp, err := cliente.Get("http://127.0.0.1:" + puerto + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthz respondió", resp.StatusCode)
		return 1
	}
	return 0
}

func exportarContrato(cmd string, args []string) error {
	a := api.Contrato()
	var (
		b   []byte
		err error
	)
	switch cmd {
	case "openapi":
		b, err = a.OpenAPI().YAML()
	case "openapi-3.0":
		b, err = a.OpenAPI().DowngradeYAML()
	case "openapi-html":
		b, err = paginaReferencia(a.OpenAPI())
	default:
		return fmt.Errorf("comando desconocido %q (use: openapi | openapi-3.0 | openapi-html)", cmd)
	}
	if err != nil {
		return err
	}
	if len(args) > 0 { // escribir a archivo evita que PowerShell 5.1 lo convierta a UTF-16
		return os.WriteFile(args[0], b, 0o644)
	}
	_, err = os.Stdout.Write(b)
	return err
}

// paginaReferencia arma una página autocontenida (el contrato va incrustado) que se abre con
// doble clic, sin levantar el servicio. Usa la misma versión de Stoplight Elements que Huma.
func paginaReferencia(oa *huma.OpenAPI) ([]byte, error) {
	spec, err := json.Marshal(oa) // json.Marshal escapa '<', así que no puede cerrar el <script>
	if err != nil {
		return nil, err
	}
	titulo := html.EscapeString(oa.Info.Title + " v" + oa.Info.Version)
	return []byte(`<!doctype html>
<html lang="es">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>` + titulo + `</title>
    <!-- Generado con: api openapi-html. No editar a mano. -->
    <link href="https://unpkg.com/@stoplight/elements@9.0.0/styles.min.css" rel="stylesheet" />
    <script src="https://unpkg.com/@stoplight/elements@9.0.0/web-components.min.js"
      integrity="sha256-Tqvw1qE2abI+G6dPQBc5zbeHqfVwGoamETU3/TSpUw4=" crossorigin="anonymous"></script>
  </head>
  <body style="height: 100vh; margin: 0">
    <elements-api id="referencia" router="hash" layout="sidebar" tryItCredentialsPolicy="include"></elements-api>
    <script>
      document.getElementById("referencia").apiDescriptionDocument = ` + string(spec) + `;
    </script>
  </body>
</html>
`), nil
}

func ejecutar() error {
	cfg, err := config.Cargar()
	if err != nil {
		return fmt.Errorf("configuración inválida:\n%w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("conexión a PostgreSQL: %w", err)
	}
	defer pool.Close()

	validador, err := auth.NuevoValidador(ctx, cfg.AuthJWKSURL)
	if err != nil {
		return err
	}
	hc := externos.NuevoClienteHTTP(cfg.TimeoutExternos)
	fuenteVentas, err := ventas.NuevoAdaptador(cfg.VentasURL, hc)
	if err != nil {
		return err
	}
	fuenteStock, err := stock.NuevoAdaptador(cfg.StockURL, hc)
	if err != nil {
		return err
	}
	var fuenteProductos service.FuenteProductos
	if cfg.ProductosURL != "" {
		fuenteProductos, err = productos.NuevoAdaptador(cfg.ProductosURL, hc)
		if err != nil {
			return err
		}
	}

	svc := service.Nuevo(service.Dependencias{
		Ventas: fuenteVentas, Stock: fuenteStock, Productos: fuenteProductos, Repo: store.Nuevo(pool),
	})
	handler, _ := api.Nueva(api.Opciones{
		Entorno:      cfg.Entorno,
		FrontendURL:  cfg.FrontendURL,
		CookieSesion: cfg.CookieSesion,
		Listo: func(ctx context.Context) error {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			return pool.Ping(ctx)
		},
	}, svc, validador)

	srv := &http.Server{
		Addr:              cfg.Host + ":" + cfg.Puerto,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errSrv := make(chan error, 1)
	go func() {
		slog.Info("servicio escuchando", "puerto", cfg.Puerto, "entorno", cfg.Entorno)
		errSrv <- srv.ListenAndServe()
	}()

	select {
	case err := <-errSrv:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("señal recibida, cerrando")
		apagar, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(apagar); err != nil {
			return fmt.Errorf("cierre: %w", err)
		}
	}
	return nil
}
