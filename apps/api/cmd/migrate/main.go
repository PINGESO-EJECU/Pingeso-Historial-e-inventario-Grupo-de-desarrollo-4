// Comando migrate: aplica las migraciones de db/migrations sobre DATABASE_URL (DAS §4 y §5).
//
//	migrate          aplica las migraciones pendientes (igual que `migrate up`)
//	migrate status   muestra qué migraciones están aplicadas
//	migrate down     revierte la última migración
//
// Usa goose v3.24.1 como librería y se compila con el go.mod/go.sum del servicio, así que sus
// dependencias son las mismas versiones fijadas y escaneadas que las de la API, sin los drivers
// de otras bases de datos que trae el binario de goose. La imagen `migrate` no necesita shell.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Carpeta de migraciones dentro de la imagen. MIGRACIONES_DIR la cambia (por ejemplo, en local).
const dirPorDefecto = "/app/db/migrations"

func main() {
	comando := "up"
	if len(os.Args) > 1 {
		comando = os.Args[1]
	}
	if err := ejecutar(comando, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func ejecutar(comando string, salida io.Writer) error {
	if comando != "up" && comando != "status" && comando != "down" {
		return fmt.Errorf("comando desconocido %q (use up, status o down)", comando)
	}
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("falta la variable DATABASE_URL")
	}
	dir := os.Getenv("MIGRACIONES_DIR")
	if dir == "" {
		dir = dirPorDefecto
	}

	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancelar()

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return fmt.Errorf("abrir base de datos: %w", err)
	}
	defer db.Close()

	prov, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))
	if err != nil {
		return fmt.Errorf("leer migraciones de %s: %w", dir, err)
	}

	switch comando {
	case "status":
		estados, err := prov.Status(ctx)
		if err != nil {
			return err
		}
		for _, e := range estados {
			fmt.Fprintf(salida, "%-10s %s\n", e.State, e.Source.Path)
		}
		return nil
	case "down":
		r, err := prov.Down(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(salida, "revertida %s\n", r.Source.Path)
		return nil
	default:
		resultados, err := prov.Up(ctx)
		if err != nil {
			return err
		}
		for _, r := range resultados {
			fmt.Fprintf(salida, "aplicada %s (%s)\n", r.Source.Path, r.Duration.Round(time.Millisecond))
		}
		v, err := prov.GetDBVersion(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(salida, "base de datos en la versión %d\n", v)
		return nil
	}
}
