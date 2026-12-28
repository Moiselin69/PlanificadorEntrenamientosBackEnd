. ./comun.sh; preparar historial
usuarios coach ana luis eva admin
haz "UPDATE usuarios SET es_admin = TRUE WHERE nombre_usuario = 'admin'; CALL sp_crear_grupo('coach','Club',NULL)"
for u in ana luis; do entrenador $u coach; unir coach Club $u DEPORTISTA; done
haz "UPDATE grupo_miembros SET fecha_alta = NOW() - INTERVAL 30 DAY"
dar()  { haz "SET @i=$(id "$1"); CALL sp_asignar_entrenamiento('coach',@i,$2,$3)"; }
for t in dir_viejo dir_hoy dir_futuro; do crear coach $t; dar $t NULL "'ana'"; done
for t in gru_previo gru_viejo gru_hoy gru_futuro; do crear coach $t; dar $t "'Club'" NULL; done
crear coach propio; dar propio NULL "'coach'"
crear coach suelto; envejecer suelto 5
envejecer gru_previo 60; envejecer dir_viejo 6; envejecer gru_viejo 5; envejecer propio 4; envejecer dir_hoy 0; envejecer gru_hoy 0

# Lo asignado de hoy o antes no se toca
B="Un entrenamiento asignado para hoy o días pasados no se puede modificar"
for t in dir_viejo dir_hoy gru_viejo gru_hoy; do
    falla "editar $t" "SET @i=$(id $t); CALL sp_editar_entrenamiento('coach',@i,NULL,NULL,'X',NULL,NULL)" "$B"
    falla "borrar $t" "SET @i=$(id $t); CALL sp_eliminar_entrenamiento('coach',@i)" "$B"
done
falla "desasignar pasado" "SET @i=$(id dir_viejo); CALL sp_desasignar_entrenamiento('coach',@i,NULL,'ana')" "$B"
haz   "SET @i=$(id dir_futuro); CALL sp_editar_entrenamiento('coach',@i,NULL,NULL,NULL,'nota',NULL)"
igual "lo futuro asignado sí se edita" "SELECT notas FROM entrenamientos WHERE titulo='dir_futuro'" "nota"
falla "mover lo asignado al pasado" "SET @i=$(id dir_futuro); CALL sp_editar_entrenamiento('coach',@i,NULL,CURDATE() - INTERVAL 1 DAY,NULL,NULL,NULL)" "Un entrenamiento asignado no se puede mover a una fecha pasada"
haz   "SET @i=$(id suelto); CALL sp_editar_entrenamiento('coach',@i,NULL,NULL,NULL,'n',NULL)"
A="No se puede asignar a otros un entrenamiento de una fecha pasada"
falla "asignar pasado a otra persona" "SET @i=$(id suelto); CALL sp_asignar_entrenamiento('coach',@i,NULL,'ana')" "$A"
falla "asignar pasado a un grupo"     "SET @i=$(id suelto); CALL sp_asignar_entrenamiento('coach',@i,'Club',NULL)" "$A"
falla "ajeno" "SET @i=$(id suelto); CALL sp_eliminar_entrenamiento('ana',@i)" "El entrenamiento no existe o no es tuyo"

# Registro de lo realizado
reg() { echo "SET @i=$(id $2); CALL sp_registrar_entrenamiento_realizado('$1',@i,$3)"; }
falla "futuro"        "$(reg ana dir_futuro "TRUE,NULL,NULL,NULL,NULL")" "Todavía no puedes registrar un entrenamiento futuro"
falla "no asignado"   "$(reg luis dir_viejo "TRUE,NULL,NULL,NULL,NULL")" "No tienes asignado ese entrenamiento"
falla "esfuerzo 11"   "$(reg ana dir_viejo "TRUE,NULL,NULL,11,NULL")" "El esfuerzo va de 1 a 10"
falla "0 km"          "$(reg ana dir_viejo "TRUE,NULL,0,NULL,NULL")" "Los kilómetros deben ser mayores que cero"
falla "km negativos"  "$(reg ana dir_viejo "TRUE,NULL,-3,NULL,NULL")" "Los kilómetros deben ser mayores que cero"
falla "menos de medio metro" "$(reg ana dir_viejo "TRUE,NULL,0.0004,NULL,NULL")" "Los kilómetros deben ser mayores que cero"
falla "demasiados km" "$(reg ana dir_viejo "TRUE,NULL,1000,NULL,NULL")" "Algún número está fuera de rango"
falla "km enormes"    "$(reg ana dir_viejo "TRUE,NULL,1e300,NULL,NULL")" "Algún número está fuera de rango"
falla "no hecho con km" "$(reg ana dir_viejo "FALSE,NULL,5,NULL,NULL")" "Si no lo completaste, solo puedes añadir un comentario"
falla "fecha futura"  "$(reg ana dir_viejo "TRUE,CURDATE() + INTERVAL 1 DAY,NULL,NULL,NULL")" "La fecha de realización no puede ser futura"
falla "no hecho con esfuerzo" "$(reg ana dir_viejo "FALSE,NULL,NULL,5,NULL")" "Si no lo completaste, solo puedes añadir un comentario"
falla "comentario enorme" "$(reg ana dir_viejo "TRUE,NULL,NULL,5,REPEAT('x',600)")" "Algún texto es demasiado largo"
haz   "$(reg ana dir_viejo "TRUE,NULL,12.5,7,'bien'"); $(reg ana gru_previo "TRUE,NULL,NULL,NULL,NULL"); $(reg luis gru_viejo "FALSE,NULL,NULL,NULL,'lesión'")"
falla "no se cambia"  "$(reg ana dir_viejo "TRUE,NULL,1,1,NULL")" "Ya has registrado este entrenamiento"
ver() { echo "SET @i=$(id $1); CALL sp_ver_registros_entrenamiento('coach',@i)"; }
HORA=$(sql "SELECT registrado_en FROM entrenamientos_realizados WHERE nombre_usuario='ana' LIMIT 1")
igual "el entrenador lo ve" "SELECT 1; $(ver dir_viejo)" "1;ana|1|$(sql 'SELECT CURDATE() - INTERVAL 6 DAY')|12.500|7|bien|$HORA"
falla "otro no lo ve"  "SET @i=$(id dir_viejo); CALL sp_ver_registros_entrenamiento('luis',@i)" "El entrenamiento no existe o no es tuyo"

# Kilómetros según la disciplina (luis se anota los suyos)
haz "CALL sp_admin_crear_ejercicio('admin','sentadilla')"
anotar() { haz "CALL sp_crear_entrenamiento('luis','$1',$FUTURO,'km_$1',NULL,'${2:-$BLOQUES}',@x); CALL sp_asignar_entrenamiento('luis',@x,NULL,'luis')"; envejecer "km_$1" 1; }
for d in piraguismo carrera natacion bici_estatica; do anotar $d; done
anotar gimnasio '[{"series":[{"ejercicio":"sentadilla","tipo_trabajo":"REPETICIONES","valor_trabajo":8}]}]'
for d in bici_estatica gimnasio; do
    falla "km en $d" "$(reg luis km_$d "TRUE,NULL,5,NULL,NULL")" "En esta disciplina no se registran kilómetros"
    haz "$(reg luis km_$d "TRUE,NULL,NULL,6,NULL")"
done
for d in piraguismo carrera; do haz "$(reg luis km_$d "TRUE,NULL,10.25,NULL,NULL")"; done
haz "$(reg luis km_natacion "TRUE,NULL,1.525,NULL,NULL")"
igual "km guardados por disciplina" "SELECT e.titulo, r.distancia_km FROM entrenamientos_realizados r JOIN entrenamientos e ON e.id = r.entrenamiento_id WHERE e.titulo LIKE 'km\\_%' ORDER BY e.titulo" "km_bici_estatica|NULL;km_carrera|10.250;km_gimnasio|NULL;km_natacion|1.525;km_piraguismo|10.250"
CAL=$($MYSQL -B "$DB" -e "CALL sp_ver_entrenamientos_asignados('luis','2000-01-01','2100-01-01')" 2>/dev/null)
case $CAL in *duracion*) ko "calendario sin duración" "sin duracion" "$CAL";; *distancia_km*1.525*) ok;; *) ko "calendario con km" "1.525" "$CAL";; esac
haz "DELETE FROM entrenamientos WHERE titulo LIKE 'km\\_%'"

TODO=gru_previo,dir_viejo,gru_viejo,dir_hoy,gru_hoy
tiene "punto de partida" ana "$TODO,dir_futuro,gru_futuro"
haz   "CALL sp_eliminar_entrenador('ana','ana','coach')"
tiene "al dejar al entrenador solo se va lo futuro directo" ana "$TODO,gru_futuro"
igual "el antiguo entrenador ya no ve su registro" "$(ver dir_viejo)" ""
igual "... pero sí el del grupo que comparten" "$(ver gru_previo) ;" "ana|1|$(sql 'SELECT CURDATE() - INTERVAL 60 DAY')|NULL|NULL|NULL|$(sql "SELECT registrado_en FROM entrenamientos_realizados WHERE nombre_usuario='ana' ORDER BY entrenamiento_id DESC LIMIT 1")"
haz   "CALL sp_eliminar_miembro_grupo('ana','Club','ana')"
tiene "al salir del grupo conserva todo lo de hoy y lo pasado" ana "$TODO"

unir coach Club eva ENTRENADOR
tiene "quien entra ve lo anterior del grupo" eva gru_previo,gru_viejo,gru_hoy,gru_futuro
haz "CALL sp_crear_entrenamiento('eva','carrera',$FUTURO,'eva_futuro',NULL,'$BLOQUES',@x); CALL sp_asignar_entrenamiento('eva',@x,'Club',NULL); CALL sp_crear_entrenamiento('eva','carrera',$FUTURO,'eva_viejo',NULL,'$BLOQUES',@x); CALL sp_asignar_entrenamiento('eva',@x,'Club',NULL)"
envejecer eva_viejo 1
haz "CALL sp_cambiar_rol('coach','Club','eva','DEPORTISTA')"
tiene "degradar a la entrenadora solo retira lo futuro" luis gru_previo,gru_viejo,eva_viejo,gru_hoy,gru_futuro
haz "CALL sp_eliminar_miembro_grupo('coach','Club','eva')"
tiene "eva se lleva solo lo de su etapa" eva gru_hoy

haz "CALL sp_crear_plantilla('coach','carrera','plantilla',NULL,'$BLOQUES',@x); CALL sp_admin_eliminar_usuario('admin','coach')"
tiene "borrada la cuenta del entrenador, ana conserva" ana "$TODO"
tiene "... y luis" luis gru_previo,gru_viejo,eva_viejo,gru_hoy
igual "sus futuros, plantillas, propios y sueltos se borran" "SELECT COUNT(*) FROM entrenamientos WHERE titulo IN ('dir_futuro','gru_futuro','plantilla','propio','suelto')" "0"
igual "los conservados quedan sin autor" "SELECT COUNT(*) FROM entrenamientos WHERE creado_por IS NULL" "5"
igual "el registro sigue ahí" "SELECT esfuerzo FROM entrenamientos_realizados WHERE nombre_usuario='ana' AND comentario='bien'" "7"
haz "CALL sp_borrar_grupo('luis','Club')"
tiene "borrado el grupo, luis conserva su etapa" luis gru_viejo,eva_viejo,gru_hoy
terminar
