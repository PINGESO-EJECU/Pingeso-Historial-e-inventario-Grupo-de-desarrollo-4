// Package config lee y valida la configuración desde variables de entorno (DAS §5).
// Si falta una variable obligatoria el proceso no arranca.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

type Config struct {
	Host            string // vacío = todas las interfaces (contenedor); 127.0.0.1 en local
	Puerto          string
	Entorno         string // dev | test | prod
	DatabaseURL     string
	AuthJWKSURL     string
	VentasURL       string
	StockURL        string
	ProductosURL    string
	FrontendURL     string
	TZ              string
	CookieSesion    string
	TimeoutExternos time.Duration
}

func (c Config) EsProd() bool { return c.Entorno == "prod" }

// Cargar lee el entorno. Devuelve todos los problemas juntos para corregirlos de una vez.
func Cargar() (Config, error) {
	var errs []error
	obligatoria := func(nombre string) string {
		v := strings.TrimSpace(os.Getenv(nombre))
		if v == "" {
			errs = append(errs, fmt.Errorf("falta la variable obligatoria %s", nombre))
		}
		return v
	}
	urlObligatoria := func(nombre string) string {
		v := obligatoria(nombre)
		if v == "" {
			return v
		}
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, fmt.Errorf("%s debe ser una URL http(s) válida", nombre))
		}
		return strings.TrimRight(v, "/")
	}

	productosURL := strings.TrimSpace(os.Getenv("PRODUCTOS_URL"))
	if productosURL != "" {
		u, err := url.Parse(productosURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			errs = append(errs, errors.New("PRODUCTOS_URL debe ser una URL http(s) válida"))
		}
		productosURL = strings.TrimRight(productosURL, "/")
	}

	c := Config{
		Host:         strings.TrimSpace(os.Getenv("API_HOST")),
		Puerto:       obligatoria("API_PORT"),
		Entorno:      obligatoria("API_ENV"),
		DatabaseURL:  obligatoria("DATABASE_URL"),
		AuthJWKSURL:  urlObligatoria("AUTH_JWKS_URL"),
		VentasURL:    urlObligatoria("VENTAS_URL"),
		StockURL:     urlObligatoria("STOCK_URL"),
		ProductosURL: productosURL,
		FrontendURL:  urlObligatoria("FRONTEND_URL"),
		TZ:           obligatoria("TZ"),
		CookieSesion: valorO("AUTH_COOKIE_NAME", "sesion"),
	}
	if c.Entorno != "" && !slices.Contains([]string{"dev", "test", "prod"}, c.Entorno) {
		errs = append(errs, errors.New("API_ENV debe ser dev, test o prod"))
	}
	if c.TZ != "" {
		if _, err := time.LoadLocation(c.TZ); err != nil {
			errs = append(errs, fmt.Errorf("TZ inválida: %q", c.TZ))
		}
	}
	timeout, err := time.ParseDuration(valorO("EXTERNOS_TIMEOUT", "5s"))
	if err != nil || timeout <= 0 {
		errs = append(errs, errors.New("EXTERNOS_TIMEOUT debe ser una duración positiva (ej. 5s)"))
	}
	c.TimeoutExternos = timeout
	return c, errors.Join(errs...)
}

func valorO(nombre, porDefecto string) string {
	if v := strings.TrimSpace(os.Getenv(nombre)); v != "" {
		return v
	}
	return porDefecto
}
