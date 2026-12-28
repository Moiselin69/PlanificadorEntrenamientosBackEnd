-- Instala todo desde cero en la base "planificador".
-- ATENCIÓN, SOLO PARA LA FASE DE PRUEBAS: si la base ya existe la BORRA ENTERA, con todos sus
-- datos y sin preguntar, y la vuelve a crear vacía. Antes de tener datos reales, quita el
-- DROP DATABASE: sin él, el script se detiene con un error si las tablas ya existen.
-- Para actualizar los procedimientos sin perder datos usa instalar_procedimientos.sql.
-- Ejecutar con el cliente mysql desde esta carpeta:
--   mysql -u root -p < instalar.sql
-- La cuenta planificador_app y su contraseña se conservan si ya existían.

SET NAMES utf8mb4;

DROP DATABASE IF EXISTS planificador;

SOURCE crear_esquema.sql
SOURCE instalar_procedimientos.sql
