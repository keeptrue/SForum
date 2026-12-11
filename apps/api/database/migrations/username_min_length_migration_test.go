package migrations

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/keeptrue/sforum/apps/api/internal/testdb"
)

const usernameMinLengthMigration = "202612110001_unicode_username_min_length.sql"

func TestUsernameMinLengthMigrationPreservesOperatorChoices(t *testing.T) {
	body, err := fs.ReadFile(Files(), usernameMinLengthMigration)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(body), "-- +goose Down", 2)
	if len(parts) != 2 {
		t.Fatal("username minimum migration has no Down section")
	}

	config, err := pgx.ParseConfig(testdb.IsolatedURL(t))
	if err != nil {
		t.Fatal(err)
	}
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	ctx := context.Background()
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE web_options (name TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	rows := []struct{ name, value string }{
		{"identity.username.charset", "unicode_letters_numbers"},
		{"identity.username.min_length", "3"},
		{"identity.username.max_length", "20"},
		{"other.option", "keep"},
	}
	for _, row := range rows {
		if _, err := tx.Exec(ctx, `INSERT INTO web_options (name, value) VALUES ($1, $2)`, row.name, row.value); err != nil {
			t.Fatal(err)
		}
	}
	assertValue := func(name, want string) {
		t.Helper()
		var got string
		if err := tx.QueryRow(ctx, `SELECT value FROM web_options WHERE name = $1`, name).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s = %q, want %q", name, got, want)
		}
	}
	for round := 1; round <= 2; round++ {
		if err := execScript(ctx, tx, stripSQLLineComments(parts[0])); err != nil {
			t.Fatalf("up round %d: %v", round, err)
		}
		assertValue("identity.username.min_length", "2")
		assertValue("identity.username.max_length", "20")
		assertValue("other.option", "keep")
	}
	for round := 1; round <= 2; round++ {
		if err := execScript(ctx, tx, stripSQLLineComments(parts[1])); err != nil {
			t.Fatalf("down round %d: %v", round, err)
		}
		assertValue("identity.username.min_length", "3")
	}

	for _, test := range []struct {
		name    string
		charset string
		min     string
		want    string
	}{
		{"unicode custom minimum", "unicode_letters_numbers", "4", "4"},
		{"ASCII minimum", "ascii", "3", "3"},
		{"invalid charset", "invalid", "3", "3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := tx.Exec(ctx, `UPDATE web_options SET value = $1 WHERE name = 'identity.username.charset'`, test.charset); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, `UPDATE web_options SET value = $1 WHERE name = 'identity.username.min_length'`, test.min); err != nil {
				t.Fatal(err)
			}
			if err := execScript(ctx, tx, stripSQLLineComments(parts[0])); err != nil {
				t.Fatal(err)
			}
			assertValue("identity.username.min_length", test.want)
		})
	}
}

func TestUsernameMinLengthMigrationMissingOptionsAreNotInserted(t *testing.T) {
	body, err := fs.ReadFile(Files(), usernameMinLengthMigration)
	if err != nil {
		t.Fatal(err)
	}
	up := stripSQLLineComments(strings.SplitN(string(body), "-- +goose Down", 2)[0])
	config, err := pgx.ParseConfig(testdb.IsolatedURL(t))
	if err != nil {
		t.Fatal(err)
	}
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	ctx := context.Background()
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE web_options (name TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if err := execScript(ctx, tx, up); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM web_options`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("migration inserted %d missing options, want 0", count)
	}
}

func TestUsernameMinLengthMigrationReversibleShape(t *testing.T) {
	body, err := fs.ReadFile(Files(), usernameMinLengthMigration)
	if err != nil {
		t.Fatal(err)
	}
	for _, section := range strings.Split(string(body), "-- +goose Down") {
		if !strings.Contains(section, "-- +sforum OnlineSafe") {
			t.Fatal("migration must declare OnlineSafe")
		}
	}
	if strings.Contains(string(body), "CASCADE") || strings.Contains(string(body), "DROP TABLE") {
		t.Fatal("migration must not cascade or drop tables")
	}
}
