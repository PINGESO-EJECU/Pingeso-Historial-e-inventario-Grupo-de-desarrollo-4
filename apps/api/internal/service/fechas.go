package service

import (
	"time"
	_ "time/tzdata" // la zona de negocio no depende de los datos de zona del sistema
)

// ZonaNegocio es la zona en la que se interpretan las fechas civiles (días) de los filtros
// y reportes. Es fija: el resultado NO depende del TZ de la máquina (DAS §9).
var ZonaNegocio = func() *time.Location {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		panic(err)
	}
	return loc
}()

const (
	formatoFecha   = "2006-01-02"
	maxDiasRango   = 366
	diasPorDefecto = 30
)

// Fecha civil (sin hora) representada en UTC a medianoche, para aritmética de días exacta.
type Fecha struct{ t time.Time }

func ParsearFecha(s string) (Fecha, error) {
	t, err := time.Parse(formatoFecha, s)
	if err != nil {
		return Fecha{}, err
	}
	return Fecha{t}, nil
}

// FechaDe devuelve el día civil, en la zona de negocio, en que ocurrió el instante t.
func FechaDe(t time.Time) Fecha {
	y, m, d := t.In(ZonaNegocio).Date()
	return Fecha{time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func (f Fecha) String() string        { return f.t.Format(formatoFecha) }
func (f Fecha) SumarDias(n int) Fecha { return Fecha{f.t.AddDate(0, 0, n)} }
func (f Fecha) Antes(o Fecha) bool    { return f.t.Before(o.t) }
func (f Fecha) DiasHasta(o Fecha) int { return int(o.t.Sub(f.t).Hours() / 24) }
func (f Fecha) EsCero() bool          { return f.t.IsZero() }
func (f Fecha) Equal(o Fecha) bool    { return f.t.Equal(o.t) }

// Inicio devuelve el primer instante del día en la zona de negocio. Si la medianoche no
// existe por cambio de horario, time.Date la normaliza al primer instante válido.
func (f Fecha) Inicio() time.Time {
	y, m, d := f.t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, ZonaNegocio)
}

// Rango de días civiles, ambos inclusive.
type Rango struct {
	Desde Fecha
	Hasta Fecha
}

// Instantes devuelve el intervalo semiabierto [inicio de Desde, inicio del día siguiente a Hasta).
func (r Rango) Instantes() (time.Time, time.Time) {
	return r.Desde.Inicio(), r.Hasta.SumarDias(1).Inicio()
}

func (r Rango) Dias() int { return r.Desde.DiasHasta(r.Hasta) + 1 }

func (r Rango) Contiene(t time.Time) bool {
	ini, fin := r.Instantes()
	return !t.Before(ini) && t.Before(fin)
}

// resolverRango aplica los valores por defecto (últimos 30 días hasta hoy) y valida el rango.
func resolverRango(desde, hasta string, ahora time.Time) (Rango, error) {
	var r Rango
	var err error
	if hasta == "" {
		r.Hasta = FechaDe(ahora)
	} else if r.Hasta, err = ParsearFecha(hasta); err != nil {
		return Rango{}, ErrValidacion("hasta", "hasta debe tener formato AAAA-MM-DD")
	}
	if desde == "" {
		r.Desde = r.Hasta.SumarDias(-(diasPorDefecto - 1))
	} else if r.Desde, err = ParsearFecha(desde); err != nil {
		return Rango{}, ErrValidacion("desde", "desde debe tener formato AAAA-MM-DD")
	}
	if r.Hasta.Antes(r.Desde) {
		return Rango{}, ErrValidacion("hasta", "hasta no puede ser anterior a desde")
	}
	if r.Dias() > maxDiasRango {
		return Rango{}, ErrValidacion("desde", "el rango no puede superar 366 días")
	}
	return r, nil
}
