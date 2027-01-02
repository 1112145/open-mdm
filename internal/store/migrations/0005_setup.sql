-- Assistants may also load records and set up integrations, if an administrator
-- and then the person allow it. Connections made before do not get this.
ALTER TABLE assistant_settings ADD COLUMN setup boolean NOT NULL DEFAULT false;
ALTER TABLE connections ADD COLUMN setup boolean NOT NULL DEFAULT false;
