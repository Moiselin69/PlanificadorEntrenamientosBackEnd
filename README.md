# Planificador de entrenamientos: base de datos

MySQL 8.0 (8.0.18 o posterior). Toda la lógica está en procedimientos almacenados; la
aplicación se conecta con una cuenta que solo puede ejecutarlos.

## Instalación

Desde esta carpeta, con el cliente `mysql` y una cuenta administradora:

```bash
mysql -u root -p < instalar.sql                  # desde cero: BORRA la base y la crea vacía
mysql -u root -p < instalar_procedimientos.sql   # tras cambiar un procedimiento
```

- ⚠️ `instalar.sql` **borra la base `planificador` con todos sus datos, sin preguntar**, y la vuelve
  a crear. Es así solo durante la fase de pruebas: antes de tener datos reales, quita de él la línea
  `DROP DATABASE`. Reinicia la API después de ejecutarlo, para cerrar las sesiones de usuarios que
  ya no existen.
- La primera vez, `instalar.sql` muestra **una sola vez** la contraseña aleatoria de
  `planificador_app`. Guárdala en la configuración de la aplicación. Al reinstalar no cambia.
- `instalar_procedimientos.sql` no toca los datos. Úsalo en vez de ejecutar un archivo
  suelto: recrear un procedimiento borra sus permisos y este script los vuelve a dar.
- Al añadir un procedimiento público, súmalo también a `permisos.sql` (las pruebas avisan).
  Los `sp_interno_*` nunca llevan permiso.
- `migracion_distancia_km.sql` es para bases creadas cuando aún se guardaba la duración de lo
  realizado: la cambia por los kilómetros. **Borra las duraciones ya guardadas**, así que haz antes
  una copia. Con la API parada, ejecútalo una vez, después `instalar_procedimientos.sql`, y arranca
  la versión nueva de la API. Si los datos no importan, basta con `instalar.sql`.
- El primer administrador de la aplicación se nombra a mano:
  `UPDATE usuarios SET es_admin = TRUE WHERE nombre_usuario = '...';`
- El catálogo de ejercicios empieza vacío: hasta usar `sp_admin_crear_ejercicio` no se
  pueden crear entrenamientos de gimnasio.

## Pruebas

```bash
MYSQL="mysql -u root -pCLAVE" tests/ejecutar.sh
```

Usan bases y cuentas temporales `plantest_*`; no tocan `planificador`.

## Convenciones para la aplicación

- `p_usuario` y `p_admin` salen de la sesión iniciada, nunca de lo que envíe el cliente.
- Los errores llegan con SQLSTATE `45000` y mensaje en español, listo para mostrar.
  Cualquier otro SQLSTATE es un fallo de conexión o de programación (número de parámetros,
  texto donde va un número, `p_usuario` de más de 32 caracteres): MySQL lo lanza antes de
  entrar en el procedimiento. Regístralo y muestra un mensaje genérico.
- Las fechas se envían como `'AAAA-MM-DD'`. "Hoy" es la fecha del servidor MySQL en la zona
  horaria de la conexión: configúrala en la aplicación.
- Los procedimientos abren y cierran su propia transacción; no los llames dentro de otra.
- Las listas `grupos` y `usuarios` son arrays JSON, sin orden garantizado.

## Reglas de los entrenamientos

| Situación | Editar, borrar, desasignar |
|---|---|
| Sin asignar, de cualquier fecha, o plantilla | Sí |
| Asignado para una fecha futura | Sí, salvo moverlo al pasado |
| Asignado para hoy o antes | No: es historial |

- No se puede asignar a otros un entrenamiento de fecha pasada. Uno mismo sí puede anotárselo.
- Al romper con un entrenador, salir de un grupo, borrarlo o pasar a DEPORTISTA solo se
  retira lo **futuro**. Quien deja un grupo se lleva los entrenamientos del grupo de hoy o
  antes, desde su fecha de alta, y los que hubiera registrado.
- Al borrar una cuenta se borran sus plantillas, sus entrenamientos futuros y los que nadie
  más tenía. Los que ya son historial de otros se conservan con `creado_por = NULL`.
- Lo realizado se registra una vez, desde el día programado, y no se modifica.
- Los kilómetros realizados son opcionales, de 0,001 a 999,999 (se redondean al metro), y solo se
  admiten si la disciplina tiene `permite_distancia` (piragüismo, carrera, natación…; no gimnasio
  ni bici estática). La duración no se guarda.

## Reglas de grupos y cuentas

- Las invitaciones son del grupo: cualquier administrador las ve y las cancela, y siguen
  valiendo aunque quien invitó deje de serlo. Las acepta el invitado. Las solicitudes las
  acepta cualquier administrador.
- Quien deja de ser administrador no puede volver a serlo por su cuenta, tampoco el creador.
  Al creador nadie más puede rebajarlo, pero otro administrador puede devolverle el rol.
- Tras 10 contraseñas incorrectas en un día la cuenta no puede entrar hasta el día siguiente
  (`c_max_intentos` en `procedimiento_loggin.sql`). Un acierto pone el contador a cero y
  `sp_admin_cambiar_passwd` la desbloquea.

## Formato de `p_bloques`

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

- Obligatorios: `series`, `tipo_trabajo` y `valor_trabajo`. Un campo desconocido da error.
- `tipo_trabajo`: `TIEMPO` (segundos), `DISTANCIA` (metros) o `REPETICIONES`.
- `tipo_descanso`: `TIEMPO` (segundos), `DISTANCIA` (metros) o `NINGUNO`.
- Los valores son enteros. `peso_kg` admite decimales y se redondea a dos.
- Cada disciplina decide si admite distancia, repeticiones o peso y si exige ejercicio.

## Procedimientos

| Procedimiento | Para qué |
|---|---|
| `sp_registrar_usuario`, `sp_login_usuario`, `sp_cambiar_passwd` | Cuentas |
| `sp_crear_grupo`, `sp_borrar_grupo`, `sp_ver_mis_grupos` | Grupos |
| `sp_cambiar_rol`, `sp_eliminar_miembro_grupo` | Miembros (salir o expulsar) |
| `sp_enviar_peticion_grupo`, `sp_responder_peticion_grupo` | Solicitudes e invitaciones; responder `FALSE` rechaza o cancela |
| `sp_enviar_peticion_entrenador`, `sp_responder_peticion_entrenador` | Igual, para entrenadores |
| `sp_listar_peticiones`, `sp_listar_peticiones_enviadas` | Por responder / a la espera de la otra parte (dos resultados: grupos y entrenadores) |
| `sp_eliminar_entrenador`, `sp_ver_mis_entrenadores_deportistas` | Relación entrenador-deportista |
| `sp_crear_entrenamiento`, `sp_editar_entrenamiento`, `sp_eliminar_entrenamiento` | Entrenamientos; editar y eliminar valen también para plantillas |
| `sp_crear_plantilla`, `sp_ver_mis_plantillas`, `sp_crear_desde_plantilla` | Plantillas |
| `sp_asignar_entrenamiento`, `sp_desasignar_entrenamiento` | A un grupo o a una persona |
| `sp_ver_entrenamientos_asignados` | Calendario e historial propio, con lo realizado |
| `sp_ver_entrenamientos_creados`, `sp_ver_detalle_entrenamiento` | Consultas |
| `sp_registrar_entrenamiento_realizado` | El deportista anota si lo hizo, fecha, kilómetros (si la disciplina permite distancia), esfuerzo (1-10) y comentario |
| `sp_ver_registros_entrenamiento` | El creador ve lo que anotaron sus deportistas actuales |
| `sp_listar_disciplinas`, `sp_listar_ejercicios` | Catálogos |
| `sp_admin_eliminar_usuario`, `sp_admin_cambiar_passwd`, `sp_admin_crear_ejercicio`, `sp_admin_crear_disciplina` | Administración de la aplicación |

Los parámetros están comentados en la cabecera de cada procedimiento.
