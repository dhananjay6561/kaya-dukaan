DO $$
DECLARE
    app text := '__APP__';
    sys text := '__SYSTEM__';
    t text;
    col text;
    seq text;
    shop text := $q$NULLIF(current_setting('app.shop_id', true), '')::bigint$q$;
    want text;
    pol text;
BEGIN
    IF NOT has_schema_privilege(app, current_schema(), 'USAGE') OR NOT has_schema_privilege(sys, current_schema(), 'USAGE') THEN
        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I, %I', current_schema(), app, sys);
    END IF;

    EXECUTE format('GRANT SELECT ON shops TO %I', app);
    EXECUTE format('REVOKE INSERT, UPDATE, DELETE ON shops FROM %I', app);
    EXECUTE format('GRANT UPDATE (name, owner_name, lang, onboarded, paused, paid_until, plan, admin_paused, due_warned_at, summary_on) ON shops TO %I', app);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON shops TO %I', sys);
    EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I', pg_get_serial_sequence('shops', 'id'), sys);

    FOR t, col IN
        SELECT 'shops', 'id'
        UNION ALL
        (SELECT c.table_name, 'shop_id' FROM information_schema.columns c
         JOIN information_schema.tables tb ON tb.table_schema = c.table_schema AND tb.table_name = c.table_name
         WHERE c.table_schema = current_schema() AND c.column_name = 'shop_id' AND tb.table_type = 'BASE TABLE' AND c.table_name <> 'admin_audit'
         ORDER BY 1)
    LOOP
        IF t = 'shop_members' THEN
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO %I', t, sys);
            EXECUTE format('GRANT SELECT ON %I TO %I', t, app);
            EXECUTE format('REVOKE INSERT, UPDATE, DELETE ON %I FROM %I', t, app);
            EXECUTE format('GRANT UPDATE (removed_at, email) ON %I TO %I', t, app);
        ELSIF t <> 'shops' THEN
            EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %I TO %I, %I', t, app, sys);
        END IF;
        IF t <> 'shops' THEN
            FOR seq IN
                SELECT d.objid::regclass::text FROM pg_depend d JOIN pg_class s ON s.oid = d.objid AND s.relkind = 'S'
                WHERE d.refobjid = quote_ident(t)::regclass AND d.deptype IN ('a', 'i')
            LOOP
                EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I, %I', seq, app, sys);
            END LOOP;
        END IF;

        IF NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = quote_ident(t)::regclass AND relrowsecurity AND relforcerowsecurity) THEN
            EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY', t);
        END IF;

        FOR pol IN
            SELECT policyname FROM pg_policies WHERE schemaname = current_schema() AND tablename = t
                AND permissive = 'PERMISSIVE' AND policyname NOT IN ('shop_isolation', 'system_access')
        LOOP
            EXECUTE format('DROP POLICY %I ON %I', pol, t);
        END LOOP;

        want := format($q$(%I = (NULLIF(current_setting('app.shop_id'::text, true), ''::text))::bigint)$q$, col);
        IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = t AND policyname = 'shop_isolation'
                AND roles = ARRAY[app]::name[] AND cmd = 'ALL' AND permissive = 'PERMISSIVE' AND qual = want AND with_check = want) THEN
            EXECUTE format('DROP POLICY IF EXISTS shop_isolation ON %I', t);
            EXECUTE format('CREATE POLICY shop_isolation ON %I TO %I USING (%I = %s) WITH CHECK (%I = %s)', t, app, col, shop, col, shop);
        END IF;
        IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = t AND policyname = 'system_access'
                AND roles = ARRAY[sys]::name[] AND cmd = 'ALL' AND permissive = 'PERMISSIVE' AND qual = 'true' AND with_check = 'true') THEN
            EXECUTE format('DROP POLICY IF EXISTS system_access ON %I', t);
            EXECUTE format('CREATE POLICY system_access ON %I TO %I USING (true) WITH CHECK (true)', t, sys);
        END IF;
    END LOOP;

    EXECUTE format('REVOKE ALL ON admin_audit FROM %I', app);
    EXECUTE format('REVOKE UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER ON admin_audit FROM %I', sys);
    EXECUTE format('GRANT SELECT, INSERT ON admin_audit TO %I', sys);
    EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I', pg_get_serial_sequence('admin_audit', 'id'), sys);
    IF NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = 'admin_audit'::regclass AND relrowsecurity AND relforcerowsecurity) THEN
        ALTER TABLE admin_audit ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
    END IF;
    FOR pol IN
        SELECT policyname FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'admin_audit'
            AND permissive = 'PERMISSIVE' AND policyname <> 'admin_audit_system'
    LOOP
        EXECUTE format('DROP POLICY %I ON admin_audit', pol);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'admin_audit' AND policyname = 'admin_audit_system'
            AND roles = ARRAY[sys]::name[] AND cmd = 'ALL' AND permissive = 'PERMISSIVE' AND qual = 'true' AND with_check = 'true') THEN
        DROP POLICY IF EXISTS admin_audit_system ON admin_audit;
        EXECUTE format('CREATE POLICY admin_audit_system ON admin_audit TO %I USING (true) WITH CHECK (true)', sys);
    END IF;

    EXECUTE format('REVOKE ALL ON contact_state FROM %I', app);
    EXECUTE format('REVOKE TRUNCATE, REFERENCES, TRIGGER ON contact_state FROM %I', sys);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON contact_state TO %I', sys);
    IF NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = 'contact_state'::regclass AND relrowsecurity AND relforcerowsecurity) THEN
        ALTER TABLE contact_state ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
    END IF;
    FOR pol IN
        SELECT policyname FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'contact_state'
            AND permissive = 'PERMISSIVE' AND policyname <> 'contact_state_system'
    LOOP
        EXECUTE format('DROP POLICY %I ON contact_state', pol);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'contact_state' AND policyname = 'contact_state_system'
            AND roles = ARRAY[sys]::name[] AND cmd = 'ALL' AND permissive = 'PERMISSIVE' AND qual = 'true' AND with_check = 'true') THEN
        DROP POLICY IF EXISTS contact_state_system ON contact_state;
        EXECUTE format('CREATE POLICY contact_state_system ON contact_state TO %I USING (true) WITH CHECK (true)', sys);
    END IF;

    EXECUTE format('REVOKE ALL ON email_codes FROM %I', app);
    EXECUTE format('REVOKE TRUNCATE, REFERENCES, TRIGGER ON email_codes FROM %I', sys);
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON email_codes TO %I', sys);
    EXECUTE format('GRANT USAGE ON SEQUENCE %s TO %I', pg_get_serial_sequence('email_codes', 'id'), sys);
    IF NOT EXISTS (SELECT 1 FROM pg_class WHERE oid = 'email_codes'::regclass AND relrowsecurity AND relforcerowsecurity) THEN
        ALTER TABLE email_codes ENABLE ROW LEVEL SECURITY, FORCE ROW LEVEL SECURITY;
    END IF;
    FOR pol IN
        SELECT policyname FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'email_codes'
            AND permissive = 'PERMISSIVE' AND policyname <> 'email_codes_system'
    LOOP
        EXECUTE format('DROP POLICY %I ON email_codes', pol);
    END LOOP;
    IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE schemaname = current_schema() AND tablename = 'email_codes' AND policyname = 'email_codes_system'
            AND roles = ARRAY[sys]::name[] AND cmd = 'ALL' AND permissive = 'PERMISSIVE' AND qual = 'true' AND with_check = 'true') THEN
        DROP POLICY IF EXISTS email_codes_system ON email_codes;
        EXECUTE format('CREATE POLICY email_codes_system ON email_codes TO %I USING (true) WITH CHECK (true)', sys);
    END IF;
END $$;
