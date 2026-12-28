package handler

import (
	"database/sql"
	"encoding/json"

	"github.com/gofiber/fiber/v3"
)

type EntrenamientoAsignado struct {
	ID                   int64           `json:"id"`
	FechaProgramada      string          `json:"fecha_programada"`
	Disciplina           string          `json:"disciplina"`
	Titulo               *string         `json:"titulo"`
	Notas                *string         `json:"notas"`
	CreadoPor            *string         `json:"creado_por"`
	AsignadoDirectamente bool            `json:"asignado_directamente"`
	Grupos               json.RawMessage `json:"grupos"`
	Completado           *bool           `json:"completado"`
	FechaRealizacion     *string         `json:"fecha_realizacion"`
	DistanciaKm          *float64        `json:"distancia_km"`
	Esfuerzo             *int64          `json:"esfuerzo"`
	Comentario           *string         `json:"comentario"`
}

// VerEntrenamientosAsignados llama a sp_ver_entrenamientos_asignados (GET /calendario?desde=&hasta= · 200).
func (h *Handler) VerEntrenamientosAsignados(c fiber.Ctx) error {
	lista := []EntrenamientoAsignado{}

	err := h.DB.Consultar(c.Context(),
		"CALL sp_ver_entrenamientos_asignados(?, ?, ?)",
		[]any{usuarioSesion(c), queryOpt(c, "desde"), queryOpt(c, "hasta")},
		func(r *sql.Rows) error {
			var (
				a      EntrenamientoAsignado
				grupos []byte
			)
			if err := r.Scan(
				&a.ID,
				&a.FechaProgramada,
				&a.Disciplina,
				&a.Titulo,
				&a.Notas,
				&a.CreadoPor,
				&a.AsignadoDirectamente,
				&grupos,
				&a.Completado,
				&a.FechaRealizacion,
				&a.DistanciaKm,
				&a.Esfuerzo,
				&a.Comentario,
			); err != nil {
				return err
			}
			a.Grupos = rawJSONArray(grupos)
			lista = append(lista, a)
			return nil
		},
	)
	if err != nil {
		return err
	}
	return c.JSON(lista)
}

type RegistrarRealizadoReq struct {
	Completado       *bool    `json:"completado"`
	FechaRealizacion *string  `json:"fecha_realizacion"`
	DistanciaKm      *float64 `json:"distancia_km"`
	Esfuerzo         *int64   `json:"esfuerzo"`
	Comentario       *string  `json:"comentario"`
}

// RegistrarEntrenamientoRealizado llama a sp_registrar_entrenamiento_realizado
// (POST /entrenamientos/:id/registro · 201).
func (h *Handler) RegistrarEntrenamientoRealizado(c fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var in RegistrarRealizadoReq
	if err := leerJSON(c, &in); err != nil {
		return err
	}

	err = h.DB.Ejecutar(c.Context(),
		"CALL sp_registrar_entrenamiento_realizado(?, ?, ?, ?, ?, ?, ?)",
		usuarioSesion(c), id, in.Completado, in.FechaRealizacion, in.DistanciaKm, in.Esfuerzo, in.Comentario,
	)
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusCreated)
}

type RegistroEntrenamiento struct {
	NombreUsuario    string   `json:"nombre_usuario"`
	Completado       bool     `json:"completado"`
	FechaRealizacion *string  `json:"fecha_realizacion"`
	DistanciaKm      *float64 `json:"distancia_km"`
	Esfuerzo         *int64   `json:"esfuerzo"`
	Comentario       *string  `json:"comentario"`
	RegistradoEn     string   `json:"registrado_en"`
}

// VerRegistrosEntrenamiento llama a sp_ver_registros_entrenamiento
// (GET /entrenamientos/:id/registros · 200).
func (h *Handler) VerRegistrosEntrenamiento(c fiber.Ctx) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}

	lista := []RegistroEntrenamiento{}
	err = h.DB.Consultar(c.Context(),
		"CALL sp_ver_registros_entrenamiento(?, ?)",
		[]any{usuarioSesion(c), id},
		func(r *sql.Rows) error {
			var reg RegistroEntrenamiento
			if err := r.Scan(
				&reg.NombreUsuario,
				&reg.Completado,
				&reg.FechaRealizacion,
				&reg.DistanciaKm,
				&reg.Esfuerzo,
				&reg.Comentario,
				&reg.RegistradoEn,
			); err != nil {
				return err
			}
			lista = append(lista, reg)
			return nil
		},
	)
	if err != nil {
		return err
	}
	return c.JSON(lista)
}
