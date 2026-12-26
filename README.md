# open-mdm

A fast, self-hosted master data management system. It collects records from
several source systems, finds the ones that describe the same thing, and keeps
one trusted golden record for each.

Status: early foundation. One domain (customer) works end to end. See the
[roadmap](ROADMAP.md) for what comes next and the [build plan](docs/plan.md) for
the reasons behind it.

## What works today

- Batch loading over HTTP; sending a record twice is harmless, late updates are ignored
- Normalizing of names, emails and phone numbers, including Vietnamese accents and +84 numbers
- Automatic merging on strong evidence, and a review queue for doubtful pairs
- Golden records built field by field, showing which source supplied each value
- Splitting a wrong merge; the decision is remembered
- Change history and accent-insensitive search

Not built yet: user accounts and roles, a change feed, CSV import. Until roles
exist, a single API token guards everything, so do not put open-mdm on a public
network.

## Run it

```sh
docker compose up --build
```

Open <http://localhost:8080>, then load two records of the same person:

```sh
curl -X POST http://localhost:8080/api/v1/domains/customer/records \
  -H 'Content-Type: application/json' -d '{"records":[
    {"source":"crm","source_id":"1","attributes":{"name":"Nguyễn Văn An","email":"an@example.com","phone":"090 123 4567"}},
    {"source":"web","source_id":"9","attributes":{"name":"Nguyen Van An","email":"AN@example.com","phone":"+84901234567"}}]}'
```

## Develop

You need Go 1.27, Node 24 with pnpm, and PostgreSQL 16 or newer.

```sh
docker compose up -d db
export DATABASE_URL=postgres://postgres:mdm@localhost:5432/mdm
go run ./cmd/open-mdm            # API on 127.0.0.1:8080
cd web && pnpm install && pnpm dev   # web app with live reload
```

To put the web app inside the binary, run `pnpm build` in `web` before `go build`.

Tests need a database they may empty:

```sh
docker compose exec db createdb -U postgres test
TEST_DATABASE_URL=postgres://postgres:mdm@localhost:5432/test go test ./...
```

Without `TEST_DATABASE_URL` the database tests are skipped.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL connection string |
| `MDM_ADDR` | `127.0.0.1:8080` | Listen address |
| `MDM_API_TOKEN` | empty | Bearer token for the API; empty means no authentication |
| `MDM_MODELS_DIR` | built in | Directory of domain definitions to use instead of `models/` |

## API

| Method and path | Purpose |
| --- | --- |
| `GET /api/v1/models` | Domain definitions |
| `POST /api/v1/domains/{domain}/records` | Load 1 to 1000 source records, all or nothing |
| `GET /api/v1/domains/{domain}/golden?q=&after=&limit=` | Search golden records |
| `GET /api/v1/golden/{id}` | One golden record with sources and history |
| `GET /api/v1/domains/{domain}/reviews` | Pairs waiting for a decision |
| `POST /api/v1/reviews/{id}` | `{"decision":"merge"}` or `{"decision":"reject"}` |
| `POST /api/v1/source-records/{id}/split` | Move a source record to its own golden record |

## Add a domain

Add a JSON file to `models/`, following `models/customer.json`. A pair merges
automatically only if its score reaches `auto_threshold` and the attributes
present on both records carry at least `auto_min_weight`. Weaker pairs above
the review limits go to the queue.
