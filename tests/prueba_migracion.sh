. ./comun.sh; preparar migracion
usuarios ana
crear ana viejo; haz "SET @i=$(id viejo); CALL sp_asignar_entrenamiento('ana',@i,NULL,'ana')"; envejecer viejo 2
haz "SET @i=$(id viejo); CALL sp_registrar_entrenamiento_realizado('ana',@i,TRUE,NULL,NULL,7,'bien')"
# Columnas y CHECK de la tabla, sin depender del orden en que se crearon los CHECK
forma() { sql "SELECT column_name, column_type, is_nullable, ordinal_position FROM information_schema.columns WHERE table_schema='$DB' AND table_name='entrenamientos_realizados' ORDER BY ordinal_position; SELECT constraint_name, check_clause FROM information_schema.check_constraints WHERE constraint_schema='$DB' AND constraint_name LIKE 'chk\_realizados%' ORDER BY 1"; }
NUEVA=$(forma)
# Vuelve al esquema antiguo, con una duración guardada
haz "ALTER TABLE entrenamientos_realizados DROP CHECK chk_realizados_distancia, DROP COLUMN distancia_km, ADD COLUMN duracion_segundos INT NULL AFTER fecha_realizacion, ADD CONSTRAINT chk_realizados_duracion CHECK (duracion_segundos > 0)"
haz "UPDATE entrenamientos_realizados SET duracion_segundos = 3600"

migrar() { (cd "$TMP" && $MYSQL < "$1" 2>&1 | grep ERROR); }
r=$(migrar migracion_distancia_km.sql; migrar instalar_procedimientos.sql); [ -z "$r" ] && ok || ko "migrar" "sin error" "$r"
r=$(forma); [ "$r" = "$NUEVA" ] && ok || ko "la tabla migrada es como la nueva" "$NUEVA" "$r"
igual "conserva el resto del registro" "SELECT completado, distancia_km, esfuerzo, comentario FROM entrenamientos_realizados" "1|NULL|7|bien"
r=$(migrar migracion_distancia_km.sql); [ -n "$r" ] && ok || ko "repetirla da error" "ERROR" "$r"
r=$(forma); [ "$r" = "$NUEVA" ] && ok || ko "repetirla no cambia nada" "$NUEVA" "$r"
terminar
