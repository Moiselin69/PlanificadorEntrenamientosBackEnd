USE planificador;

DROP PROCEDURE IF EXISTS sp_ver_entrenamientos_asignados;

DELIMITER $$

-- Calendario e historial: lo asignado y, si lo hay, lo que registró el usuario
CREATE PROCEDURE sp_ver_entrenamientos_asignados(
    IN p_usuario VARCHAR(32),  -- el usuario con sesión iniciada
    IN p_desde   TEXT,         -- 'AAAA-MM-DD'
    IN p_hasta   TEXT          -- ambas fechas incluidas
)
BEGIN
    DECLARE v_desde DATE;
    DECLARE v_hasta DATE;
    DECLARE v_codigo INT;
    DECLARE v_texto  TEXT;

    DECLARE EXIT HANDLER FOR SQLEXCEPTION
    BEGIN
        GET DIAGNOSTICS CONDITION 1 v_codigo = MYSQL_ERRNO, v_texto = MESSAGE_TEXT;
        ROLLBACK;
        CALL sp_interno_lanzar_error(v_codigo, v_texto);
    END;

    SET v_desde = p_desde;
    SET v_hasta = p_hasta;

    IF v_desde IS NULL OR v_hasta IS NULL OR v_desde > v_hasta THEN
        SIGNAL SQLSTATE '45000'
            SET MESSAGE_TEXT = 'Rango de fechas no válido';
    END IF;

    SELECT e.id,
           e.fecha_programada,
           d.nombre AS disciplina,
           e.titulo,
           e.notas,
           e.creado_por,        -- NULL si su autor borró la cuenta
           EXISTS (
               SELECT 1 FROM entrenamiento_usuarios eu
               WHERE eu.entrenamiento_id = e.id
                 AND eu.nombre_usuario = p_usuario
           ) AS asignado_directamente,
           IFNULL((
               SELECT JSON_ARRAYAGG(eg.nombre_grupo)
               FROM entrenamiento_grupos eg
               JOIN grupo_miembros m ON m.nombre_grupo = eg.nombre_grupo
               WHERE eg.entrenamiento_id = e.id
                 AND m.nombre_usuario = p_usuario
           ), JSON_ARRAY()) AS grupos,
           r.completado,        -- NULL si aún no lo ha registrado
           r.fecha_realizacion,
           r.distancia_km,
           r.esfuerzo,
           r.comentario
    FROM entrenamientos e
    JOIN disciplinas d ON d.id = e.disciplina_id
    LEFT JOIN entrenamientos_realizados r ON r.entrenamiento_id = e.id
                                         AND r.nombre_usuario = p_usuario
    WHERE e.fecha_programada BETWEEN v_desde AND v_hasta
      AND (
          EXISTS (SELECT 1 FROM entrenamiento_usuarios eu
                  WHERE eu.entrenamiento_id = e.id
                    AND eu.nombre_usuario = p_usuario)
          OR EXISTS (SELECT 1 FROM entrenamiento_grupos eg
                     JOIN grupo_miembros m ON m.nombre_grupo = eg.nombre_grupo
                     WHERE eg.entrenamiento_id = e.id
                       AND m.nombre_usuario = p_usuario)
      )
    ORDER BY e.fecha_programada, e.id;
END$$

DELIMITER ;
