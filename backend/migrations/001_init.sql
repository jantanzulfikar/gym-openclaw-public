CREATE TABLE IF NOT EXISTS members (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	phone TEXT NOT NULL UNIQUE,
	email TEXT NOT NULL DEFAULT '',
	camp TEXT NOT NULL DEFAULT '',
	program TEXT NOT NULL,
	belt TEXT NOT NULL DEFAULT '',
	password_hash TEXT NOT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS checkins (
	id TEXT PRIMARY KEY,
	member_id TEXT NOT NULL REFERENCES members(id) ON DELETE CASCADE,
	program TEXT NOT NULL,
	checkin_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS memberships (
	member_id TEXT PRIMARY KEY REFERENCES members(id) ON DELETE CASCADE,
	membership_type TEXT NOT NULL DEFAULT 'Monthly',
	start_date DATE,
	end_date DATE,
	status TEXT NOT NULL DEFAULT 'active',
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_checkins_checkin_at ON checkins(checkin_at DESC);
CREATE INDEX IF NOT EXISTS idx_checkins_member_id ON checkins(member_id);
CREATE INDEX IF NOT EXISTS idx_memberships_end_date ON memberships(end_date);

ALTER TABLE members ADD COLUMN IF NOT EXISTS email TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN IF NOT EXISTS camp TEXT NOT NULL DEFAULT '';
ALTER TABLE members ADD COLUMN IF NOT EXISTS belt TEXT NOT NULL DEFAULT '';
