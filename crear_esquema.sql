CREATE DATABASE IF NOT EXISTS planificador
    CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
USE planificador;
-- 1. Usuarios (tanto deportistas como entrenadores)
CREATE TABLE usuarios (
    nombre_usuario VARCHAR(32) NOT NULL,
    email_usuario VARCHAR(255) NOT NULL,
    nombre_real VARCHAR(100),
    primer_apellido VARCHAR(100),
    segundo_apellido VARCHAR(100),
    creado_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    hash_passwd VARCHAR(128) NOT NULL,
    salt CHAR(32) NOT NULL,
    es_admin BOOLEAN NOT NULL DEFAULT FALSE,  -- administrador de la aplicación
    intentos_fallidos INT NOT NULL DEFAULT 0,  -- logins fallidos en ultimo_fallo
    ultimo_fallo DATE NULL,

    CONSTRAINT pk_usuarios PRIMARY KEY (nombre_usuario),
    CONSTRAINT uq_usuarios_email UNIQUE (email_usuario)
) ENGINE=InnoDB;

-- 2. Grupos de entrenamiento
CREATE TABLE grupos (
    nombre_grupo VARCHAR(32) NOT NULL,
    descripcion VARCHAR(255),
    creado_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    creado_por VARCHAR(32) NULL,   -- NULL si el creador ya no está en el grupo

    CONSTRAINT pk_grupos PRIMARY KEY (nombre_grupo),
    CONSTRAINT fk_grupos_creador
        FOREIGN KEY (creado_por) REFERENCES usuarios(nombre_usuario)
        ON DELETE SET NULL
        ON UPDATE CASCADE
) ENGINE=InnoDB;

-- 3. Relación N:M entre grupos y usuarios con su rol dentro del grupo
CREATE TABLE grupo_miembros (
    nombre_grupo VARCHAR(32) NOT NULL,
    nombre_usuario VARCHAR(32) NOT NULL,
    rol VARCHAR(15) NOT NULL DEFAULT 'DEPORTISTA',
    fecha_alta TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_grupo_miembros PRIMARY KEY (nombre_grupo, nombre_usuario),
    CONSTRAINT fk_grupo_miembros_grupo
        FOREIGN KEY (nombre_grupo) REFERENCES grupos(nombre_grupo)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    CONSTRAINT fk_grupo_miembros_usuario
        FOREIGN KEY (nombre_usuario) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    CONSTRAINT chk_grupo_miembros_rol CHECK (rol IN ('ENTRENADOR', 'DEPORTISTA', 'ADMINISTRADOR'))
) ENGINE=InnoDB;

-- 4. Catálogo de disciplinas (debe ir ANTES de entrenamientos)
CREATE TABLE disciplinas (
    id INT AUTO_INCREMENT,
    nombre VARCHAR(50) NOT NULL,
    permite_distancia BOOLEAN NOT NULL DEFAULT TRUE,
    permite_repeticiones BOOLEAN NOT NULL DEFAULT FALSE,
    requiere_ejercicio BOOLEAN NOT NULL DEFAULT FALSE,
    permite_peso BOOLEAN NOT NULL DEFAULT FALSE,

    CONSTRAINT pk_disciplinas PRIMARY KEY (id),
    CONSTRAINT uq_disciplinas_nombre UNIQUE (nombre)
) ENGINE=InnoDB;

INSERT INTO disciplinas (nombre, permite_distancia, permite_repeticiones, requiere_ejercicio, permite_peso) VALUES
('piraguismo',    TRUE,  FALSE, FALSE, FALSE),
('carrera',       TRUE,  FALSE, FALSE, FALSE),
('natacion',      TRUE,  FALSE, FALSE, FALSE),
('bici_estatica', FALSE, FALSE, FALSE, FALSE),
('gimnasio',      FALSE, TRUE,  TRUE,  TRUE);

-- 5. Catálogo de ejercicios (usado en gimnasio)
CREATE TABLE ejercicios (
    id INT AUTO_INCREMENT,
    nombre VARCHAR(100) NOT NULL,

    CONSTRAINT pk_ejercicios PRIMARY KEY (id),
    CONSTRAINT uq_ejercicios_nombre UNIQUE (nombre)
) ENGINE=InnoDB;

-- 6. Cabecera del entrenamiento
CREATE TABLE entrenamientos (
    id INT AUTO_INCREMENT,
    creado_por VARCHAR(32) NULL,   -- NULL si su autor borró la cuenta y es historial de otros
    disciplina_id INT NOT NULL,
    fecha_programada DATE NULL,                  -- las plantillas no tienen fecha
    es_plantilla BOOLEAN NOT NULL DEFAULT FALSE,
    titulo VARCHAR(150),
    notas TEXT,
    creado_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_entrenamientos PRIMARY KEY (id),
    CONSTRAINT fk_entrenamientos_creador
        FOREIGN KEY (creado_por) REFERENCES usuarios(nombre_usuario)
        ON DELETE SET NULL
        ON UPDATE CASCADE,
    CONSTRAINT fk_entrenamientos_disciplina
        FOREIGN KEY (disciplina_id) REFERENCES disciplinas(id),
    CONSTRAINT chk_entrenamientos_fecha CHECK (
        (es_plantilla AND fecha_programada IS NULL) OR
        (NOT es_plantilla AND fecha_programada IS NOT NULL)
    ),
    CONSTRAINT chk_entrenamientos_titulo CHECK (NOT es_plantilla OR titulo IS NOT NULL),
    INDEX idx_entrenamientos_fecha (fecha_programada)
) ENGINE=InnoDB;

-- 7. Asignación N:M de entrenamientos a grupos
CREATE TABLE entrenamiento_grupos (
    entrenamiento_id INT NOT NULL,
    nombre_grupo VARCHAR(32) NOT NULL,

    CONSTRAINT pk_entrenamiento_grupos PRIMARY KEY (entrenamiento_id, nombre_grupo),
    CONSTRAINT fk_ent_grupos_entrenamiento
        FOREIGN KEY (entrenamiento_id) REFERENCES entrenamientos(id)
        ON DELETE CASCADE,
    CONSTRAINT fk_ent_grupos_grupo
        FOREIGN KEY (nombre_grupo) REFERENCES grupos(nombre_grupo)
        ON DELETE CASCADE
        ON UPDATE CASCADE
) ENGINE=InnoDB;

-- 8. Asignación N:M de entrenamientos a usuarios concretos
CREATE TABLE entrenamiento_usuarios (
    entrenamiento_id INT NOT NULL,
    nombre_usuario VARCHAR(32) NOT NULL,

    CONSTRAINT pk_entrenamiento_usuarios PRIMARY KEY (entrenamiento_id, nombre_usuario),
    CONSTRAINT fk_ent_usuarios_entrenamiento
        FOREIGN KEY (entrenamiento_id) REFERENCES entrenamientos(id)
        ON DELETE CASCADE,
    CONSTRAINT fk_ent_usuarios_usuario
        FOREIGN KEY (nombre_usuario) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE
        ON UPDATE CASCADE
) ENGINE=InnoDB;

-- 9. Bloques dentro de cada entrenamiento (PK compuesta)
CREATE TABLE bloques (
    entrenamiento_id INT NOT NULL,
    orden INT NOT NULL,
    nombre VARCHAR(100),
    vueltas INT NOT NULL DEFAULT 1,

    CONSTRAINT pk_bloques PRIMARY KEY (entrenamiento_id, orden),
    CONSTRAINT fk_bloques_entrenamiento
        FOREIGN KEY (entrenamiento_id) REFERENCES entrenamientos(id)
        ON DELETE CASCADE,
    CONSTRAINT chk_bloques_orden_positivo CHECK (orden > 0),
    CONSTRAINT chk_bloques_vueltas_positivas CHECK (vueltas > 0)
) ENGINE=InnoDB;

-- 10. Series dentro de cada bloque (PK compuesta + FK compuesta)
CREATE TABLE series (
    entrenamiento_id INT NOT NULL,
    bloque_orden INT NOT NULL,
    orden INT NOT NULL,
    ejercicio_id INT NULL,
    cantidad_series INT NOT NULL DEFAULT 1,
    tipo_trabajo VARCHAR(15) NOT NULL,
    valor_trabajo INT NOT NULL,          -- TIEMPO: segundos, DISTANCIA: metros
    peso_kg DECIMAL(6,2) NULL,
    tipo_descanso VARCHAR(15) NOT NULL DEFAULT 'NINGUNO',
    valor_descanso INT NULL,             -- TIEMPO: segundos, DISTANCIA: metros
    notas VARCHAR(255),

    CONSTRAINT pk_series PRIMARY KEY (entrenamiento_id, bloque_orden, orden),
    CONSTRAINT fk_series_bloque
        FOREIGN KEY (entrenamiento_id, bloque_orden) REFERENCES bloques(entrenamiento_id, orden)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    CONSTRAINT fk_series_ejercicio
        FOREIGN KEY (ejercicio_id) REFERENCES ejercicios(id),
    CONSTRAINT chk_series_orden_positivo CHECK (orden > 0),
    CONSTRAINT chk_series_cantidad_positiva CHECK (cantidad_series > 0),
    CONSTRAINT chk_series_tipo_trabajo CHECK (tipo_trabajo IN ('TIEMPO', 'DISTANCIA', 'REPETICIONES')),
    CONSTRAINT chk_series_valor_trabajo_positivo CHECK (valor_trabajo > 0),
    CONSTRAINT chk_series_peso_positivo CHECK (peso_kg > 0),
    CONSTRAINT chk_series_tipo_descanso CHECK (tipo_descanso IN ('TIEMPO', 'DISTANCIA', 'NINGUNO')),
    CONSTRAINT chk_series_coherencia_descanso CHECK (
        (tipo_descanso = 'NINGUNO' AND valor_descanso IS NULL) OR
        (tipo_descanso <> 'NINGUNO' AND valor_descanso IS NOT NULL AND valor_descanso > 0)
    )
) ENGINE=InnoDB;

-- 11. Entrenadores de usuarios
CREATE TABLE usuario_entrenadores (
    nombre_deportista VARCHAR(32) NOT NULL,
    nombre_entrenador VARCHAR(32) NOT NULL,
    fecha_permiso TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_usuario_entrenadores
        PRIMARY KEY (nombre_deportista, nombre_entrenador),
    CONSTRAINT fk_usu_ent_deportista
        FOREIGN KEY (nombre_deportista) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    CONSTRAINT fk_usu_ent_entrenador
        FOREIGN KEY (nombre_entrenador) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE
        ON UPDATE CASCADE
) ENGINE=InnoDB;

-- 12. Peticiones pendientes para entrar en un grupo
-- Las invitaciones son del grupo: siguen valiendo aunque quien invitó deje de administrarlo
CREATE TABLE peticiones_grupo (
    nombre_grupo VARCHAR(32) NOT NULL,
    nombre_usuario VARCHAR(32) NOT NULL,   -- quien entraría en el grupo
    tipo VARCHAR(10) NOT NULL,             -- SOLICITUD del usuario o INVITACION del grupo
    enviada_por VARCHAR(32) NULL,          -- solo informativo
    rol VARCHAR(15) NOT NULL DEFAULT 'DEPORTISTA',
    creada_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_peticiones_grupo PRIMARY KEY (nombre_grupo, nombre_usuario),
    CONSTRAINT fk_pet_grupo_grupo
        FOREIGN KEY (nombre_grupo) REFERENCES grupos(nombre_grupo)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_pet_grupo_usuario
        FOREIGN KEY (nombre_usuario) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_pet_grupo_emisor
        FOREIGN KEY (enviada_por) REFERENCES usuarios(nombre_usuario)
        ON DELETE SET NULL ON UPDATE CASCADE,
    CONSTRAINT chk_pet_grupo_tipo CHECK (tipo IN ('SOLICITUD', 'INVITACION')),
    CONSTRAINT chk_pet_grupo_rol CHECK (rol IN ('ENTRENADOR', 'DEPORTISTA', 'ADMINISTRADOR'))
) ENGINE=InnoDB;

-- 13. Peticiones pendientes de entrenador
CREATE TABLE peticiones_entrenador (
    nombre_deportista VARCHAR(32) NOT NULL,
    nombre_entrenador VARCHAR(32) NOT NULL,
    enviada_por VARCHAR(32) NOT NULL,      -- el deportista o el entrenador
    creada_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_peticiones_entrenador PRIMARY KEY (nombre_deportista, nombre_entrenador),
    CONSTRAINT fk_pet_ent_deportista
        FOREIGN KEY (nombre_deportista) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_pet_ent_entrenador
        FOREIGN KEY (nombre_entrenador) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE ON UPDATE CASCADE,
    CONSTRAINT fk_pet_ent_emisor
        FOREIGN KEY (enviada_por) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB;

-- 14. Lo que cada deportista hizo realmente (se registra una vez y no se modifica)
CREATE TABLE entrenamientos_realizados (
    entrenamiento_id INT NOT NULL,
    nombre_usuario VARCHAR(32) NOT NULL,
    completado BOOLEAN NOT NULL,
    fecha_realizacion DATE NULL,           -- NULL si no se completó
    distancia_km DECIMAL(6,3) NULL,        -- solo si la disciplina permite distancia
    esfuerzo TINYINT NULL,                 -- de 1 (muy suave) a 10 (máximo)
    comentario VARCHAR(500),
    registrado_en TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT pk_entrenamientos_realizados PRIMARY KEY (entrenamiento_id, nombre_usuario),
    CONSTRAINT fk_realizados_entrenamiento
        FOREIGN KEY (entrenamiento_id) REFERENCES entrenamientos(id)
        ON DELETE CASCADE,
    CONSTRAINT fk_realizados_usuario
        FOREIGN KEY (nombre_usuario) REFERENCES usuarios(nombre_usuario)
        ON DELETE CASCADE
        ON UPDATE CASCADE,
    CONSTRAINT chk_realizados_distancia CHECK (distancia_km > 0),
    CONSTRAINT chk_realizados_esfuerzo CHECK (esfuerzo BETWEEN 1 AND 10),
    CONSTRAINT chk_realizados_fecha CHECK (completado = (fecha_realizacion IS NOT NULL))
) ENGINE=InnoDB;
