# Gator CLI

Gator is a small Go CLI program for managing RSS feeds and user follow relationships.
It stores data in Postgres and provides a simple CLI to register users, add feeds, follow/unfollow, and list resources.

---

## Requirements ✅

- Go (1.18+ recommended; project uses features compatible with Go 1.22)
- PostgreSQL

Check versions:

```bash
go version
psql --version
```

---

## Installing the gator CLI 🔧

You can install the CLI using:

```bash
# Installs the latest version of gator to your $GOBIN (or $GOPATH/bin) if GOPATH/GOBIN are set
go install github.com/rafaelcopat/gator@latest

# Or, from the repo directory (for development):
go build -o gator .
```

Ensure your $GOBIN or $GOPATH/bin is on your PATH so you can run `gator` from anywhere.

---

## Configuration (config file) 📁

The program expects a JSON configuration file at `~/.gatorconfig.json`.

Example config:

```json
{
  "db_url": "postgres://username:password@localhost:5432/gator?sslmode=disable",
  "current_user_name": ""
}
```

- `db_url`: connection string used by the program to connect to PostgreSQL (format for `pq` driver).
- `current_user_name`: optional - the name of the currently logged-in user.

Create the config file like this:

```bash
cat > ~/.gatorconfig.json <<'EOF'
{
  "db_url": "postgres://postgres@localhost:5432/gator?sslmode=disable",
  "current_user_name": ""
}
EOF
```

---

## Database setup 🗄️

Create your Postgres database and load schema files (sql/schema/* are in the repo). Example with `createdb` and `psql`:

```bash
createdb gator
psql -d gator -f sql/schema/001_users.sql
psql -d gator -f sql/schema/002_feeds.sql
psql -d gator -f sql/schema/003_feed_follows.sql
```

Alternatively run them all in one command:

```bash
cat sql/schema/*.sql | psql -d gator
```

If you use `sqlc` to regenerate database access code, run:

```bash
sqlc generate
```

Note: the repo already contains generated SQL code in `internal/database` so this is optional.

---

## CLI usage (commands) 🧭

Gator supports a number of commands. All commands are executed as: `gator <command> [args]`.

Here are some commands you can try:

- Register a user:

```bash
gator register alice
```

- Log in (set the current user in `~/.gatorconfig.json`):

```bash
gator login alice
```

- Add a feed (requires login)

```bash
gator addfeed "myblog" "https://example.com/rss.xml"
```

- Follow a feed (requires login):

```bash
gator follow https://example.com/rss.xml
```

- List feeds:

```bash
gator feeds
```

- List users:

```bash
gator users
```

- Show the current user's followed feeds (requires login):

```bash
gator following
```

- Unfollow a feed (requires login):

```bash
gator unfollow https://example.com/rss.xml
```

- Reset the database (truncates users & cascade):

```bash
gator reset
```

- Fetch/aggregate an RSS feed (example command in project):

```bash
gator agg
```

---

## Build & Run ⚙️

For development, you can run with the Go toolchain:

```bash
# From the repo root
go run . -- <command>   # The program reads os.Args and expects a command

# Or build the binary
go build -o gator .

# After building
./gator register alice
```

Production: install the CLI binary (see the `go install` instructions above) and run directly with `gator`.

> Note: Go binaries are statically compiled. After using `go build` or `go install`, you don't need Go installed to run the binary.

---

## Troubleshooting & tips 💡

- If the app fails to connect to Postgres, double check `~/.gatorconfig.json` `db_url` and ensure Postgres is running.
- To regenerate the SQL database layer if you update the SQL files, run `sqlc generate`.
- If you modify queries in `sql/queries/` and schema files, re-run `sqlc` and rebuild the binary.

---

## Final Notes

If you'd like me to push this repository to GitHub under the name `gator` (github.com/rafaelcopat/gator), give me permission to add a remote and push — otherwise you can push manually following these steps:

```bash
git remote add origin git@github.com:github-username/gator.git  # or https remote
git branch -M main
git push -u origin main
```

Thanks for using Gator — let me know if you want automatic migration, CI, or a Makefile to help with dev workflows.
