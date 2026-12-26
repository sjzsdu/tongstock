package storage

func init() {
	sqliteMigrations = append(sqliteMigrations, migration{
		version: 35,
		name:    "simulated_trading",
		sql: `
CREATE TABLE IF NOT EXISTS sim_account (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL DEFAULT '',
	initial_cash REAL NOT NULL DEFAULT 0,
	cash REAL NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'active',
	constraints_json TEXT NOT NULL DEFAULT '{}',
	cost_model_json TEXT NOT NULL DEFAULT '{}',
	created_at INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS sim_position (
	account_id TEXT NOT NULL,
	code TEXT NOT NULL,
	name TEXT NOT NULL DEFAULT '',
	quantity INTEGER NOT NULL DEFAULT 0,
	avg_cost REAL NOT NULL DEFAULT 0,
	accrued_fees REAL NOT NULL DEFAULT 0,
	buy_date INTEGER NOT NULL DEFAULT 0,
	last_price REAL NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (account_id, code),
	FOREIGN KEY (account_id) REFERENCES sim_account(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sim_position_account ON sim_position(account_id);
CREATE TABLE IF NOT EXISTS sim_order (
	id TEXT PRIMARY KEY,
	account_id TEXT NOT NULL,
	code TEXT NOT NULL,
	side TEXT NOT NULL,
	type TEXT NOT NULL,
	quantity INTEGER NOT NULL DEFAULT 0,
	limit_price REAL NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'pending',
	reject_reason TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (account_id) REFERENCES sim_account(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sim_order_account ON sim_order(account_id, created_at);
CREATE TABLE IF NOT EXISTS sim_fill (
	id TEXT PRIMARY KEY,
	order_id TEXT NOT NULL,
	account_id TEXT NOT NULL,
	code TEXT NOT NULL,
	side TEXT NOT NULL,
	quantity INTEGER NOT NULL DEFAULT 0,
	price REAL NOT NULL DEFAULT 0,
	fee REAL NOT NULL DEFAULT 0,
	executed_at INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (account_id) REFERENCES sim_account(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sim_fill_account ON sim_fill(account_id, executed_at);
CREATE TABLE IF NOT EXISTS sim_equity_point (
	account_id TEXT NOT NULL,
	date INTEGER NOT NULL,
	cash REAL NOT NULL DEFAULT 0,
	value REAL NOT NULL DEFAULT 0,
	total REAL NOT NULL DEFAULT 0,
	PRIMARY KEY (account_id, date),
	FOREIGN KEY (account_id) REFERENCES sim_account(id) ON DELETE CASCADE
);
`,
	})
}
