# Guía para hacer la API con Go y Fiber

Todo lo necesario para escribir una API sobre la base `planificador`: cómo conectarse, cómo
llamar a cada procedimiento, qué devuelve y qué errores da. La API no necesita SQL propio
ni acceso a las tablas: **cada ruta llama a un procedimiento**.

Los ejemplos están probados con Go 1.27, Fiber v3.8, `go-sql-driver/mysql` v1.11 y MySQL 8.0.

1. [Reglas básicas](#1-reglas-básicas)
2. [Conexión y llamadas](#2-conexión-y-llamadas)
3. [Errores y códigos HTTP](#3-errores-y-códigos-http)
4. [Rutas de ejemplo](#4-rutas-de-ejemplo)
5. [Procedimientos](#5-procedimientos)
6. [Formato de los bloques](#6-formato-de-los-bloques)
7. [Lista de comprobación](#7-lista-de-comprobación)

## 1. Reglas básicas

- **`p_usuario` y `p_admin` salen siempre de la sesión.** La base de datos se fía de ellos:
  si aceptas ese valor del cuerpo o de la URL, cualquiera puede hacerse pasar por otro.
- **En la sesión guarda el `nombre_usuario` que devuelve `sp_login_usuario`**, no lo que
  escribió la persona, que puede ser un email o llevar otras mayúsculas.
- **Los permisos los comprueba la base de datos** (quién administra un grupo, quién es
  entrenador, quién es administrador de la aplicación). No hace falta repetirlos en Go.
- **No llames a los `sp_interno_*`.** La cuenta de la API no tiene permiso.
- **No abras transacciones en Go.** Cada procedimiento abre y cierra la suya.
- **NULL en Go es `nil`.** Usa punteros (`*string`, `*int64`) para lo opcional. Un texto
  vacío no es NULL: una fecha `""` da error y un título `""` al editar borra el título.
- **Fechas:** texto `AAAA-MM-DD`, al enviar y al recibir. Los `TIMESTAMP` llegan como
  `AAAA-MM-DD HH:MM:SS`, en la zona horaria de la conexión.
- **"Hoy" lo decide MySQL** con la zona horaria de la conexión. Comprueba que la del servidor
  es la de tus usuarios; si no, los entrenamientos se bloquearán a deshora.

## 2. Conexión y llamadas

```bash
go get github.com/gofiber/fiber/v3 github.com/go-sql-driver/mysql
```

La contraseña es la que mostró `instalar.sql`. Pásala por variable de entorno (`DB_PASSWORD`)
y no la subas al repositorio. La cuenta es `'planificador_app'@'localhost'`: si la API corre en
otra máquina o contenedor, cambia el host en `permisos.sql` y activa TLS en la conexión
(`cfg.TLSConfig`), porque las contraseñas de los usuarios viajan por ella.

Hay tres formas de llamar, según lo que devuelva el procedimiento:

| Devuelve | Función | Cuidado con |
|---|---|---|
| Nada | `ejecutar` | |
| Un parámetro `OUT` | `crear` | El driver no admite `sql.Out`. Se usa `@id` y se lee **por la misma conexión** |
| Uno o dos resultados | `consultar` | El segundo se lee con `NextResultSet` |

```go
// db.go
package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
)

func abrirDB() (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = "planificador_app"
	cfg.Passwd = os.Getenv("DB_PASSWORD")
	cfg.Net = "tcp"
	cfg.Addr = os.Getenv("DB_ADDR") // por ejemplo 127.0.0.1:3306
	cfg.DBName = "planificador"
	cfg.ParseTime = false // las fechas llegan como texto, listas para el JSON

	conector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(conector)
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)
	return db, db.Ping()
}

// ErrorNegocio es un error de los procedimientos: su mensaje se puede mostrar.
type ErrorNegocio struct{ Mensaje string }

func (e *ErrorNegocio) Error() string { return e.Mensaje }

func traducir(err error) error {
	var my *mysql.MySQLError
	if errors.As(err, &my) && string(my.SQLState[:]) == "45000" {
		return &ErrorNegocio{my.Message}
	}
	return err
}

// ejecutar: procedimientos que no devuelven nada.
func ejecutar(ctx context.Context, db *sql.DB, call string, args ...any) error {
	_, err := db.ExecContext(ctx, call, args...)
	return traducir(err)
}

// crear: procedimientos con un parámetro OUT. La llamada debe acabar en @id.
func crear(ctx context.Context, db *sql.DB, call string, args ...any) (int64, error) {
	// @id vive en la conexión: las dos sentencias tienen que ir por la misma
	con, err := db.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer con.Close()

	if _, err := con.ExecContext(ctx, call, args...); err != nil {
		return 0, traducir(err)
	}
	var id int64
	err = con.QueryRowContext(ctx, "SELECT @id").Scan(&id)
	return id, err
}

// consultar: procedimientos que devuelven uno o varios resultados.
// Cada función de leer recibe las filas de un resultado, en orden.
func consultar(ctx context.Context, db *sql.DB, call string, args []any, leer ...func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, call, args...)
	if err != nil {
		return traducir(err)
	}
	defer rows.Close()

	for i, f := range leer {
		if i > 0 && !rows.NextResultSet() {
			if err := rows.Err(); err != nil {
				return traducir(err)
			}
			return errors.New("faltan resultados en " + call)
		}
		for rows.Next() {
			if err := f(rows); err != nil {
				return err
			}
		}
		if err := rows.Err(); err != nil {
			return traducir(err)
		}
	}
	return nil
}
```

## 3. Errores y códigos HTTP

Los errores de los procedimientos llegan con SQLSTATE `45000` y un mensaje en español que se
puede enseñar tal cual. Cualquier otro error es técnico: regístralo y responde un 500 genérico.

MySQL no manda un código distinto por cada error, así que el código HTTP se decide por el
mensaje. **Si cambias un mensaje en un `.sql`, cámbialo también aquí.**

| Código | Cuándo |
|---|---|
| 401 | Login incorrecto |
| 403 | Lo prohíben las reglas |
| 404 | No existe, o no es tuyo |
| 409 | Ya existe, o su estado no lo permite |
| 422 | Datos mal rellenados (todo lo que no está en la lista) |
| 429 | Demasiados logins fallidos hoy |
| 503 | Dos operaciones chocaron: se puede reintentar |

```go
// estado.go
package main

import "strings"

var estados = map[string]int{
	"Usuario o contraseña incorrectos": 401,

	"Acción reservada a administradores":               403,
	"Este usuario no te ha autorizado como entrenador": 403,
	"La contraseña actual no es correcta":              403,
	"La debe aceptar el usuario invitado":              403,
	"La debe aceptar la otra persona":                  403,
	"La debe aceptar un administrador":                 403,
	"No puedes eliminar a este miembro":                403,
	"No puedes eliminar esta relación":                 403,
	"No puedes responder a esta petición":              403,
	"No se puede expulsar al creador del grupo":        403,
	"No se puede rebajar el rol del creador del grupo": 403,
	"No tienes permiso sobre este grupo":               403,
	"Solo el creador puede borrar el grupo":            403,
	"Solo puedes enviar peticiones en tu nombre":       403,
	"Solo un administrador puede borrar el grupo":      403,
	"Solo un administrador puede cambiar roles":        403,
	"Solo un administrador puede invitar":              403,

	"El entrenamiento no existe o no es tuyo":       404,
	"El entrenamiento no existe o no tienes acceso": 404,
	"El grupo no existe":                            404,
	"El usuario no existe":                          404,
	"Esa asignación no existe":                      404,
	"Esa relación no existe":                        404,
	"Ese usuario no es miembro del grupo":           404,
	"La plantilla no existe o no es tuya":           404,
	"No existe esa petición":                        404,
	"No tienes asignado ese entrenamiento":          404,

	"El email ya está registrado":                                             409,
	"El entrenamiento ya estaba asignado":                                     409,
	"El nombre de usuario ya existe":                                          409,
	"Esa disciplina ya existe":                                                409,
	"Ese ejercicio ya existe":                                                 409,
	"Ese entrenador ya está autorizado":                                       409,
	"Ese registro ya existe":                                                  409,
	"Ese usuario ya es miembro del grupo":                                     409,
	"Nombra antes otro administrador":                                         409,
	"Ya existe un grupo con ese nombre":                                       409,
	"Ya has registrado este entrenamiento":                                    409,
	"Ya hay una petición pendiente":                                           409,
	"Un entrenamiento asignado para hoy o días pasados no se puede modificar": 409,

	"Demasiados intentos fallidos hoy. Vuelve a intentarlo mañana": 429,
	"Otra operación estaba usando estos datos. Inténtalo de nuevo": 503,
}

// estadoHTTP da el código para un mensaje de la base de datos.
// Lo que no está en la lista son datos mal rellenados: 422.
func estadoHTTP(mensaje string) int {
	if e, ok := estados[mensaje]; ok {
		return e
	}
	if strings.HasPrefix(mensaje, "Error interno") {
		return 500
	}
	return 422
}
```

## 4. Rutas de ejemplo

Una ruta que crea y otra que lista. El resto sigue el mismo patrón.

```go
// http.go
package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/url"

	"github.com/gofiber/fiber/v3"
)

func manejarError(c fiber.Ctx, err error) error {
	var neg *ErrorNegocio
	if errors.As(err, &neg) {
		return c.Status(estadoHTTP(neg.Mensaje)).JSON(fiber.Map{"error": neg.Mensaje})
	}
	var fe *fiber.Error // rutas inexistentes, JSON mal formado...
	if errors.As(err, &fe) {
		return c.Status(fe.Code).JSON(fiber.Map{"error": fe.Message})
	}
	log.Println(err) // el detalle, solo en el registro del servidor
	return c.Status(500).JSON(fiber.Map{"error": "Error interno"})
}

// ruta devuelve un parámetro de la URL ya decodificado ("Club%20A" -> "Club A").
func ruta(c fiber.Ctx, nombre string) (string, error) {
	v, err := url.PathUnescape(c.Params(nombre))
	if err != nil {
		return "", fiber.ErrBadRequest
	}
	return v, nil
}

// textoJSON prepara p_bloques: el JSON como texto, o NULL si no se envió.
func textoJSON(b json.RawMessage) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

type NuevoEntrenamiento struct {
	Disciplina string          `json:"disciplina"`
	Fecha      *string         `json:"fecha_programada"`
	Titulo     *string         `json:"titulo"`
	Notas      *string         `json:"notas"`
	Bloques    json.RawMessage `json:"bloques"`
}

func crearEntrenamiento(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		var in NuevoEntrenamiento
		if err := c.Bind().JSON(&in); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "JSON no válido")
		}
		usuario := c.Locals("usuario").(string) // lo puso el middleware de sesión

		id, err := crear(c.Context(), db, "CALL sp_crear_entrenamiento(?, ?, ?, ?, ?, ?, @id)",
			usuario, in.Disciplina, in.Fecha, in.Titulo, in.Notas, textoJSON(in.Bloques))
		if err != nil {
			return err
		}
		return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
	}
}

type Asignado struct {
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

func verAsignados(db *sql.DB) fiber.Handler {
	return func(c fiber.Ctx) error {
		lista := []Asignado{} // no nil: sin filas debe salir [] y no null
		err := consultar(c.Context(), db, "CALL sp_ver_entrenamientos_asignados(?, ?, ?)",
			[]any{c.Locals("usuario"), c.Query("desde"), c.Query("hasta")},
			func(r *sql.Rows) error {
				var a Asignado
				err := r.Scan(&a.ID, &a.FechaProgramada, &a.Disciplina, &a.Titulo, &a.Notas,
					&a.CreadoPor, &a.AsignadoDirectamente, &a.Grupos, &a.Completado,
					&a.FechaRealizacion, &a.DistanciaKm, &a.Esfuerzo, &a.Comentario)
				lista = append(lista, a)
				return err
			})
		if err != nil {
			return err
		}
		return c.JSON(lista)
	}
}
```

```go
// main.go
package main

import (
	"log"
	"os"

	"github.com/gofiber/fiber/v3"
)

// sesion debe comprobar el token o la cookie y guardar el nombre de usuario.
// PENDIENTE: mientras no se implemente, rechaza todas las peticiones.
func sesion(c fiber.Ctx) error {
	usuario := "" // sácalo de la sesión, nunca del cuerpo, la URL o una cabecera sin firmar
	if usuario == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "Inicia sesión")
	}
	c.Locals("usuario", usuario)
	return c.Next()
}

func main() {
	db, err := abrirDB()
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	app := fiber.New(fiber.Config{ErrorHandler: manejarError})

	// Públicas: registro y login, antes de app.Use(sesion)

	app.Use(sesion)
	app.Post("/entrenamientos", crearEntrenamiento(db))
	app.Get("/calendario", verAsignados(db))

	log.Fatal(app.Listen(os.Getenv("API_ADDR"))) // por ejemplo :3000
}
```

Con Fiber v2 cambia lo siguiente: el paquete es `fiber/v2`, los manejadores reciben
`*fiber.Ctx`, el cuerpo se lee con `c.BodyParser(&in)` y el contexto es `c.UserContext()`.

**Nombres de grupo en la URL:** pueden llevar espacios, acentos y hasta `/`. El cliente debe
codificarlos (`Club%20A`) y la API leerlos con `ruta(c, "grupo")`, porque `c.Params` no los
decodifica. No actives `UnescapePath` en Fiber: un `/` en el nombre rompería la ruta.

## 5. Procedimientos

- Los parámetros van **en el orden de la tabla**.
- **Oblig.**: "No" significa que admite `nil`.
- `p_usuario` y `p_admin` son `VARCHAR(32)` y salen de la sesión.
- Las rutas son una propuesta.
- En **Devuelve**, `?` indica que puede ser NULL: usa un puntero. Los campos se leen con
  `Scan` en el orden escrito.
- En **Errores** solo está lo propio de cada uno. Además, cualquiera puede dar
  `Algún texto es demasiado largo`, `Alguna fecha no es válida` o `Algún número está fuera de rango`.

### 5.1 Cuentas

#### `sp_registrar_usuario`
`POST /usuarios` · pública · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_nombre_usuario` | `string` | Sí | De 3 a 32 caracteres: letras sin acentos, números, `_`, `.`, `-` |
| `p_email` | `string` | Sí | Máximo 255. Se guarda en minúsculas |
| `p_nombre_real` | `*string` | No | Máximo 100 |
| `p_primer_apellido` | `*string` | No | Máximo 100 |
| `p_segundo_apellido` | `*string` | No | Máximo 100 |
| `p_passwd` | `string` | Sí | De 8 a 128 caracteres, sin cifrar: el hash lo hace MySQL |

Errores: `El email ya está registrado`, `El nombre de usuario ya existe`, `Email no válido`,
`Usuario no válido: 3-32 caracteres (letras, números, _ . -)`,
`La contraseña debe tener entre 8 y 128 caracteres`.

#### `sp_login_usuario`
`POST /login` · pública · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_identificador` | `string` | Sí | Nombre de usuario o email |
| `p_passwd` | `string` | Sí | |

Devuelve una fila: `nombre_usuario`, `email_usuario`, `nombre_real?`, `primer_apellido?`,
`segundo_apellido?`, `creado_en`, `es_admin` (`bool`).

Errores: `Usuario o contraseña incorrectos`,
`Demasiados intentos fallidos hoy. Vuelve a intentarlo mañana` (10 fallos por cuenta y día).

#### `sp_cambiar_passwd`
`PUT /yo/passwd` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_passwd_actual` | `string` | Sí | |
| `p_passwd_nueva` | `string` | Sí | De 8 a 128 y distinta de la actual |

Errores: `La contraseña actual no es correcta`,
`La contraseña nueva debe ser distinta de la actual`,
`La contraseña debe tener entre 8 y 128 caracteres`.

### 5.2 Grupos

Roles: `ADMINISTRADOR`, `ENTRENADOR`, `DEPORTISTA`.

#### `sp_crear_grupo`
`POST /grupos` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Queda como creador y administrador |
| `p_nombre_grupo` | `string` | Sí | De 3 a 32 caracteres. Único, sin distinguir mayúsculas ni acentos |
| `p_descripcion` | `*string` | No | Máximo 255 |

Errores: `Ya existe un grupo con ese nombre`,
`El nombre del grupo debe tener entre 3 y 32 caracteres`, `El usuario no existe`.

#### `sp_ver_mis_grupos`
`GET /grupos` · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |

Devuelve **una fila por cada miembro** de cada uno de mis grupos, ordenadas por grupo (agrúpalas
en Go): `nombre_grupo`, `descripcion?`, `mi_rol`, `miembro`, `nombre_real?`, `primer_apellido?`,
`segundo_apellido?`, `rol_miembro`, `es_creador` (`bool`), `fecha_alta`.

#### `sp_borrar_grupo`
`DELETE /grupos/:grupo` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. El creador o, si ya no está, un administrador |
| `p_nombre_grupo` | `string` | Sí | |

Errores: `Solo el creador puede borrar el grupo`, `Solo un administrador puede borrar el grupo`
(también si el grupo no existe).

#### `sp_cambiar_rol`
`PUT /grupos/:grupo/miembros/:usuario/rol` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser administrador del grupo |
| `p_nombre_grupo` | `string` | Sí | |
| `p_nombre_usuario` | `string` | Sí | A quién se le cambia |
| `p_rol` | `string` | Sí | Uno de los tres roles |

Pasar a DEPORTISTA retira del grupo los entrenamientos futuros que creó esa persona.

Errores: `Solo un administrador puede cambiar roles`, `Rol no válido`,
`No se puede rebajar el rol del creador del grupo`, `Ese usuario no es miembro del grupo`,
`Nombra antes otro administrador`.

#### `sp_eliminar_miembro_grupo`
`DELETE /grupos/:grupo/miembros/:usuario` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_nombre_grupo` | `string` | Sí | |
| `p_nombre_usuario` | `string` | Sí | Uno mismo para salir; otro para expulsarlo (solo administradores) |

Si no quedan administradores asciende el miembro más antiguo. Si era el último, se borra el grupo.

Errores: `No puedes eliminar a este miembro`, `No se puede expulsar al creador del grupo`,
`Ese usuario no es miembro del grupo`.

### 5.3 Peticiones

#### `sp_enviar_peticion_grupo`
`POST /grupos/:grupo/peticiones` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_nombre_grupo` | `string` | Sí | |
| `p_nombre_usuario` | `string` | Sí | Uno mismo: solicitud. Otro: invitación (solo administradores) |
| `p_rol` | `*string` | No | Solo en invitaciones. `nil` = DEPORTISTA. Las solicitudes son siempre DEPORTISTA |

Errores: `El grupo no existe`, `El usuario no existe`, `Ese usuario ya es miembro del grupo`,
`Solo un administrador puede invitar`, `Rol no válido`, `Ya hay una petición pendiente`.

#### `sp_responder_peticion_grupo`
`PUT /grupos/:grupo/peticiones/:usuario` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_nombre_grupo` | `string` | Sí | |
| `p_nombre_usuario` | `string` | Sí | Quien entraría en el grupo, no quien responde |
| `p_aceptar` | `*bool` | Sí | `true` acepta; `false` rechaza o cancela |

Una solicitud la acepta un administrador; una invitación, el invitado. Rechazar o cancelar
pueden hacerlo el interesado y cualquier administrador.

Recibe `aceptar` como `*bool`: con `bool`, si el cliente lo olvida se rechazaría la petición;
con `nil` da el error `Indica si aceptas o rechazas`.

Errores: `No existe esa petición`, `No puedes responder a esta petición`,
`La debe aceptar un administrador`, `La debe aceptar el usuario invitado`.

#### `sp_enviar_peticion_entrenador`
`POST /entrenadores/peticiones` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser uno de los dos siguientes |
| `p_deportista` | `string` | Sí | |
| `p_entrenador` | `string` | Sí | |

Errores: `Solo puedes enviar peticiones en tu nombre`, `No puedes ser tu propio entrenador`,
`El usuario no existe`, `Ese entrenador ya está autorizado`, `Ya hay una petición pendiente`.

#### `sp_responder_peticion_entrenador`
`PUT /entrenadores/peticiones` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser uno de los dos siguientes |
| `p_deportista` | `string` | Sí | |
| `p_entrenador` | `string` | Sí | |
| `p_aceptar` | `*bool` | Sí | `true` acepta (solo quien no la envió); `false` rechaza o cancela |

Errores: `No existe esa petición`, `No puedes responder a esta petición`,
`La debe aceptar la otra persona`, `Indica si aceptas o rechazas`.

#### `sp_listar_peticiones`
`GET /peticiones/recibidas` · `consultar` con **dos lectores** · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |

Lo que el usuario tiene por responder.

1. De grupo: `nombre_grupo`, `nombre_usuario`, `tipo` (`SOLICITUD` o `INVITACION`),
   `enviada_por?`, `rol`, `creada_en`.
2. De entrenador: `nombre_deportista`, `nombre_entrenador`, `enviada_por`, `creada_en`.

#### `sp_listar_peticiones_enviadas`
`GET /peticiones/enviadas` · `consultar` con **dos lectores** · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |

Sus peticiones sin respuesta y las invitaciones de los grupos que administra.

1. De grupo: `nombre_grupo`, `nombre_usuario`, `tipo`, `enviada_por?`, `rol`, `creada_en`.
2. De entrenador: `nombre_deportista`, `nombre_entrenador`, `creada_en`.

### 5.4 Entrenadores

#### `sp_ver_mis_entrenadores_deportistas`
`GET /entrenadores` · `consultar` con **dos lectores** · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |

Dos resultados con las mismas columnas, primero mis entrenadores y luego mis deportistas:
`nombre_usuario`, `nombre_real?`, `primer_apellido?`, `segundo_apellido?`, `desde`.

#### `sp_eliminar_entrenador`
`DELETE /entrenadores/:entrenador/deportistas/:deportista` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser uno de los dos siguientes |
| `p_deportista` | `string` | Sí | |
| `p_entrenador` | `string` | Sí | |

Retira al deportista los entrenamientos futuros de ese entrenador. El historial se conserva.

Errores: `No puedes eliminar esta relación`, `Esa relación no existe`.

### 5.5 Entrenamientos

Un entrenamiento **asignado para hoy o antes es historial**: no se edita, borra ni desasigna.

#### `sp_crear_entrenamiento`
`POST /entrenamientos` · `crear` · 201 con el `id`

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_disciplina` | `string` | Sí | Nombre, de `sp_listar_disciplinas` |
| `p_fecha_programada` | `*string` | Sí | `AAAA-MM-DD` |
| `p_titulo` | `*string` | No | Máximo 150 |
| `p_notas` | `*string` | No | |
| `p_bloques` | `string` | Sí | JSON, ver [apartado 6](#6-formato-de-los-bloques) |
| `p_entrenamiento_id` | `OUT` | | Escribe `@id` en su lugar |

Errores: `La disciplina no existe`, `La fecha programada es obligatoria`, `El usuario no existe`
y los de los bloques.

#### `sp_editar_entrenamiento`
`PATCH /entrenamientos/:id` · `ejecutar` · 204 · también para plantillas

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser su creador |
| `p_entrenamiento_id` | `int64` | Sí | |
| `p_disciplina` | `*string` | No | `nil` = no cambiar, aquí y en los siguientes |
| `p_fecha_programada` | `*string` | No | Si está asignado, no puede ser pasada |
| `p_titulo` | `*string` | No | `""` lo borra (no en plantillas) |
| `p_notas` | `*string` | No | `""` las borra |
| `p_bloques` | `*string` | No | Si se envía, sustituye **todos** los bloques |

Errores: `El entrenamiento no existe o no es tuyo`,
`Un entrenamiento asignado para hoy o días pasados no se puede modificar`,
`Un entrenamiento asignado no se puede mover a una fecha pasada`,
`Una plantilla no puede tener fecha`, `La plantilla necesita un título`,
`La disciplina no existe` y los de los bloques.

#### `sp_eliminar_entrenamiento`
`DELETE /entrenamientos/:id` · `ejecutar` · 204 · también para plantillas

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser su creador |
| `p_entrenamiento_id` | `int64` | Sí | |

Errores: `El entrenamiento no existe o no es tuyo`,
`Un entrenamiento asignado para hoy o días pasados no se puede modificar`.

#### `sp_ver_detalle_entrenamiento`
`GET /entrenamientos/:id` · `consultar` con **dos lectores** · 200 · también para plantillas

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Quien lo creó o lo tiene asignado |
| `p_entrenamiento_id` | `int64` | Sí | |

1. Cabecera, una fila: `id`, `fecha_programada?` (NULL en plantillas), `es_plantilla` (`bool`),
   `disciplina`, `titulo?`, `notas?`, `creado_por?`, `creado_en`.
2. **Una fila por serie**, ordenadas por bloque (agrúpalas en Go): `bloque_orden`,
   `bloque_nombre?`, `vueltas`, `serie_orden`, `ejercicio?`, `cantidad_series`, `tipo_trabajo`,
   `valor_trabajo`, `peso_kg?` (`*float64`), `tipo_descanso`, `valor_descanso?`, `serie_notas?`.

Errores: `El entrenamiento no existe o no tienes acceso`.

#### `sp_ver_entrenamientos_creados`
`GET /entrenamientos?desde=&hasta=` · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_desde` | `*string` | No | `nil` = sin límite. Ojo: `c.Query` devuelve `""`, conviértelo en `nil` |
| `p_hasta` | `*string` | No | Igual. Ambas incluidas |

Devuelve, sin plantillas: `id`, `fecha_programada`, `disciplina`, `titulo?`, `notas?`,
`grupos` y `usuarios` (listas JSON sin orden fijo: `json.RawMessage`).

Errores: `Rango de fechas no válido`.

### 5.6 Plantillas

#### `sp_crear_plantilla`
`POST /plantillas` · `crear` · 201 con el `id`

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_disciplina` | `string` | Sí | |
| `p_titulo` | `string` | Sí | Máximo 150 |
| `p_notas` | `*string` | No | |
| `p_bloques` | `string` | Sí | JSON, ver [apartado 6](#6-formato-de-los-bloques) |
| `p_plantilla_id` | `OUT` | | Escribe `@id` en su lugar |

Errores: `La plantilla necesita un título`, `La disciplina no existe`, `El usuario no existe` y
los de los bloques.

#### `sp_ver_mis_plantillas`
`GET /plantillas` · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |

Devuelve: `id`, `disciplina`, `titulo`, `notas?`, `creado_en`. Para ver sus bloques, editarla o
borrarla se usan los procedimientos de entrenamientos con su `id`.

#### `sp_crear_desde_plantilla`
`POST /plantillas/:id/entrenamientos` · `crear` · 201 con el `id`

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Dueño de la plantilla |
| `p_plantilla_id` | `int64` | Sí | |
| `p_fecha_programada` | `*string` | Sí | `AAAA-MM-DD` |
| `p_titulo` | `*string` | No | `nil` = el de la plantilla |
| `p_notas` | `*string` | No | `nil` = las de la plantilla |
| `p_bloques` | `*string` | No | `nil` = los de la plantilla |
| `p_entrenamiento_id` | `OUT` | | Escribe `@id` en su lugar |

Errores: `La plantilla no existe o no es tuya`, `La fecha programada es obligatoria` y los de los
bloques.

### 5.7 Asignaciones

#### `sp_asignar_entrenamiento`
`POST /entrenamientos/:id/asignaciones` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser su creador |
| `p_entrenamiento_id` | `int64` | Sí | |
| `p_grupo` | `*string` | Uno de los dos | El usuario debe ser ENTRENADOR o ADMINISTRADOR en él |
| `p_destinatario` | `*string` | Uno de los dos | Uno mismo o un deportista suyo |

Errores: `Indica un grupo o un usuario (solo uno)`, `El entrenamiento no existe o no es tuyo`,
`Una plantilla no se puede asignar`, `No tienes permiso sobre este grupo`,
`No se puede asignar a otros un entrenamiento de una fecha pasada`,
`Este usuario no te ha autorizado como entrenador`, `El entrenamiento ya estaba asignado`.

#### `sp_desasignar_entrenamiento`
`DELETE /entrenamientos/:id/asignaciones?grupo=` o `?usuario=` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser su creador |
| `p_entrenamiento_id` | `int64` | Sí | |
| `p_grupo` | `*string` | Uno de los dos | El que no se use, `nil` y no `""` |
| `p_destinatario` | `*string` | Uno de los dos | |

Errores: `Indica un grupo o un usuario (solo uno)`, `El entrenamiento no existe o no es tuyo`,
`Un entrenamiento asignado para hoy o días pasados no se puede modificar`,
`Esa asignación no existe`.

### 5.8 Calendario y registro de lo realizado

#### `sp_ver_entrenamientos_asignados`
`GET /calendario?desde=&hasta=` · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión |
| `p_desde` | `string` | Sí | `AAAA-MM-DD` |
| `p_hasta` | `string` | Sí | Ambas incluidas |

Lo asignado al usuario, directamente o por sus grupos, con lo que haya registrado: `id`,
`fecha_programada`, `disciplina`, `titulo?`, `notas?`, `creado_por?` (NULL si su autor borró la
cuenta), `asignado_directamente` (`bool`), `grupos` (lista JSON), `completado?` (NULL = aún no
registrado), `fecha_realizacion?`, `distancia_km?`, `esfuerzo?`, `comentario?`.

Errores: `Rango de fechas no válido`.

#### `sp_registrar_entrenamiento_realizado`
`POST /entrenamientos/:id/registro` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe tenerlo asignado |
| `p_entrenamiento_id` | `int64` | Sí | Programado para hoy o antes |
| `p_completado` | `*bool` | Sí | Con `false` solo se admite el comentario |
| `p_fecha_realizacion` | `*string` | No | `nil` = la programada. No puede ser futura |
| `p_distancia_km` | `*float64` | No | Kilómetros, de 0,001 a 999,999 (se redondea al metro). Solo si la disciplina tiene `permite_distancia` |
| `p_esfuerzo` | `*int64` | No | De 1 a 10 |
| `p_comentario` | `*string` | No | Máximo 500 |

**Se registra una sola vez y no se puede corregir**: conviene que el cliente pida confirmación.

Errores: `Indica si completaste el entrenamiento`, `No tienes asignado ese entrenamiento`,
`Todavía no puedes registrar un entrenamiento futuro`, `Ya has registrado este entrenamiento`,
`La fecha de realización no puede ser futura`, `Los kilómetros deben ser mayores que cero`,
`En esta disciplina no se registran kilómetros`, `Algún número está fuera de rango`,
`El esfuerzo va de 1 a 10`, `Si no lo completaste, solo puedes añadir un comentario`.

#### `sp_ver_registros_entrenamiento`
`GET /entrenamientos/:id/registros` · `consultar` · 200

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_usuario` | `string` | Sí | Sesión. Debe ser su creador |
| `p_entrenamiento_id` | `int64` | Sí | |

Lo que han registrado sus deportistas actuales: `nombre_usuario`, `completado` (`bool`),
`fecha_realizacion?`, `distancia_km?`, `esfuerzo?`, `comentario?`, `registrado_en`.

Errores: `El entrenamiento no existe o no es tuyo`.

### 5.9 Catálogos

#### `sp_listar_disciplinas`
`GET /disciplinas` · `consultar` · 200 · sin parámetros

Devuelve: `nombre`, `permite_distancia`, `permite_repeticiones`, `requiere_ejercicio`,
`permite_peso` (los cuatro últimos, `bool`).

#### `sp_listar_ejercicios`
`GET /ejercicios` · `consultar` · 200 · sin parámetros

Devuelve: `nombre`. Está vacío hasta que un administrador añada ejercicios.

### 5.10 Administración de la aplicación

Los cuatro dan `Acción reservada a administradores` si `p_admin` no lo es.

#### `sp_admin_eliminar_usuario`
`DELETE /admin/usuarios/:usuario` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_admin` | `string` | Sí | Sesión |
| `p_usuario` | `string` | Sí | Cuenta que se borra. **Aquí no es la sesión** |

No se puede deshacer. Se conserva sin autor lo que ya es historial de otros. Cierra tú también
las sesiones abiertas de esa cuenta.

Errores: `No puedes eliminar tu propia cuenta`, `El usuario no existe`.

#### `sp_admin_cambiar_passwd`
`PUT /admin/usuarios/:usuario/passwd` · `ejecutar` · 204

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_admin` | `string` | Sí | Sesión |
| `p_usuario` | `string` | Sí | Cuenta que se cambia. **Aquí no es la sesión** |
| `p_passwd_nueva` | `string` | Sí | De 8 a 128 caracteres |

También desbloquea una cuenta con demasiados intentos fallidos.

Errores: `La contraseña debe tener entre 8 y 128 caracteres`, `El usuario no existe`.

#### `sp_admin_crear_ejercicio`
`POST /admin/ejercicios` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_admin` | `string` | Sí | Sesión |
| `p_nombre` | `string` | Sí | Máximo 100 |

Errores: `El nombre es obligatorio`, `Ese ejercicio ya existe`.

#### `sp_admin_crear_disciplina`
`POST /admin/disciplinas` · `ejecutar` · 201

| Parámetro | Go | Oblig. | Notas |
|---|---|---|---|
| `p_admin` | `string` | Sí | Sesión |
| `p_nombre` | `string` | Sí | Máximo 50 |
| `p_permite_distancia` | `*bool` | Sí | Con `nil` da error, en los cuatro |
| `p_permite_repeticiones` | `*bool` | Sí | |
| `p_requiere_ejercicio` | `*bool` | Sí | |
| `p_permite_peso` | `*bool` | Sí | |

Errores: `El nombre es obligatorio`, `Indica las cuatro opciones de la disciplina`,
`Esa disciplina ya existe`.

## 6. Formato de los bloques

`p_bloques` es un texto JSON: una lista de bloques, cada uno con su lista de series. El orden es
el de la lista. En Go basta con recibirlo como `json.RawMessage` y pasarlo con `textoJSON`: la
validación la hace la base de datos.

```json
[
  {
    "nombre": "Fuerza",
    "vueltas": 2,
    "series": [
      {
        "ejercicio": "sentadilla",
        "cantidad": 4,
        "tipo_trabajo": "REPETICIONES",
        "valor_trabajo": 8,
        "peso_kg": 62.5,
        "tipo_descanso": "TIEMPO",
        "valor_descanso": 90,
        "notas": "Bajar despacio"
      }
    ]
  }
]
```

| Campo del bloque | Tipo | Oblig. | Notas |
|---|---|---|---|
| `nombre` | texto | No | Máximo 100 |
| `vueltas` | entero | No | Mayor que cero. Por defecto, 1 |
| `series` | lista | Sí | Al menos una |

| Campo de la serie | Tipo | Oblig. | Notas |
|---|---|---|---|
| `ejercicio` | texto | Según la disciplina | Nombre, de `sp_listar_ejercicios` |
| `cantidad` | entero | No | Mayor que cero. Por defecto, 1 |
| `tipo_trabajo` | texto | Sí | `TIEMPO`, `DISTANCIA` o `REPETICIONES` |
| `valor_trabajo` | entero | Sí | Segundos, metros o repeticiones, según el tipo |
| `peso_kg` | número | No | De 0.01 a 9999.99. Solo si la disciplina admite peso |
| `tipo_descanso` | texto | No | `TIEMPO`, `DISTANCIA` o `NINGUNO`. Por defecto, `NINGUNO` |
| `valor_descanso` | entero | Con descanso | Segundos o metros, según el tipo. Sin descanso no se envía |
| `notas` | texto | No | Máximo 255 |

Los números van sin comillas y un campo desconocido da error. Los mensajes dicen dónde está el
fallo: `Bloque 2, serie 1: tiene campos desconocidos`. Si una serie no encaja con la disciplina, el
error es `Alguna serie no cumple las reglas de la disciplina`.

## 7. Lista de comprobación

- [ ] `p_usuario` y `p_admin` salen siempre de la sesión.
- [ ] La sesión va firmada o guardada en el servidor, caduca y viaja por HTTPS.
- [ ] Al borrar una cuenta o cambiar su contraseña se invalidan sus sesiones: la base de datos no
      sabe nada de ellas.
- [ ] El registro y el login limitan las peticiones por IP. El límite de la base de datos es por
      cuenta y no frena a quien prueba muchas cuentas.
- [ ] Las contraseñas no aparecen en los registros, ni los cuerpos de login y registro.
- [ ] Los errores que no son `45000` se registran y el cliente solo recibe un 500 genérico.
- [ ] Los `:id` se convierten a `int64` y, si no son números, se responde 400.
- [ ] Los campos opcionales y los `bool` obligatorios se reciben como punteros.
- [ ] Las listas sin filas devuelven `[]`, no `null`.
- [ ] Hay pruebas para cada ruta: caso correcto, sin sesión, sin permiso y datos no válidos.
