USE planificador;

DROP PROCEDURE IF EXISTS sp_registrar_entrenamiento_realizado;
DROP PROCEDURE IF EXISTS sp_ver_registros_entrenamiento;

DELIMITER $$

-- El deportista anota lo que hizo. Se registra una sola vez y no se modifica
CREATE PROCEDURE sp_registrar_entrenamiento_realizado(
    IN p_usuario           VARCHAR(32),  -- el usuario con sesión iniciada
    IN p_entrenamiento_id  INT,
    IN p_completado        BOOLEAN,      -- FALSE = no lo hizo (solo admite comentario)
    IN p_fecha_realizacion TEXT,         -- 'AAAA-MM-DD'; NULL = la programada
    IN p_distancia_km      DOUBLE,       -- opcional; solo si la disciplina permite distancia
    IN p_esfuerzo          INT,          -- opcional, de 1 a 10
    IN p_comentario        TEXT          -- opcional
)
BEGIN
    DECLARE v_programada DATE;
    DECLARE v_realizada  DATE;
    DECLARE v_permite_distancia BOOLEAN;
    DECLARE v_distancia_km DECIMAL(6,3);  -- hasta 999,999 km, con precisión de metros
    DECLARE v_codigo INT;
    DECLARE v_texto  TEXT;

    DECLARE EXIT HANDLER FOR 1062
    BEGIN
        ROLLBACK;
        SIGNAL SQLSTATE '45000'
            SET MESSAGE_TEXT = 'Ya has registrado este entrenamiento';
    END;

    DECLARE EXIT HANDLER FOR SQLEXCEPTION
    BEGIN
        GET DIAGNOSTICS CONDITION 1 v_codigo = MYSQL_ERRNO, v_texto = MESSAGE_TEXT;
        ROLLBACK;
        CALL sp_interno_lanzar_error(v_codigo, v_texto);
    END;

    IF p_completado IS NULL THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Indica si completaste el entrenamiento';
    END IF;

    SELECT MAX(e.fecha_programada), MAX(d.permite_distancia)
    INTO v_programada, v_permite_distancia
    FROM entrenamientos e
    JOIN disciplinas d ON d.id = e.disciplina_id
    WHERE e.id = p_entrenamiento_id
      AND (
          EXISTS (SELECT 1 FROM entrenamiento_usuarios eu
                  WHERE eu.entrenamiento_id = e.id
                    AND eu.nombre_usuario = p_usuario)
          OR EXISTS (SELECT 1 FROM entrenamiento_grupos eg
                     JOIN grupo_miembros m ON m.nombre_grupo = eg.nombre_grupo
                     WHERE eg.entrenamiento_id = e.id
                       AND m.nombre_usuario = p_usuario)
      );

    IF v_programada IS NULL THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'No tienes asignado ese entrenamiento';
    END IF;

    IF v_programada > CURDATE() THEN
        SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Todavía no puedes registrar un entrenamiento futuro';
    END IF;

    SET v_realizada = p_fecha_realizacion;

    IF p_completado THEN
        SET v_realizada = IFNULL(v_realizada, v_programada);

        IF v_realizada > CURDATE() THEN
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'La fecha de realización no puede ser futura';
        END IF;

        IF p_distancia_km IS NOT NULL AND NOT v_permite_distancia THEN
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'En esta disciplina no se registran kilómetros';
        END IF;

        SET v_distancia_km = p_distancia_km;

        IF v_distancia_km <= 0 THEN
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'Los kilómetros deben ser mayores que cero';
        END IF;

        IF p_esfuerzo NOT BETWEEN 1 AND 10 THEN
            SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'El esfuerzo va de 1 a 10';
        END IF;
    ELSEIF v_realizada IS NOT NULL OR p_distancia_km IS NOT NULL OR p_esfuerzo IS NOT NULL THEN
        SIGNAL SQLSTATE '45000'
            SET MESSAGE_TEXT = 'Si no lo completaste, solo puedes añadir un comentario';
    END IF;

    INSERT INTO entrenamientos_realizados (entrenamiento_id, nombre_usuario, completado,
        fecha_realizacion, distancia_km, esfuerzo, comentario)
    VALUES (p_entrenamiento_id, p_usuario, p_completado <> 0,
        v_realizada, v_distancia_km, p_esfuerzo, NULLIF(TRIM(p_comentario), ''));
END$$

-- Lo que han registrado los deportistas en un entrenamiento creado por p_usuario.
-- Deja de ver a quien ya no entrena ni comparte con él el grupo asignado.
CREATE PROCEDURE sp_ver_registros_entrenamiento(
    IN p_usuario          VARCHAR(32),  -- el usuario con sesión iniciada
    IN p_entrenamiento_id INT
)
BEGIN
    IF NOT EXISTS (SELECT 1 FROM entrenamientos
                   WHERE id = p_entrenamiento_id AND creado_por = p_usuario) THEN
        SIGNAL SQLSTATE '45000'
            SET MESSAGE_TEXT = 'El entrenamiento no existe o no es tuyo';
    END IF;

    SELECT r.nombre_usuario, r.completado, r.fecha_realizacion,
           r.distancia_km, r.esfuerzo, r.comentario, r.registrado_en
    FROM entrenamientos_realizados r
    WHERE r.entrenamiento_id = p_entrenamiento_id
      AND (
          r.nombre_usuario = p_usuario
          OR EXISTS (SELECT 1 FROM usuario_entrenadores ue
                     WHERE ue.nombre_deportista = r.nombre_usuario
                       AND ue.nombre_entrenador = p_usuario)
          OR EXISTS (SELECT 1 FROM entrenamiento_grupos eg
                     JOIN grupo_miembros dep ON dep.nombre_grupo = eg.nombre_grupo
                     JOIN grupo_miembros yo  ON yo.nombre_grupo = eg.nombre_grupo
                     WHERE eg.entrenamiento_id = r.entrenamiento_id
                       AND dep.nombre_usuario = r.nombre_usuario
                       AND yo.nombre_usuario = p_usuario
                       AND yo.rol IN ('ENTRENADOR', 'ADMINISTRADOR'))
      )
    ORDER BY r.nombre_usuario;
END$$

DELIMITER ;
