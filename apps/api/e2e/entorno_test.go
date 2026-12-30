// Package e2e prueba el binario real de la API contra PostgreSQL real (DAS §9).
//
// Base de datos: si TEST_DATABASE_URL está definida (URL de un usuario que puede crear bases)
// se usa esa instancia; si no, se levanta postgres:17.11 con Testcontainers.
// Cada prueba crea su propia base, aplica las migraciones goose y la elimina al terminar.
// Los servicios externos (Ventas, Stock, Identidad) se simulan con internal/mockexternos.
//
// Si GOCOVERDIR está definida, el binario (compilado con -cover) deja ahí su cobertura.
package e2e

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"historial-inventario/apps/api/internal/mockexternos"
)

var (
	binario        string // ruta del binario de la API compilado con -cover
	binarioMigrate string // ruta del comando migrate (imagen migrate) compilado con -cover
	adminURL       string // URL con permiso para crear bases
)

func TestMain(m *testing.M) {
	os.Exit(ejecutarPruebas(m))
}

func ejecutarPruebas(m *testing.M) int {
	dir, err := os.MkdirTemp("", "e2e-historial-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)

	binario = filepath.Join(dir, "historial")
	binarioMigrate = filepath.Join(dir, "migrate")
	if runtime.GOOS == "windows" {
		binario += ".exe"
		binarioMigrate += ".exe"
	}
	for salida, paquete := range map[string]string{binario: "./cmd/api", binarioMigrate: "./cmd/migrate"} {
		build := exec.Command("go", "build", "-cover", "-o", salida, paquete)
		build.Dir = ".."
		build.Stdout, build.Stderr = os.Stdout, os.Stderr
		if err := build.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "no se pudo compilar", paquete+":", err)
			return 1
		}
	}

	adminURL = os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		ctx := context.Background()
		c, err := tcpostgres.Run(ctx, "postgres:17.11",
			tcpostgres.WithDatabase("postgres"), tcpostgres.WithUsername("postgres"),
			tcpostgres.WithPassword("postgres"), tcpostgres.BasicWaitStrategies())
		if err != nil {
			fmt.Fprintln(os.Stderr, "e2e requiere TEST_DATABASE_URL o Docker para Testcontainers:", err)
			return 1
		}
		defer func() { _ = c.Terminate(ctx) }()
		if adminURL, err = c.ConnectionString(ctx, "sslmode=disable"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return m.Run()
}

// Entorno es una API levantada con base propia y mocks externos.
type Entorno struct {
	t     *testing.T
	URL   string
	Mock  *mockexternos.Mock
	DB    *pgxpool.Pool
	http  *http.Client
	logs  *bufferSeguro
	token map[string]string
}

type bufferSeguro struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *bufferSeguro) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *bufferSeguro) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// levantar crea la base, migra, inicia los mocks y el binario, y espera /readyz.
func levantar(t *testing.T, datos mockexternos.Datos) *Entorno {
	t.Helper()
	ctx := context.Background()
	dbURL := crearBase(t)

	mock := mockexternos.Nuevo(datos, "semilla-e2e")
	srvMock := httptest.NewServer(mock.Handler())
	t.Cleanup(srvMock.Close)

	puerto := puertoLibre(t)
	logs := &bufferSeguro{}
	cmd := exec.Command(binario)
	cmd.Env = append(os.Environ(),
		"API_HOST=127.0.0.1",
		"API_PORT="+puerto,
		"API_ENV=test",
		"DATABASE_URL="+dbURL,
		"AUTH_JWKS_URL="+srvMock.URL+"/.well-known/jwks.json",
		"VENTAS_URL="+srvMock.URL,
		"STOCK_URL="+srvMock.URL,
		"PRODUCTOS_URL="+srvMock.URL,
		"FRONTEND_URL=http://localhost:5140",
		"TZ="+zonaProceso(),
		"EXTERNOS_TIMEOUT=500ms",
	)
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		t.Fatalf("iniciar binario: %v", err)
	}
	t.Cleanup(func() {
		// Cierre ordenado: así el binario -cover escribe su cobertura. Windows no permite
		// enviar Ctrl+C a otro proceso, así que allí se termina directamente (sin cobertura).
		if runtime.GOOS == "windows" {
			_ = cmd.Process.Kill()
		} else {
			_ = cmd.Process.Signal(os.Interrupt)
		}
		hecho := make(chan struct{})
		go func() { _ = cmd.Wait(); close(hecho) }()
		select {
		case <-hecho:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
		}
		if t.Failed() {
			t.Logf("logs de la API:\n%s", logs.String())
		}
	})

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	e := &Entorno{
		t: t, URL: "http://127.0.0.1:" + puerto, Mock: mock, DB: pool,
		http: &http.Client{Timeout: 10 * time.Second}, logs: logs, token: map[string]string{},
	}
	for _, p := range mockexternos.NombresPerfiles {
		e.token[p] = mock.TokenPerfil(p)
	}
	e.esperarListo()
	return e
}

func zonaProceso() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	return "America/Santiago"
}

func (e *Entorno) esperarListo() {
	limite := time.Now().Add(15 * time.Second)
	for time.Now().Before(limite) {
		res, err := e.http.Get(e.URL + "/readyz")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	e.t.Fatalf("la API no quedó lista. Logs:\n%s", e.logs.String())
}

func crearBase(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, adminURL)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	nombre := "e2e_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+nombre); err != nil {
		t.Fatalf("crear base: %v", err)
	}
	t.Cleanup(func() {
		a, err := pgxpool.New(context.Background(), adminURL)
		if err != nil {
			return
		}
		defer a.Close()
		_, _ = a.Exec(context.Background(), "DROP DATABASE IF EXISTS "+nombre+" WITH (FORCE)")
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + nombre
	dbURL := u.String()

	// Se migra con el mismo comando que usa la imagen migrate (cmd/migrate).
	if salida, err := migrar(dbURL, "up"); err != nil {
		t.Fatalf("migrar: %v\n%s", err, salida)
	}
	return dbURL
}

// migrar ejecuta el comando migrate sobre la base indicada y devuelve su salida.
func migrar(dbURL string, args ...string) (string, error) {
	cmd := exec.Command(binarioMigrate, args...)
	cmd.Env = append(os.Environ(), "DATABASE_URL="+dbURL, "MIGRACIONES_DIR=../db/migrations")
	salida, err := cmd.CombinedOutput()
	return string(salida), err
}

func puertoLibre(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, p, _ := net.SplitHostPort(l.Addr().String())
	return p
}

// Respuesta simplificada.
type Respuesta struct {
	Estado     int
	Cuerpo     []byte
	Encabezado http.Header
}

func (r Respuesta) JSON(v any) {
	if err := json.Unmarshal(r.Cuerpo, v); err != nil {
		panic(fmt.Sprintf("json inválido (%d): %s", r.Estado, r.Cuerpo))
	}
}

// Detalle devuelve el campo detail de un problem+json.
func (r Respuesta) Detalle() string {
	var p struct {
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(r.Cuerpo, &p)
	return p.Detail
}

type opcion func(*http.Request)

func conEncabezado(k, v string) opcion { return func(r *http.Request) { r.Header.Set(k, v) } }

// Pedir hace una request autenticada como el perfil dado ("" = sin token).
func (e *Entorno) Pedir(perfil, metodo, ruta string, cuerpo any, opts ...opcion) Respuesta {
	e.t.Helper()
	var body io.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		if err != nil {
			e.t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(metodo, e.URL+ruta, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if perfil != "" {
		req.Header.Set("Authorization", "Bearer "+e.token[perfil])
	}
	for _, o := range opts {
		o(req)
	}
	res, err := e.http.Do(req)
	if err != nil {
		e.t.Fatalf("%s %s: %v", metodo, ruta, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return Respuesta{Estado: res.StatusCode, Cuerpo: b, Encabezado: res.Header}
}

// Reporte arma el informe determinista en Markdown que se compara con el golden.
type Reporte struct{ b strings.Builder }

func (r *Reporte) Seccion(titulo string)         { fmt.Fprintf(&r.b, "\n## %s\n\n", titulo) }
func (r *Reporte) Linea(format string, a ...any) { fmt.Fprintf(&r.b, format+"\n", a...) }
func (r *Reporte) String() string                { return strings.TrimLeft(r.b.String(), "\n") }
