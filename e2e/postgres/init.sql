-- Bases del stack e2e. Corre una sola vez, cuando e2e-postgres arranca
-- vacío (no tiene volumen: cada "up" empieza de cero). Las tablas las crean
-- los servicios: auth con e2e-auth-migrate, notifications y rxresume solos
-- al arrancar.
CREATE DATABASE auth;
CREATE DATABASE notifications;
CREATE DATABASE rxresume;
