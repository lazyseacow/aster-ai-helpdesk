BEGIN;

-- PostgreSQL superusers (the default aster DB owner in the bundled Compose
-- stack) bypass RLS even with FORCE ROW LEVEL SECURITY. Application queries
-- therefore run after SET ROLE aster_app; migrations/bootstrap retain the owner
-- connection. The role is NOLOGIN and only receives DML/schema usage rights.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'aster_app') THEN
        CREATE ROLE aster_app NOLOGIN;
    END IF;
END
$$;

GRANT USAGE ON SCHEMA public TO aster_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO aster_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO aster_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO aster_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO aster_app;

COMMIT;
