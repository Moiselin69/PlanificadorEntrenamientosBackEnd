. ./comun.sh; preparar permisos
usuarios ana
C="'${DB}_app'@'localhost'"
P="mysql.procs_priv WHERE User='${DB}_app'"
ROUT="information_schema.routines WHERE routine_schema='$DB'"
igual "todos los públicos tienen permiso" "SELECT GROUP_CONCAT(routine_name) FROM $ROUT AND routine_name NOT LIKE 'sp\_interno\_%' AND routine_name NOT IN (SELECT Routine_name COLLATE utf8mb3_general_ci FROM $P)" "NULL"
igual "ningún interno lo tiene" "SELECT COUNT(*) FROM $P AND Routine_name LIKE 'sp\_interno\_%'" "0"
igual "sin permisos sobre toda la base" "SELECT COUNT(*) FROM mysql.db WHERE User='${DB}_app'" "0"
igual "modo estricto en todos" "SELECT COUNT(*) FROM $ROUT AND sql_mode NOT LIKE '%STRICT_TRANS_TABLES%'" "0"

# Conectados de verdad como la aplicación
haz "ALTER USER $C IDENTIFIED BY 'Prueba-1234'"
RAIZ=$MYSQL
app() { MYSQL="$RAIZ --user=${DB}_app --password=Prueba-1234" ; "$@"; MYSQL=$RAIZ; }
app haz   "CALL sp_crear_entrenamiento('ana','carrera','2099-01-01','x',NULL,'$BLOQUES',@x)"
app falla "error traducido con la cuenta de la app" "CALL sp_crear_entrenamiento('ana','carrera','2099-02-30','x',NULL,'$BLOQUES',@x)" "Alguna fecha no es válida"
case $(app sql "SELECT * FROM usuarios") in *"SELECT command denied"*) ok;; *) ko "la app no lee tablas" "denegado" "otro";; esac
case $(app sql "CALL sp_interno_conservar_historial('x',NULL)") in *"execute command denied"*) ok;; *) ko "la app no llama a los internos" "denegado" "otro";; esac

# Reinstalar procedimientos: conserva datos, contraseña y permisos, y retira los sobrantes
haz "GRANT EXECUTE ON $DB.* TO $C"
(cd "$TMP" && $MYSQL < instalar_procedimientos.sql >/dev/null 2>&1) && ok || ko "reinstalar" "sin error" "error"
app haz "CALL sp_listar_disciplinas()"
igual "retirado el permiso global" "SELECT COUNT(*) FROM mysql.db WHERE User='${DB}_app'" "0"
igual "datos intactos" "SELECT COUNT(*) FROM entrenamientos" "1"

# Instalar de nuevo: base vacía y recién creada, con la misma cuenta y contraseña
haz "CREATE TABLE sobrante (id INT)"
(cd "$TMP" && $MYSQL < instalar.sql >/dev/null 2>&1) && ok || ko "instalar sobre datos" "sin error" "error"
igual "borra los datos" "SELECT (SELECT COUNT(*) FROM usuarios), (SELECT COUNT(*) FROM entrenamientos)" "0|0"
igual "y las tablas que ya no están en el esquema" "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$DB' AND table_name='sobrante'" "0"
igual "vuelve a poner las disciplinas" "SELECT COUNT(*) FROM disciplinas" "5"
usuarios ana
app haz "CALL sp_listar_disciplinas()"
terminar
