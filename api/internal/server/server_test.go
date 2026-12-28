package server_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"github.com/gofiber/fiber/v3"

	"planificador/api/internal/auth"
	"planificador/api/internal/config"
	"planificador/api/internal/db"
	"planificador/api/internal/server"
)

type testEnv struct {
	app      *fiber.App
	mock     sqlmock.Sqlmock
	sessions *auth.Store
	cleanup  func()
}

func nuevoEntorno(t *testing.T, rateMax int) *testEnv {
	t.Helper()
	sqlDB, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatalf("sqlmock.New: %v", err)
	}
	cfg := config.Config{
		SessionTTL:          time.Hour,
		CookieName:          "planificador_session",
		CookieSecure:        false,
		AuthRateLimitMax:    rateMax,
		AuthRateLimitWindow: time.Minute,
	}
	sessions := auth.NewStore(cfg.SessionTTL)
	app := server.New(cfg, db.NewClient(sqlDB), sessions, server.Options{DisableLogger: true})

	return &testEnv{
		app:      app,
		mock:     mock,
		sessions: sessions,
		cleanup: func() {
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("expectativas SQL no cumplidas: %v", err)
			}
			_ = sqlDB.Close()
		},
	}
}

func errSQL45000(msg string) error {
	return &mysql.MySQLError{
		Number:   1644,
		SQLState: [5]byte{'4', '5', '0', '0', '0'},
		Message:  msg,
	}
}

func (e *testEnv) token(t *testing.T, usuario string, esAdmin bool) string {
	t.Helper()
	tok, _, err := e.sessions.Crear(usuario, esAdmin)
	if err != nil {
		t.Fatalf("Crear sesión: %v", err)
	}
	return tok
}

func (e *testEnv) req(t *testing.T, method, target, token string, body string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, reader)
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := e.app.Test(r)
	if err != nil {
		t.Fatalf("app.Test(%s %s): %v", method, target, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("leer cuerpo: %v", err)
	}
	return resp, raw
}

func assertStatus(t *testing.T, resp *http.Response, body []byte, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("esperaba HTTP %d, obtuve %d (body: %s)", want, resp.StatusCode, string(body))
	}
}

func assertErrorMsg(t *testing.T, body []byte, want string) {
	t.Helper()
	var m map[string]string
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("JSON de error inválido (%s): %v", string(body), err)
	}
	if m["error"] != want {
		t.Fatalf("esperaba error %q, obtuve %q", want, m["error"])
	}
}

// Comprueba que todas las rutas protegidas responden 401 sin sesión.
func TestRutasProtegidasRequierenSesion(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()

	rutas := [][2]string{
		{"POST", "/logout"},
		{"GET", "/yo"},
		{"PUT", "/yo/passwd"},
		{"POST", "/grupos"},
		{"GET", "/grupos"},
		{"DELETE", "/grupos/ClubA"},
		{"PUT", "/grupos/ClubA/miembros/luis/rol"},
		{"DELETE", "/grupos/ClubA/miembros/luis"},
		{"POST", "/grupos/ClubA/peticiones"},
		{"PUT", "/grupos/ClubA/peticiones/luis"},
		{"POST", "/entrenadores/peticiones"},
		{"PUT", "/entrenadores/peticiones"},
		{"GET", "/peticiones/recibidas"},
		{"GET", "/peticiones/enviadas"},
		{"GET", "/entrenadores"},
		{"DELETE", "/entrenadores/coach/deportistas/ana"},
		{"POST", "/entrenamientos"},
		{"GET", "/entrenamientos"},
		{"GET", "/entrenamientos/1"},
		{"PATCH", "/entrenamientos/1"},
		{"DELETE", "/entrenamientos/1"},
		{"POST", "/entrenamientos/1/asignaciones"},
		{"DELETE", "/entrenamientos/1/asignaciones?usuario=ana"},
		{"GET", "/calendario?desde=2026-01-01&hasta=2026-01-31"},
		{"POST", "/entrenamientos/1/registro"},
		{"GET", "/entrenamientos/1/registros"},
		{"POST", "/plantillas"},
		{"GET", "/plantillas"},
		{"POST", "/plantillas/1/entrenamientos"},
		{"GET", "/disciplinas"},
		{"GET", "/ejercicios"},
		{"DELETE", "/admin/usuarios/luis"},
		{"PUT", "/admin/usuarios/luis/passwd"},
		{"POST", "/admin/ejercicios"},
		{"POST", "/admin/disciplinas"},
	}

	for _, r := range rutas {
		resp, body := env.req(t, r[0], r[1], "", "")
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s sin sesión devolvió %d, esperaba 401 (%s)", r[0], r[1], resp.StatusCode, string(body))
		}
	}
}

func TestSalud(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()

	resp, body := env.req(t, "GET", "/salud", "", "")
	assertStatus(t, resp, body, http.StatusOK)
}

func TestCuentasRegistroLoginLogoutYPasswd(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()

	// 1. Registro correcto
	env.mock.ExpectExec("CALL sp_registrar_usuario(?, ?, ?, ?, ?, ?)").
		WithArgs("ana_99", "ana@ejemplo.es", "Ana", nil, nil, "secreto123").
		WillReturnResult(sqlmock.NewResult(0, 1))

	resp, body := env.req(t, "POST", "/usuarios", "",
		`{"nombre_usuario":"ana_99","email":"ana@ejemplo.es","nombre_real":"Ana","passwd":"secreto123"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Registro: email duplicado -> 409
	env.mock.ExpectExec("CALL sp_registrar_usuario(?, ?, ?, ?, ?, ?)").
		WithArgs("ana_99", "ana@ejemplo.es", nil, nil, nil, "secreto123").
		WillReturnError(errSQL45000("El email ya está registrado"))
	resp, body = env.req(t, "POST", "/usuarios", "",
		`{"nombre_usuario":"ana_99","email":"ana@ejemplo.es","passwd":"secreto123"}`)
	assertStatus(t, resp, body, http.StatusConflict)
	assertErrorMsg(t, body, "El email ya está registrado")

	// Registro: JSON inválido -> 400
	resp, body = env.req(t, "POST", "/usuarios", "", `{mal`)
	assertStatus(t, resp, body, http.StatusBadRequest)

	// 2. Login por email -> guarda nombre_usuario canónico de MySQL en la sesión
	loginRows := sqlmock.NewRows([]string{
		"nombre_usuario", "email_usuario", "nombre_real", "primer_apellido", "segundo_apellido", "creado_en", "es_admin",
	}).AddRow("ana_99", "ana@ejemplo.es", "Ana", nil, nil, "2026-12-28 01:00:00", false)
	env.mock.ExpectQuery("CALL sp_login_usuario(?, ?)").
		WithArgs("ANA@EJEMPLO.ES", "secreto123").
		WillReturnRows(loginRows)

	resp, body = env.req(t, "POST", "/login", "",
		`{"identificador":"ANA@EJEMPLO.ES","passwd":"secreto123"}`)
	assertStatus(t, resp, body, http.StatusOK)

	var loginResp struct {
		Token   string `json:"token"`
		Usuario struct {
			NombreUsuario string `json:"nombre_usuario"`
		} `json:"usuario"`
	}
	if err := json.Unmarshal(body, &loginResp); err != nil {
		t.Fatalf("decodificar login: %v", err)
	}
	if loginResp.Token == "" || loginResp.Usuario.NombreUsuario != "ana_99" {
		t.Fatalf("respuesta de login inesperada: %+v", loginResp)
	}

	// Verificar cookie HttpOnly emitida
	var cookieSesion *http.Cookie
	for _, ck := range resp.Cookies() {
		if ck.Name == "planificador_session" {
			cookieSesion = ck
		}
	}
	if cookieSesion == nil || !cookieSesion.HttpOnly || cookieSesion.Value != loginResp.Token {
		t.Fatalf("cookie de sesión inesperada: %+v", cookieSesion)
	}

	// Autenticación mediante cookie y comprobación de /yo
	reqCookie := httptest.NewRequest("GET", "/yo", nil)
	reqCookie.AddCookie(cookieSesion)
	respYo, err := env.app.Test(reqCookie)
	if err != nil {
		t.Fatalf("GET /yo con cookie: %v", err)
	}
	bodyYo, _ := io.ReadAll(respYo.Body)
	respYo.Body.Close()
	assertStatus(t, respYo, bodyYo, http.StatusOK)
	if !strings.Contains(string(bodyYo), `"nombre_usuario":"ana_99"`) {
		t.Fatalf("sesión no guardó nombre_usuario canónico: %s", string(bodyYo))
	}

	// Login incorrecto -> 401
	env.mock.ExpectQuery("CALL sp_login_usuario(?, ?)").
		WithArgs("ana_99", "mal").
		WillReturnError(errSQL45000("Usuario o contraseña incorrectos"))
	resp, body = env.req(t, "POST", "/login", "", `{"identificador":"ana_99","passwd":"mal"}`)
	assertStatus(t, resp, body, http.StatusUnauthorized)

	// Login bloqueado -> 429
	env.mock.ExpectQuery("CALL sp_login_usuario(?, ?)").
		WithArgs("ana_99", "mal").
		WillReturnError(errSQL45000("Demasiados intentos fallidos hoy. Vuelve a intentarlo mañana"))
	resp, body = env.req(t, "POST", "/login", "", `{"identificador":"ana_99","passwd":"mal"}`)
	assertStatus(t, resp, body, http.StatusTooManyRequests)

	// 3. Cambiar contraseña invalida la sesión actual y cualquier otra del usuario
	otroTok := env.token(t, "ana_99", false)
	env.mock.ExpectExec("CALL sp_cambiar_passwd(?, ?, ?)").
		WithArgs("ana_99", "secreto123", "nuevaClave456").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PUT", "/yo/passwd", loginResp.Token,
		`{"passwd_actual":"secreto123","passwd_nueva":"nuevaClave456"}`)
	assertStatus(t, resp, body, http.StatusNoContent)

	// Ambas sesiones deben haber quedado invalidadas
	resp, body = env.req(t, "GET", "/yo", loginResp.Token, "")
	assertStatus(t, resp, body, http.StatusUnauthorized)
	resp, body = env.req(t, "GET", "/yo", otroTok, "")
	assertStatus(t, resp, body, http.StatusUnauthorized)

	// Cambiar contraseña con actual incorrecta -> 403
	tokNuevo := env.token(t, "ana_99", false)
	env.mock.ExpectExec("CALL sp_cambiar_passwd(?, ?, ?)").
		WithArgs("ana_99", "mala", "otraClave789").
		WillReturnError(errSQL45000("La contraseña actual no es correcta"))
	resp, body = env.req(t, "PUT", "/yo/passwd", tokNuevo,
		`{"passwd_actual":"mala","passwd_nueva":"otraClave789"}`)
	assertStatus(t, resp, body, http.StatusForbidden)

	// 4. Logout cierra la sesión
	resp, body = env.req(t, "POST", "/logout", tokNuevo, "")
	assertStatus(t, resp, body, http.StatusNoContent)
	resp, body = env.req(t, "GET", "/yo", tokNuevo, "")
	assertStatus(t, resp, body, http.StatusUnauthorized)
}

func TestRateLimitAuth(t *testing.T) {
	env := nuevoEntorno(t, 2)
	defer env.cleanup()

	for i := 0; i < 2; i++ {
		env.mock.ExpectQuery("CALL sp_login_usuario(?, ?)").
			WithArgs("u", "p").
			WillReturnError(errSQL45000("Usuario o contraseña incorrectos"))
		resp, body := env.req(t, "POST", "/login", "", `{"identificador":"u","passwd":"p"}`)
		assertStatus(t, resp, body, http.StatusUnauthorized)
	}

	// La tercera petición desde la misma IP se bloquea antes de tocar MySQL
	resp, body := env.req(t, "POST", "/login", "", `{"identificador":"u","passwd":"p"}`)
	assertStatus(t, resp, body, http.StatusTooManyRequests)
}

func TestGruposYRutasCodificadas(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()
	tok := env.token(t, "ana", false)

	// Crear grupo
	env.mock.ExpectExec("CALL sp_crear_grupo(?, ?, ?)").
		WithArgs("ana", "Club A/B", "Equipo mixto").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body := env.req(t, "POST", "/grupos", tok,
		`{"nombre_grupo":"Club A/B","descripcion":"Equipo mixto"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Ver mis grupos (agrupando miembros por grupo)
	rows := sqlmock.NewRows([]string{
		"nombre_grupo", "descripcion", "mi_rol", "miembro", "nombre_real",
		"primer_apellido", "segundo_apellido", "rol_miembro", "es_creador", "fecha_alta",
	}).
		AddRow("Club A/B", "Equipo mixto", "ADMINISTRADOR", "ana", "Ana", nil, nil, "ADMINISTRADOR", true, "2026-01-01 10:00:00").
		AddRow("Club A/B", "Equipo mixto", "ADMINISTRADOR", "luis", nil, nil, nil, "DEPORTISTA", false, "2026-01-02 10:00:00")
	env.mock.ExpectQuery("CALL sp_ver_mis_grupos(?)").WithArgs("ana").WillReturnRows(rows)

	resp, body = env.req(t, "GET", "/grupos", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	var grupos []struct {
		NombreGrupo string `json:"nombre_grupo"`
		Miembros    []struct {
			Miembro   string `json:"miembro"`
			EsCreador bool   `json:"es_creador"`
		} `json:"miembros"`
	}
	if err := json.Unmarshal(body, &grupos); err != nil {
		t.Fatalf("decodificar grupos: %v", err)
	}
	if len(grupos) != 1 || grupos[0].NombreGrupo != "Club A/B" || len(grupos[0].Miembros) != 2 || !grupos[0].Miembros[0].EsCreador {
		t.Fatalf("grupos inesperados: %+v", grupos)
	}

	// Lista vacía devuelve [] y no null
	env.mock.ExpectQuery("CALL sp_ver_mis_grupos(?)").WithArgs("ana").
		WillReturnRows(sqlmock.NewRows([]string{"nombre_grupo", "descripcion", "mi_rol", "miembro", "nombre_real", "primer_apellido", "segundo_apellido", "rol_miembro", "es_creador", "fecha_alta"}))
	resp, body = env.req(t, "GET", "/grupos", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if string(bytes.TrimSpace(body)) != "[]" {
		t.Fatalf("esperaba [], obtuve %s", string(body))
	}

	// Cambiar rol con nombre de grupo codificado con espacio y barra (%20 y %2F)
	env.mock.ExpectExec("CALL sp_cambiar_rol(?, ?, ?, ?)").
		WithArgs("ana", "Club A/B", "luis", "ENTRENADOR").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PUT", "/grupos/Club%20A%2FB/miembros/luis/rol", tok, `{"rol":"ENTRENADOR"}`)
	assertStatus(t, resp, body, http.StatusNoContent)

	// Cambiar rol sin permiso -> 403
	env.mock.ExpectExec("CALL sp_cambiar_rol(?, ?, ?, ?)").
		WithArgs("ana", "Club A/B", "luis", "ENTRENADOR").
		WillReturnError(errSQL45000("Solo un administrador puede cambiar roles"))
	resp, body = env.req(t, "PUT", "/grupos/Club%20A%2FB/miembros/luis/rol", tok, `{"rol":"ENTRENADOR"}`)
	assertStatus(t, resp, body, http.StatusForbidden)

	// Eliminar miembro
	env.mock.ExpectExec("CALL sp_eliminar_miembro_grupo(?, ?, ?)").
		WithArgs("ana", "Club A/B", "luis").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/grupos/Club%20A%2FB/miembros/luis", tok, "")
	assertStatus(t, resp, body, http.StatusNoContent)

	// Borrar grupo
	env.mock.ExpectExec("CALL sp_borrar_grupo(?, ?)").
		WithArgs("ana", "Club A/B").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/grupos/Club%20A%2FB", tok, "")
	assertStatus(t, resp, body, http.StatusNoContent)
}

func TestPeticionesYEntrenadores(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()
	tok := env.token(t, "ana", false)

	// Enviar petición de grupo (invitación con rol)
	env.mock.ExpectExec("CALL sp_enviar_peticion_grupo(?, ?, ?, ?)").
		WithArgs("ana", "Club A", "luis", "ENTRENADOR").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body := env.req(t, "POST", "/grupos/Club%20A/peticiones", tok,
		`{"nombre_usuario":"luis","rol":"ENTRENADOR"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Responder petición de grupo con aceptar=nil (campo omitido) -> pasa nil a MySQL
	env.mock.ExpectExec("CALL sp_responder_peticion_grupo(?, ?, ?, ?)").
		WithArgs("ana", "Club A", "luis", nil).
		WillReturnError(errSQL45000("Indica si aceptas o rechazas"))
	resp, body = env.req(t, "PUT", "/grupos/Club%20A/peticiones/luis", tok, `{}`)
	assertStatus(t, resp, body, http.StatusUnprocessableEntity)

	// Responder petición de grupo con aceptar=true
	env.mock.ExpectExec("CALL sp_responder_peticion_grupo(?, ?, ?, ?)").
		WithArgs("ana", "Club A", "luis", true).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PUT", "/grupos/Club%20A/peticiones/luis", tok, `{"aceptar":true}`)
	assertStatus(t, resp, body, http.StatusNoContent)

	// Enviar petición de entrenador
	env.mock.ExpectExec("CALL sp_enviar_peticion_entrenador(?, ?, ?)").
		WithArgs("ana", "ana", "coach").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/entrenadores/peticiones", tok,
		`{"deportista":"ana","entrenador":"coach"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Responder petición de entrenador
	env.mock.ExpectExec("CALL sp_responder_peticion_entrenador(?, ?, ?, ?)").
		WithArgs("ana", "ana", "coach", false).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PUT", "/entrenadores/peticiones", tok,
		`{"deportista":"ana","entrenador":"coach","aceptar":false}`)
	assertStatus(t, resp, body, http.StatusNoContent)

	// Listar peticiones recibidas (2 result sets)
	rsGrp := sqlmock.NewRows([]string{"nombre_grupo", "nombre_usuario", "tipo", "enviada_por", "rol", "creada_en"}).
		AddRow("Club A", "ana", "INVITACION", "admin1", "DEPORTISTA", "2026-12-20 10:00:00")
	rsEnt := sqlmock.NewRows([]string{"nombre_deportista", "nombre_entrenador", "enviada_por", "creada_en"}).
		AddRow("ana", "coach", "coach", "2026-12-21 11:00:00")
	env.mock.ExpectQuery("CALL sp_listar_peticiones(?)").WithArgs("ana").WillReturnRows(rsGrp, rsEnt)

	resp, body = env.req(t, "GET", "/peticiones/recibidas", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"INVITACION"`) || !strings.Contains(string(body), `"coach"`) {
		t.Fatalf("peticiones recibidas inesperadas: %s", string(body))
	}

	// Listar peticiones enviadas (2 result sets vacíos -> [] en ambos)
	rsGrpEnv := sqlmock.NewRows([]string{"nombre_grupo", "nombre_usuario", "tipo", "enviada_por", "rol", "creada_en"})
	rsEntEnv := sqlmock.NewRows([]string{"nombre_deportista", "nombre_entrenador", "creada_en"})
	env.mock.ExpectQuery("CALL sp_listar_peticiones_enviadas(?)").WithArgs("ana").WillReturnRows(rsGrpEnv, rsEntEnv)

	resp, body = env.req(t, "GET", "/peticiones/enviadas", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if string(bytes.TrimSpace(body)) != `{"grupos":[],"entrenadores":[]}` {
		t.Fatalf("esperaba listas vacías, obtuve %s", string(body))
	}

	// Ver mis entrenadores y deportistas (2 result sets)
	rsE := sqlmock.NewRows([]string{"nombre_usuario", "nombre_real", "primer_apellido", "segundo_apellido", "desde"}).
		AddRow("coach", "Carlos", nil, nil, "2026-01-01 00:00:00")
	rsD := sqlmock.NewRows([]string{"nombre_usuario", "nombre_real", "primer_apellido", "segundo_apellido", "desde"})
	env.mock.ExpectQuery("CALL sp_ver_mis_entrenadores_deportistas(?)").WithArgs("ana").WillReturnRows(rsE, rsD)

	resp, body = env.req(t, "GET", "/entrenadores", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"coach"`) || !strings.Contains(string(body), `"deportistas":[]`) {
		t.Fatalf("entrenadores inesperados: %s", string(body))
	}

	// Eliminar entrenador (verifica orden deportista, entrenador en SP!)
	env.mock.ExpectExec("CALL sp_eliminar_entrenador(?, ?, ?)").
		WithArgs("ana", "ana", "coach").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/entrenadores/coach/deportistas/ana", tok, "")
	assertStatus(t, resp, body, http.StatusNoContent)
}

func TestEntrenamientosPlantillasAsignacionesYCalendario(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()
	tok := env.token(t, "ana", false)

	// Crear entrenamiento
	bloquesJSON := `[{"nombre":"Fuerza","vueltas":2,"series":[{"ejercicio":"sentadilla","cantidad":4,"tipo_trabajo":"REPETICIONES","valor_trabajo":8,"peso_kg":62.5}]}]`
	env.mock.ExpectExec("CALL sp_crear_entrenamiento(?, ?, ?, ?, ?, ?, @id)").
		WithArgs("ana", "gimnasio", "2027-01-10", "Pierna", nil, bloquesJSON).
		WillReturnResult(sqlmock.NewResult(0, 1))
	env.mock.ExpectQuery("SELECT @id").WillReturnRows(sqlmock.NewRows([]string{"@id"}).AddRow(int64(7)))

	resp, body := env.req(t, "POST", "/entrenamientos", tok,
		`{"disciplina":"gimnasio","fecha_programada":"2027-01-10","titulo":"Pierna","bloques":`+bloquesJSON+`}`)
	assertStatus(t, resp, body, http.StatusCreated)
	if string(bytes.TrimSpace(body)) != `{"id":7}` {
		t.Fatalf("esperaba {\"id\":7}, obtuve %s", string(body))
	}

	// ID no numérico -> 400
	resp, body = env.req(t, "GET", "/entrenamientos/abc", tok, "")
	assertStatus(t, resp, body, http.StatusBadRequest)
	assertErrorMsg(t, body, "ID no válido")

	// Editar entrenamiento (campos omitidos pasan nil)
	env.mock.ExpectExec("CALL sp_editar_entrenamiento(?, ?, ?, ?, ?, ?, ?)").
		WithArgs("ana", int64(7), nil, nil, "Pierna fuerte", nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PATCH", "/entrenamientos/7", tok, `{"titulo":"Pierna fuerte"}`)
	assertStatus(t, resp, body, http.StatusNoContent)

	// Editar historial bloqueado -> 409
	env.mock.ExpectExec("CALL sp_editar_entrenamiento(?, ?, ?, ?, ?, ?, ?)").
		WithArgs("ana", int64(7), nil, nil, "Otro", nil, nil).
		WillReturnError(errSQL45000("Un entrenamiento asignado para hoy o días pasados no se puede modificar"))
	resp, body = env.req(t, "PATCH", "/entrenamientos/7", tok, `{"titulo":"Otro"}`)
	assertStatus(t, resp, body, http.StatusConflict)

	// Ver detalle entrenamiento (2 result sets agrupando series por bloque)
	rsCab := sqlmock.NewRows([]string{
		"id", "fecha_programada", "es_plantilla", "disciplina", "titulo", "notas", "creado_por", "creado_en",
	}).AddRow(int64(7), "2027-01-10", false, "gimnasio", "Pierna fuerte", nil, "ana", "2026-12-28 00:00:00")
	rsSer := sqlmock.NewRows([]string{
		"bloque_orden", "bloque_nombre", "vueltas", "serie_orden", "ejercicio",
		"cantidad_series", "tipo_trabajo", "valor_trabajo", "peso_kg", "tipo_descanso", "valor_descanso", "serie_notas",
	}).
		AddRow(int64(1), "Fuerza", int64(2), int64(1), "sentadilla", int64(4), "REPETICIONES", int64(8), []byte("62.50"), "TIEMPO", int64(90), "Bajar despacio").
		AddRow(int64(1), "Fuerza", int64(2), int64(2), "zancada", int64(3), "REPETICIONES", int64(10), nil, "NINGUNO", nil, nil)
	env.mock.ExpectQuery("CALL sp_ver_detalle_entrenamiento(?, ?)").
		WithArgs("ana", int64(7)).
		WillReturnRows(rsCab, rsSer)

	resp, body = env.req(t, "GET", "/entrenamientos/7", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	var det struct {
		ID      int64 `json:"id"`
		Bloques []struct {
			Orden  int64 `json:"bloque_orden"`
			Series []struct {
				PesoKg *float64 `json:"peso_kg"`
			} `json:"series"`
		} `json:"bloques"`
	}
	if err := json.Unmarshal(body, &det); err != nil {
		t.Fatalf("decodificar detalle: %v", err)
	}
	if det.ID != 7 || len(det.Bloques) != 1 || len(det.Bloques[0].Series) != 2 || *det.Bloques[0].Series[0].PesoKg != 62.5 {
		t.Fatalf("detalle inesperado: %s", string(body))
	}

	// Ver entrenamientos creados (sin desde/hasta -> pasa nil, nil)
	rsCreados := sqlmock.NewRows([]string{
		"id", "fecha_programada", "disciplina", "titulo", "notas", "grupos", "usuarios",
	}).AddRow(int64(7), "2027-01-10", "gimnasio", "Pierna fuerte", nil, []byte(`["Club A"]`), []byte(`[]`))
	env.mock.ExpectQuery("CALL sp_ver_entrenamientos_creados(?, ?, ?)").
		WithArgs("ana", nil, nil).
		WillReturnRows(rsCreados)

	resp, body = env.req(t, "GET", "/entrenamientos", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"grupos":["Club A"]`) || !strings.Contains(string(body), `"usuarios":[]`) {
		t.Fatalf("creados inesperados: %s", string(body))
	}

	// Asignar y desasignar entrenamiento
	env.mock.ExpectExec("CALL sp_asignar_entrenamiento(?, ?, ?, ?)").
		WithArgs("ana", int64(7), "Club A", nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/entrenamientos/7/asignaciones", tok, `{"grupo":"Club A"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	env.mock.ExpectExec("CALL sp_desasignar_entrenamiento(?, ?, ?, ?)").
		WithArgs("ana", int64(7), "Club A", nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/entrenamientos/7/asignaciones?grupo=Club%20A", tok, "")
	assertStatus(t, resp, body, http.StatusNoContent)

	// Calendario (sp_ver_entrenamientos_asignados)
	rsCal := sqlmock.NewRows([]string{
		"id", "fecha_programada", "disciplina", "titulo", "notas", "creado_por",
		"asignado_directamente", "grupos", "completado", "fecha_realizacion",
		"distancia_km", "esfuerzo", "comentario",
	}).AddRow(int64(7), "2027-01-10", "gimnasio", "Pierna", nil, "ana", true, []byte(`[]`), nil, nil, nil, nil, nil).
		AddRow(int64(8), "2027-01-11", "natacion", "Series", nil, "ana", true, []byte(`[]`), true, "2027-01-11", []byte("1.525"), nil, nil)
	env.mock.ExpectQuery("CALL sp_ver_entrenamientos_asignados(?, ?, ?)").
		WithArgs("ana", "2027-01-01", "2027-01-31").
		WillReturnRows(rsCal)

	resp, body = env.req(t, "GET", "/calendario?desde=2027-01-01&hasta=2027-01-31", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"asignado_directamente":true`) ||
		!strings.Contains(string(body), `"distancia_km":null`) ||
		!strings.Contains(string(body), `"distancia_km":1.525`) ||
		strings.Contains(string(body), "duracion") {
		t.Fatalf("calendario inesperado: %s", string(body))
	}

	// Registrar entrenamiento realizado
	env.mock.ExpectExec("CALL sp_registrar_entrenamiento_realizado(?, ?, ?, ?, ?, ?, ?)").
		WithArgs("ana", int64(7), true, nil, 12.5, int64(8), "Muy bien").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/entrenamientos/7/registro", tok,
		`{"completado":true,"distancia_km":12.5,"esfuerzo":8,"comentario":"Muy bien"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Kilómetros en una disciplina sin distancia: 422 con el mensaje del procedimiento
	env.mock.ExpectExec("CALL sp_registrar_entrenamiento_realizado(?, ?, ?, ?, ?, ?, ?)").
		WithArgs("ana", int64(7), true, nil, 5.0, nil, nil).
		WillReturnError(errSQL45000("En esta disciplina no se registran kilómetros"))
	resp, body = env.req(t, "POST", "/entrenamientos/7/registro", tok, `{"completado":true,"distancia_km":5}`)
	assertStatus(t, resp, body, http.StatusUnprocessableEntity)
	assertErrorMsg(t, body, "En esta disciplina no se registran kilómetros")

	// Un cliente antiguo que aún envíe la duración: se ignora y no llega a MySQL
	env.mock.ExpectExec("CALL sp_registrar_entrenamiento_realizado(?, ?, ?, ?, ?, ?, ?)").
		WithArgs("ana", int64(7), true, nil, nil, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/entrenamientos/7/registro", tok, `{"completado":true,"duracion_segundos":3600}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Los kilómetros deben ser un número
	resp, body = env.req(t, "POST", "/entrenamientos/7/registro", tok, `{"completado":true,"distancia_km":"12"}`)
	assertStatus(t, resp, body, http.StatusBadRequest)

	// Ver registros del entrenamiento
	rsRegs := sqlmock.NewRows([]string{
		"nombre_usuario", "completado", "fecha_realizacion", "distancia_km", "esfuerzo", "comentario", "registrado_en",
	}).AddRow("ana", true, "2027-01-10", []byte("12.500"), int64(8), "Muy bien", "2027-01-10 18:00:00")
	env.mock.ExpectQuery("CALL sp_ver_registros_entrenamiento(?, ?)").
		WithArgs("ana", int64(7)).
		WillReturnRows(rsRegs)
	resp, body = env.req(t, "GET", "/entrenamientos/7/registros", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"distancia_km":12.5,"esfuerzo":8`) {
		t.Fatalf("registros inesperados: %s", string(body))
	}

	// Plantillas: crear, listar, crear desde plantilla
	env.mock.ExpectExec("CALL sp_crear_plantilla(?, ?, ?, ?, ?, @id)").
		WithArgs("ana", "carrera", "Base 10K", nil, `[{"series":[{"tipo_trabajo":"DISTANCIA","valor_trabajo":10000}]}]`).
		WillReturnResult(sqlmock.NewResult(0, 1))
	env.mock.ExpectQuery("SELECT @id").WillReturnRows(sqlmock.NewRows([]string{"@id"}).AddRow(int64(15)))
	resp, body = env.req(t, "POST", "/plantillas", tok,
		`{"disciplina":"carrera","titulo":"Base 10K","bloques":[{"series":[{"tipo_trabajo":"DISTANCIA","valor_trabajo":10000}]}]}`)
	assertStatus(t, resp, body, http.StatusCreated)
	if string(bytes.TrimSpace(body)) != `{"id":15}` {
		t.Fatalf("esperaba {\"id\":15}, obtuve %s", string(body))
	}

	rsPlant := sqlmock.NewRows([]string{"id", "disciplina", "titulo", "notas", "creado_en"}).
		AddRow(int64(15), "carrera", "Base 10K", nil, "2026-12-28 00:00:00")
	env.mock.ExpectQuery("CALL sp_ver_mis_plantillas(?)").WithArgs("ana").WillReturnRows(rsPlant)
	resp, body = env.req(t, "GET", "/plantillas", tok, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"Base 10K"`) {
		t.Fatalf("plantillas inesperadas: %s", string(body))
	}

	env.mock.ExpectExec("CALL sp_crear_desde_plantilla(?, ?, ?, ?, ?, ?, @id)").
		WithArgs("ana", int64(15), "2027-02-01", nil, nil, nil).
		WillReturnResult(sqlmock.NewResult(0, 1))
	env.mock.ExpectQuery("SELECT @id").WillReturnRows(sqlmock.NewRows([]string{"@id"}).AddRow(int64(20)))
	resp, body = env.req(t, "POST", "/plantillas/15/entrenamientos", tok, `{"fecha_programada":"2027-02-01"}`)
	assertStatus(t, resp, body, http.StatusCreated)
	if string(bytes.TrimSpace(body)) != `{"id":20}` {
		t.Fatalf("esperaba {\"id\":20}, obtuve %s", string(body))
	}

	// Eliminar entrenamiento
	env.mock.ExpectExec("CALL sp_eliminar_entrenamiento(?, ?)").
		WithArgs("ana", int64(20)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/entrenamientos/20", tok, "")
	assertStatus(t, resp, body, http.StatusNoContent)
}

func TestCatalogosYAdmin(t *testing.T) {
	env := nuevoEntorno(t, 0)
	defer env.cleanup()
	tokAdmin := env.token(t, "admin", true)
	tokUser := env.token(t, "Luis", false)

	// Catálogo de disciplinas
	rsDisc := sqlmock.NewRows([]string{"nombre", "permite_distancia", "permite_repeticiones", "requiere_ejercicio", "permite_peso"}).
		AddRow("gimnasio", false, true, true, true)
	env.mock.ExpectQuery("CALL sp_listar_disciplinas()").WillReturnRows(rsDisc)
	resp, body := env.req(t, "GET", "/disciplinas", tokUser, "")
	assertStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"permite_peso":true`) {
		t.Fatalf("disciplinas inesperadas: %s", string(body))
	}

	// Catálogo de ejercicios vacío -> []
	env.mock.ExpectQuery("CALL sp_listar_ejercicios()").WillReturnRows(sqlmock.NewRows([]string{"nombre"}))
	resp, body = env.req(t, "GET", "/ejercicios", tokUser, "")
	assertStatus(t, resp, body, http.StatusOK)
	if string(bytes.TrimSpace(body)) != "[]" {
		t.Fatalf("esperaba [], obtuve %s", string(body))
	}

	// Admin crear ejercicio sin permiso -> 403
	env.mock.ExpectExec("CALL sp_admin_crear_ejercicio(?, ?)").
		WithArgs("Luis", "sentadilla").
		WillReturnError(errSQL45000("Acción reservada a administradores"))
	resp, body = env.req(t, "POST", "/admin/ejercicios", tokUser, `{"nombre":"sentadilla"}`)
	assertStatus(t, resp, body, http.StatusForbidden)

	// Admin crear ejercicio correcto
	env.mock.ExpectExec("CALL sp_admin_crear_ejercicio(?, ?)").
		WithArgs("admin", "sentadilla").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/admin/ejercicios", tokAdmin, `{"nombre":"sentadilla"}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Admin crear disciplina con campo bool omitido -> pasa nil a MySQL -> 422
	env.mock.ExpectExec("CALL sp_admin_crear_disciplina(?, ?, ?, ?, ?, ?)").
		WithArgs("admin", "remo", true, false, false, nil).
		WillReturnError(errSQL45000("Indica las cuatro opciones de la disciplina"))
	resp, body = env.req(t, "POST", "/admin/disciplinas", tokAdmin,
		`{"nombre":"remo","permite_distancia":true,"permite_repeticiones":false,"requiere_ejercicio":false}`)
	assertStatus(t, resp, body, http.StatusUnprocessableEntity)

	// Admin crear disciplina correcta
	env.mock.ExpectExec("CALL sp_admin_crear_disciplina(?, ?, ?, ?, ?, ?)").
		WithArgs("admin", "remo", true, false, false, false).
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "POST", "/admin/disciplinas", tokAdmin,
		`{"nombre":"remo","permite_distancia":true,"permite_repeticiones":false,"requiere_ejercicio":false,"permite_peso":false}`)
	assertStatus(t, resp, body, http.StatusCreated)

	// Admin cambiar contraseña invalida sesiones del usuario (sin importar mayúsculas)
	env.mock.ExpectExec("CALL sp_admin_cambiar_passwd(?, ?, ?)").
		WithArgs("admin", "luis", "claveNueva123").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "PUT", "/admin/usuarios/luis/passwd", tokAdmin, `{"passwd_nueva":"claveNueva123"}`)
	assertStatus(t, resp, body, http.StatusNoContent)
	resp, body = env.req(t, "GET", "/yo", tokUser, "")
	assertStatus(t, resp, body, http.StatusUnauthorized)

	// Admin eliminar usuario invalida sus sesiones
	tokUser2 := env.token(t, "Luis", false)
	env.mock.ExpectExec("CALL sp_admin_eliminar_usuario(?, ?)").
		WithArgs("admin", "luis").
		WillReturnResult(sqlmock.NewResult(0, 1))
	resp, body = env.req(t, "DELETE", "/admin/usuarios/luis", tokAdmin, "")
	assertStatus(t, resp, body, http.StatusNoContent)
	resp, body = env.req(t, "GET", "/yo", tokUser2, "")
	assertStatus(t, resp, body, http.StatusUnauthorized)

	// Error técnico no-45000 -> 500 genérico sin filtrar detalle interno
	env.mock.ExpectQuery("CALL sp_listar_ejercicios()").
		WillReturnError(errors.New("dial tcp 127.0.0.1:3306: connection refused"))
	resp, body = env.req(t, "GET", "/ejercicios", tokAdmin, "")
	assertStatus(t, resp, body, http.StatusInternalServerError)
	assertErrorMsg(t, body, "Error interno")
}
