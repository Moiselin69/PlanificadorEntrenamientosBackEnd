# Guía de Frontend — Planificador de Entrenamientos

Documento de contexto, contrato de la API y especificación de vistas para el equipo de frontend.

---

## 1. Contexto de la aplicación

**Planificador de Entrenamientos** es una aplicación multi-disciplina para que deportistas y entrenadores planifiquen sesiones, organicen grupos de entrenamiento, gestionen plantillas reutilizables y registren lo realizado en su historial.

### Roles y actores

Un mismo usuario puede actuar a la vez como deportista (recibe entrenamientos) y como entrenador (crea y asigna entrenamientos):

- **Usuario / Deportista:** consulta su calendario, ve el detalle de los entrenamientos asignados, registra si los ha completado, puede crearse sus propios entrenamientos y pertenecer a grupos o autorizar entrenadores.
- **Entrenador (individual o en grupo):** crea entrenamientos y plantillas, los asigna a sus deportistas autorizados o a grupos donde tenga rol `ENTRENADOR` o `ADMINISTRADOR`, y consulta lo que han registrado sus deportistas.
- **Administrador de grupo:** gestiona miembros de un grupo (invitaciones, solicitudes, cambios de rol, expulsiones) y puede borrar el grupo si el creador ya no está. El creador del grupo tiene protección extra (nadie puede rebajarle el rol ni expulsarle, y solo él puede borrar el grupo mientras siga en él).
- **Administrador de la aplicación (`es_admin = true`):** mantiene los catálogos globales (disciplinas y ejercicios) y puede restablecer contraseñas (desbloqueando cuentas) o eliminar usuarios.

### Reglas de negocio clave para la interfaz

1. **Historial inmutable:** un entrenamiento asignado para **hoy o fechas pasadas** pasa a ser historial: no se puede editar, borrar ni desasignar (la API devolverá `409`). Si no está asignado a nadie, o es futuro, o es una plantilla, sí se puede modificar.
2. **Registro único de lo realizado:** un deportista solo puede registrar un entrenamiento asignado **desde el día programado en adelante** y **una sola vez** (no se puede editar después). La interfaz **debe pedir confirmación** antes de enviar `POST /entrenamientos/:id/registro`.
3. **Disciplinas dinámicas:** el formulario de creación/edición de bloques y series debe adaptarse a las cuatro reglas que devuelve `GET /disciplinas`:
   - `permite_distancia`: habilita `DISTANCIA` en `tipo_trabajo` y `tipo_descanso`.
   - `permite_repeticiones`: habilita `REPETICIONES` en `tipo_trabajo`.
   - `requiere_ejercicio`: exige seleccionar un ejercicio de `GET /ejercicios`.
   - `permite_peso`: habilita el campo `peso_kg`.
   - *Nota:* el catálogo de ejercicios empieza vacío hasta que un administrador cree ejercicios (`POST /admin/ejercicios`), por lo que en disciplinas con `requiere_ejercicio = true` debe mostrarse un aviso si la lista está vacía.
4. **Peticiones bidireccionales:**
   - En **grupos**: un usuario envía una `SOLICITUD` (la acepta un admin) o un admin envía una `INVITACION` con rol opcional (la acepta el invitado). Rechazar o cancelar se hace con el mismo endpoint pasando `aceptar: false`.
   - En **entrenadores**: cualquiera de los dos puede enviar la petición y la otra persona la acepta; ambos pueden rechazar/cancelar con `aceptar: false`.
5. **Autor borrado:** en historial ajeno, `creado_por` puede venir como `null` si el autor borró su cuenta; mostrar algo como *"Usuario eliminado"*.

---

## 2. Convenciones técnicas para consumir la API

### Autenticación y sesión

- `POST /login` devuelve un JSON con `{ token, expira_en, usuario }` y además envía una cookie `HttpOnly` (`planificador_session`, `SameSite=Lax`, `Secure`).
- Las peticiones autenticadas aceptan **cualquiera de las dos opciones**:
  - **Cookie `HttpOnly` (recomendado en navegador si frontend y API comparten dominio vía Nginx):** usar `credentials: "include"` en `fetch` / `withCredentials: true` en Axios.
  - **Cabecera `Authorization: Bearer <token>`:** útil para apps móviles, clientes desacoplados o pruebas.
- Guarda el objeto `usuario` devuelto por `/login` (o consulta `GET /yo` al arrancar la app para saber si la sesión sigue activa y si `es_admin` es `true`).
- Si cualquier ruta responde **`401 Unauthorized`**, limpia el estado local y redirige a `/login`.
- Al cambiar la contraseña (`PUT /yo/passwd`), el backend **invalida todas las sesiones** del usuario: el frontend debe redirigir al usuario a `/login` tras el `204`.

### Formatos y parámetros

- **Fechas:** siempre en formato `AAAA-MM-DD` (ej. `"2026-12-28"`). Los timestamps llegan como `"AAAA-MM-DD HH:MM:SS"`.
- **Nombres de grupo y usuario en la URL:** pueden llevar espacios, acentos e incluso `/`. Usa siempre `encodeURIComponent(nombre)` al construir la URL (ej. `/grupos/${encodeURIComponent("Club A/B")}`).
- **Campos opcionales:** envíalos como `null` u omítelos. **No envíes `""` en fechas ni en filtros query**, ya que MySQL los rechaza como fecha inválida.
  - Excepción en `PATCH /entrenamientos/:id`: `null` u omitido = *"no cambiar"*; `""` en `titulo` o `notas` = *"borrar el texto"* (en plantillas el título es obligatorio).
- **Booleanos obligatorios:** nunca omitas `aceptar`, `completado` ni los cuatro flags de disciplina.

### Gestión de errores

Todos los errores responden con `{ "error": "Mensaje legible en español" }`:

| Código HTTP | Significado | Acción recomendada en frontend |
|---|---|---|
| `400` | JSON mal formado o `:id` no numérico | Revisar petición / mostrar aviso |
| `401` | Sin sesión, sesión caducada o login incorrecto | Mostrar error en login o redirigir a `/login` |
| `403` | Sin permiso según reglas de negocio | Mostrar el mensaje `error` tal cual |
| `404` | Recurso inexistente o sin acceso | Mostrar estado "No encontrado" o mensaje `error` |
| `409` | Conflicto (duplicado, historial bloqueado, último admin) | Mostrar el mensaje `error` tal cual |
| `422` | Validación de datos (bloques, fechas, contraseña, etc.) | Mostrar el mensaje `error` junto al formulario |
| `429` | Límite de peticiones por IP o 10 fallos diarios de login | Mostrar el mensaje `error` y deshabilitar reenvío temporalmente |
| `500` | Error técnico interno | Mostrar mensaje genérico *"Error interno"* |
| `503` | Choque temporal de concurrencia | Mostrar el mensaje `error` con botón de reintentar |

---

## 3. Catálogo completo de rutas de la API

### 3.1 Estado y autenticación

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/salud` | No | — | `200` `{ "estado": "ok" }` |
| `POST` | `/usuarios` | No | `{ nombre_usuario, email, nombre_real?, primer_apellido?, segundo_apellido?, passwd }` | `201` |
| `POST` | `/login` | No | `{ identificador, passwd }` *(usuario o email)* | `200` `{ token, expira_en, usuario }` |
| `POST` | `/logout` | Sí | — | `204` |
| `GET` | `/yo` | Sí | — | `200` `{ nombre_usuario, es_admin, creada_en, expira_en }` |
| `PUT` | `/yo/passwd` | Sí | `{ passwd_actual, passwd_nueva }` | `204` *(cierra todas las sesiones)* |

### 3.2 Calendario e historial (vista del deportista)

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/calendario` | Sí | Query obligatoria: `?desde=AAAA-MM-DD&hasta=AAAA-MM-DD` | `200` `EntrenamientoAsignado[]` |
| `GET` | `/entrenamientos/:id` | Sí | — | `200` `DetalleEntrenamiento` *(sirve también para plantillas)* |
| `POST` | `/entrenamientos/:id/registro` | Sí | `{ completado, fecha_realizacion?, distancia_km?, esfuerzo?, comentario? }` | `201` *(una sola vez; si `completado=false`, solo `comentario`)* |

### 3.3 Entrenamientos creados, asignaciones y seguimiento (vista del entrenador/creador)

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/entrenamientos` | Sí | Query opcional: `?desde=AAAA-MM-DD&hasta=AAAA-MM-DD` | `200` `EntrenamientoCreado[]` |
| `POST` | `/entrenamientos` | Sí | `{ disciplina, fecha_programada, titulo?, notas?, bloques }` | `201` `{ "id": number }` |
| `PATCH` | `/entrenamientos/:id` | Sí | `{ disciplina?, fecha_programada?, titulo?, notas?, bloques? }` | `204` *(sirve también para plantillas)* |
| `DELETE` | `/entrenamientos/:id` | Sí | — | `204` *(sirve también para plantillas)* |
| `POST` | `/entrenamientos/:id/asignaciones` | Sí | `{ grupo }` **o** `{ destinatario }` *(solo uno)* | `201` |
| `DELETE` | `/entrenamientos/:id/asignaciones` | Sí | Query: `?grupo=...` **o** `?usuario=...` *(solo uno)* | `204` |
| `GET` | `/entrenamientos/:id/registros` | Sí | — | `200` `RegistroEntrenamiento[]` |

### 3.4 Plantillas

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/plantillas` | Sí | — | `200` `Plantilla[]` |
| `POST` | `/plantillas` | Sí | `{ disciplina, titulo, notas?, bloques }` | `201` `{ "id": number }` |
| `POST` | `/plantillas/:id/entrenamientos` | Sí | `{ fecha_programada, titulo?, notas?, bloques? }` | `201` `{ "id": number }` |

*(Para ver el detalle, editar o eliminar una plantilla se usan `GET /entrenamientos/:id`, `PATCH /entrenamientos/:id` y `DELETE /entrenamientos/:id` con su `id`.)*

### 3.5 Grupos

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/grupos` | Sí | — | `200` `Grupo[]` *(con sus `miembros` ya agrupados)* |
| `POST` | `/grupos` | Sí | `{ nombre_grupo, descripcion? }` | `201` |
| `DELETE` | `/grupos/:grupo` | Sí | — | `204` |
| `PUT` | `/grupos/:grupo/miembros/:usuario/rol` | Sí | `{ rol }` *(`ADMINISTRADOR` \| `ENTRENADOR` \| `DEPORTISTA`)* | `204` |
| `DELETE` | `/grupos/:grupo/miembros/:usuario` | Sí | — *(propio usuario para salir; otro para expulsar)* | `204` |

### 3.6 Peticiones y relaciones entrenador-deportista

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `POST` | `/grupos/:grupo/peticiones` | Sí | `{ nombre_usuario, rol? }` *(propio = solicitud; otro = invitación)* | `201` |
| `PUT` | `/grupos/:grupo/peticiones/:usuario` | Sí | `{ aceptar: boolean }` *(`true` acepta; `false` rechaza/cancela)* | `204` |
| `POST` | `/entrenadores/peticiones` | Sí | `{ deportista, entrenador }` | `201` |
| `PUT` | `/entrenadores/peticiones` | Sí | `{ deportista, entrenador, aceptar: boolean }` | `204` |
| `GET` | `/peticiones/recibidas` | Sí | — | `200` `{ grupos: [], entrenadores: [] }` |
| `GET` | `/peticiones/enviadas` | Sí | — | `200` `{ grupos: [], entrenadores: [] }` |
| `GET` | `/entrenadores` | Sí | — | `200` `{ entrenadores: [], deportistas: [] }` |
| `DELETE` | `/entrenadores/:entrenador/deportistas/:deportista` | Sí | — | `204` |

### 3.7 Catálogos

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `GET` | `/disciplinas` | Sí | — | `200` `Disciplina[]` |
| `GET` | `/ejercicios` | Sí | — | `200` `{ "nombre": string }[]` |

### 3.8 Administración de la aplicación (`es_admin = true`)

| Método | Ruta | Sesión | Cuerpo / Query | Respuesta OK |
|---|---|---|---|---|
| `POST` | `/admin/disciplinas` | Sí (admin) | `{ nombre, permite_distancia, permite_repeticiones, requiere_ejercicio, permite_peso }` | `201` |
| `POST` | `/admin/ejercicios` | Sí (admin) | `{ nombre }` | `201` |
| `PUT` | `/admin/usuarios/:usuario/passwd` | Sí (admin) | `{ passwd_nueva }` | `204` *(desbloquea login e invalida sesiones)* |
| `DELETE` | `/admin/usuarios/:usuario` | Sí (admin) | — | `204` *(irreversible; invalida sesiones)* |

---

## 4. Estructura de `bloques` (entrada y salida)

### Al crear o editar (`POST /entrenamientos`, `PATCH /entrenamientos/:id`, `POST /plantillas`, `POST /plantillas/:id/entrenamientos`)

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

- `tipo_trabajo`: `"TIEMPO"` (segundos), `"DISTANCIA"` (metros) o `"REPETICIONES"`.
- `tipo_descanso`: `"NINGUNO"`, `"TIEMPO"` (segundos) o `"DISTANCIA"` (metros). Si es `"NINGUNO"`, **no enviar** `valor_descanso` (o enviarlo `null`).
- `vueltas` y `cantidad`: enteros positivos (por defecto `1`).
- `peso_kg`: número entre `0.01` y `9999.99` (solo si la disciplina tiene `permite_peso = true`).

### Al consultar detalle (`GET /entrenamientos/:id`)

Los bloques vienen ya agrupados con `bloque_orden`, `bloque_nombre`, `vueltas` y `series` (`serie_orden`, `ejercicio`, `cantidad_series`, `tipo_trabajo`, `valor_trabajo`, `peso_kg`, `tipo_descanso`, `valor_descanso`, `serie_notas`). Al abrir el formulario de edición, basta con mapear estos campos al formato de entrada anterior.

---

## 5. Vistas que debe implementar el programador de frontend

### 5.1 Autenticación (rutas públicas)

1. **Login (`/login`)**
   - Campos: identificador (usuario o email) y contraseña.
   - Enlace a registro.
   - Llamada: `POST /login`.
   - Manejo de errores: `401` credenciales incorrectas, `429` cuenta bloqueada hasta mañana o demasiados intentos por IP.

2. **Registro (`/registro`)**
   - Campos: `nombre_usuario` (3–32 chars, `[A-Za-z0-9_.-]`), `email`, `passwd` (8–128 chars) + confirmación en cliente, y opcionales (`nombre_real`, `primer_apellido`, `segundo_apellido`).
   - Llamada: `POST /usuarios` → tras `201`, redirigir a `/login` (o hacer login automático).

---

### 5.2 Layout general (rutas autenticadas)

- **Barra lateral / navegación superior:**
  - Calendario (`/calendario`)
  - Mis entrenamientos (`/entrenamientos`)
  - Plantillas (`/plantillas`)
  - Grupos (`/grupos`)
  - Entrenadores y deportistas (`/entrenadores`)
  - Peticiones (`/peticiones`) con **badge contador** de `peticiones/recibidas`
  - Mi cuenta (`/cuenta`)
  - **Administración (`/admin`)** *(mostrar solo si `usuario.es_admin === true`)*
  - Botón **Cerrar sesión** (`POST /logout`).

---

### 5.3 Área del deportista

3. **Calendario e historial (`/calendario`)**
   - Selector de semana/mes o rango `desde` – `hasta` (`GET /calendario?desde=...&hasta=...`).
   - Tarjetas por día mostrando disciplina, título, origen (`asignado_directamente` y/o badges con `grupos`), autor (`creado_por` o *"Usuario eliminado"*) y estado visual:
     - **Pendiente** (`completado === null` y fecha futura o hoy)
     - **Sin registrar** (`completado === null` y fecha pasada)
     - **Completado** (`completado === true`, mostrando kilómetros, si los hay, y esfuerzo)
     - **No completado** (`completado === false`)
   - Clic en una tarjeta → abre **Detalle del entrenamiento**.

4. **Detalle de entrenamiento / plantilla (`/entrenamientos/:id`)**
   - Llamada: `GET /entrenamientos/:id`.
   - Muestra cabecera (disciplina, fecha o badge "Plantilla", título, notas, autor) y vista legible de los bloques y series (formateando segundos como `mm:ss` y metros como `m` o `km`).
   - Acciones contextuales:
     - Si el usuario lo tiene asignado, `fecha_programada <= hoy` y aún no lo ha registrado → botón **"Registrar realización"** (abre modal/formulario).
     - Si es el creador y es modificable → botones **Editar**, **Eliminar**, **Asignaciones**.
     - Si es el creador y no es plantilla → enlace/pestaña **"Ver registros de deportistas"**.

5. **Modal / Vista de registro de entrenamiento realizado**
   - Llamada: `POST /entrenamientos/:id/registro`.
   - Toggle obligatorio: **¿Lo completaste?** (`completado: true / false`).
   - Si `completado = true`: campos opcionales `fecha_realizacion` (por defecto la programada, máximo hoy), `distancia_km` (número en kilómetros, de `0.001` a `999.999`; mostrarlo solo si la disciplina tiene `permite_distancia = true` en `GET /disciplinas`, porque en las demás, como gimnasio o bici estática, la API responde `422`), `esfuerzo` (selector 1–10 RPE) y `comentario` (máx. 500 caracteres).
   - Si `completado = false`: ocultar/limpiar fecha, kilómetros y esfuerzo y dejar **solo** `comentario`.
   - **Confirmación explícita obligatoria:** advertir al usuario que el registro se guarda una sola vez y no podrá editarse.

---

### 5.4 Área de planificación y seguimiento (entrenador / creador)

6. **Mis entrenamientos creados (`/entrenamientos`)**
   - Filtros opcionales `desde` y `hasta` (`GET /entrenamientos`).
   - Listado con fecha, disciplina, título, chips de `grupos` y `usuarios` asignados, e indicador de si ya es historial (bloqueado) o modificable.
   - Acciones rápidas: **Nuevo entrenamiento**, **Crear desde plantilla**, **Ver detalle**, **Asignar**, **Ver registros**, **Editar** y **Eliminar** (deshabilitar o avisar si es historial).

7. **Constructor / Editor de entrenamientos y plantillas (`/entrenamientos/nuevo`, `/entrenamientos/:id/editar`, `/plantillas/nueva`)**
   - Carga inicial de catálogos: `GET /disciplinas` y `GET /ejercicios`.
   - Campos de cabecera:
     - `disciplina` (select)
     - `fecha_programada` (solo en entrenamientos, no en plantillas)
     - `titulo` (obligatorio en plantillas, opcional en entrenamientos)
     - `notas`
   - **Editor dinámico de bloques y series:**
     - Añadir, reordenar y eliminar bloques (`nombre`, `vueltas`).
     - Dentro de cada bloque, añadir, reordenar y eliminar series.
     - Mostrar/habilitar solo las opciones válidas según la disciplina elegida (`permite_distancia`, `permite_repeticiones`, `requiere_ejercicio`, `permite_peso`).
     - Si `tipo_descanso === "NINGUNO"`, ocultar y omitir `valor_descanso`.
   - Llamadas: `POST /entrenamientos`, `PATCH /entrenamientos/:id`, `POST /plantillas`.

8. **Panel / Modal de asignaciones (`/entrenamientos/:id/asignaciones`)**
   - Permite asignar el entrenamiento a:
     - **Uno mismo** (`destinatario: miUsuario`)
     - **Un deportista autorizado** (selector alimentado con `deportistas` de `GET /entrenadores`)
     - **Un grupo donde soy `ENTRENADOR` o `ADMINISTRADOR`** (selector filtrado desde `GET /grupos`)
   - Lista las asignaciones actuales (de `grupos` y `usuarios` de `GET /entrenamientos`) con botón para **Desasignar** (`DELETE /entrenamientos/:id/asignaciones?grupo=...` o `?usuario=...`).

9. **Seguimiento de registros de un entrenamiento (`/entrenamientos/:id/registros`)**
   - Llamada: `GET /entrenamientos/:id/registros`.
   - Tabla con deportista, estado (`completado`), `fecha_realizacion`, `distancia_km` (`—` si es `null`), `esfuerzo` (1–10), `comentario` y `registrado_en`.

10. **Biblioteca de plantillas (`/plantillas`)**
    - Listado agrupable/filtrable por disciplina (`GET /plantillas`).
    - Acciones por plantilla:
      - **Usar plantilla** (modal pidiendo `fecha_programada` y opcionalmente sobreescribir título/notas/bloques → `POST /plantillas/:id/entrenamientos`).
      - **Ver / Editar / Eliminar** (reutiliza las vistas de entrenamiento con su `id`).

---

### 5.5 Comunidad: grupos, entrenadores y peticiones

11. **Mis grupos (`/grupos`)**
    - Llamada: `GET /grupos`.
    - Botones superiores: **Crear grupo** (`POST /grupos`) y **Solicitar unirme a un grupo** (`POST /grupos/:grupo/peticiones` con `nombre_usuario: miUsuario`).
    - Lista de tarjetas/acordeones por grupo mostrando descripción, `mi_rol` y la tabla de `miembros` (badge de **Creador** si `es_creador === true`).
    - Acciones dentro de cada grupo:
      - **Salir del grupo** (`DELETE /grupos/:grupo/miembros/:miUsuario`, con aviso de que se perderán entrenamientos futuros del grupo pero se conservará el historial).
      - Si `mi_rol === "ADMINISTRADOR"`:
        - **Invitar usuario** (`POST /grupos/:grupo/peticiones` con `nombre_usuario` y selector de `rol`).
        - **Cambiar rol** de un miembro (`PUT /grupos/:grupo/miembros/:usuario/rol`, deshabilitado para rebajar al creador si no eres tú).
        - **Expulsar miembro** (`DELETE /grupos/:grupo/miembros/:usuario`, deshabilitado sobre el creador).
        - **Borrar grupo** (`DELETE /grupos/:grupo`, con confirmación; visible para el creador o, si ya no hay creador en la lista, para cualquier administrador).

12. **Entrenadores y deportistas (`/entrenadores`)**
    - Llamada: `GET /entrenadores`.
    - Dos secciones o pestañas:
      - **Mis entrenadores** (personas autorizadas para asignarme entrenamientos) + formulario **"Solicitar entrenador"** (`POST /entrenadores/peticiones` con `deportista: miUsuario, entrenador: ...`).
      - **Mis deportistas** (personas a las que puedo asignar entrenamientos) + formulario **"Ofrecerme como entrenador"** (`POST /entrenadores/peticiones` con `deportista: ..., entrenador: miUsuario`).
    - Botón **Finalizar relación** en cada fila (`DELETE /entrenadores/:entrenador/deportistas/:deportista`, con confirmación).

13. **Buzón de peticiones (`/peticiones`)**
    - Dos pestañas:
      - **Recibidas** (`GET /peticiones/recibidas`): subsecciones *Grupos* (invitaciones para mí y solicitudes a grupos que administro) y *Entrenadores*. Botones **Aceptar** (`aceptar: true`) y **Rechazar** (`aceptar: false`).
      - **Enviadas** (`GET /peticiones/enviadas`): subsecciones *Grupos* y *Entrenadores*. Botón **Cancelar** (`aceptar: false`).

---

### 5.6 Cuenta propia y administración

14. **Mi cuenta (`/cuenta`)**
    - Muestra datos de la sesión (`GET /yo`).
    - Formulario **Cambiar contraseña** (`PUT /yo/passwd` con `passwd_actual`, `passwd_nueva` y confirmación).
    - Aviso previo: *"Al cambiar la contraseña se cerrará tu sesión en todos los dispositivos"*.

15. **Panel de administración (`/admin`, solo si `es_admin === true`)**
    - **Pestaña Catálogos:**
      - Lista de disciplinas (`GET /disciplinas`) + formulario **Nueva disciplina** (`POST /admin/disciplinas` con nombre y 4 switches booleanos).
      - Lista de ejercicios (`GET /ejercicios`) + formulario **Nuevo ejercicio** (`POST /admin/ejercicios`).
    - **Pestaña Gestión de usuarios:**
      - Formulario **Restablecer contraseña / desbloquear cuenta** (campo `nombre_usuario` + `passwd_nueva` → `PUT /admin/usuarios/:usuario/passwd`).
      - Formulario **Eliminar cuenta** (campo `nombre_usuario` + doble confirmación irreversible → `DELETE /admin/usuarios/:usuario`).

---

## 6. Despliegue recomendado junto a Nginx

Si sirves el frontend compilado (React, Vue, Svelte, Angular, etc.) desde el mismo Nginx de la Raspberry Pi bajo un prefijo `/api/` o subdominio:

- **Mismo origen (recomendado para evitar CORS y problemas con cookies `SameSite`):**
  - `/` → archivos estáticos del frontend (`try_files $uri $uri/ /index.html;`).
  - `/api/` → `proxy_pass http://127.0.0.1:3000/;` *(si se usa prefijo `/api/`, las peticiones del frontend salen a `/api/login`, `/api/calendario`, etc.; recuerda probar la codificación de nombres de grupo con `/` o usar un subdominio dedicado como `api.tudominio.com`)*.
- **Subdominios separados (`app.tudominio.com` y `api.tudominio.com`):** requiere configurar cabeceras CORS en Nginx (o middleware CORS en Fiber) y preferiblemente usar `Authorization: Bearer <token>`.
