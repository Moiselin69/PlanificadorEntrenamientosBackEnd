-- Solo para bases creadas cuando se guardaba la duración de lo realizado.
-- Cambia la duración por los kilómetros. BORRA las duraciones guardadas: haz antes una copia.
-- Ejecutar una vez, con la API parada, y después instalar_procedimientos.sql:
--   mysql -u root -p < migracion_distancia_km.sql
--   mysql -u root -p < instalar_procedimientos.sql
-- Si ya se ejecutó se detiene con un error, sin cambiar nada.

USE planificador;

ALTER TABLE entrenamientos_realizados
    DROP CHECK chk_realizados_duracion,
    DROP COLUMN duracion_segundos,
    ADD COLUMN distancia_km DECIMAL(6,3) NULL AFTER fecha_realizacion,
    ADD CONSTRAINT chk_realizados_distancia CHECK (distancia_km > 0);
