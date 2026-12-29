# open-mdm

A fast, self-hosted master data management system. It collects records from
several source systems, finds the ones that describe the same thing, and keeps
one trusted golden record for each.

It comes with two domains, customer and supplier. Others need only a definition,
which you can write in the web app. See the [roadmap](ROADMAP.md) for what is
left and the [build plan](docs/plan.md) for the reasons behind it.

## What it does

- **Load:** HTTP in batches or large files, and CSV import in the web app. Sending a record twice is harmless. About 7,000 records a second for the first million on a small server ([measurements](docs/performance.md)).
- **Match:** automatic merging on strong evidence, a review queue that explains each doubtful pair, Vietnamese accents, +84 numbers and typing mistakes.
- **Trust:** golden records built field by field, showing which source supplied each value. Values that fail a check are reported, not used.
- **Correct:** fix a value, split a wrong merge, map codes to a standard list. Matching never undoes a person's decision.
- **Measure:** label a sample, see how often the rules are right, and get suggestions for better ones.
- **Publish:** fast lookups, an ordered change feed and signed webhooks.
- **Control:** sign-in through any OpenID Connect or OAuth 2.0 service, three roles, a key for each source system, an audit log, and export or erasure of personal data.

## Guides

- [Deployment](docs/deployment.md): HTTPS, sign-in, backup, restore, upgrades, monitoring
- [Integration](docs/integration.md): loading, lookups, change feed, webhooks
- [Performance](docs/performance.md): what was measured, and how to repeat it

## Run it

```sh
docker compose up --build
```

This is for trying it out: sign-in is off, so the ports are open to your own
machine only. Open <http://localhost:8080>, then load two records of the same person:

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
export MDM_INSECURE_NO_AUTH=true
go run ./cmd/open-mdm            # API on 127.0.0.1:8080
cd web && pnpm install && pnpm dev   # web app with live reload
```

To put the web app inside the binary, run `pnpm build` in `web` before `go build`.

Each test creates a database of its own on this server and drops it at the end:

```sh
TEST_DATABASE_URL=postgres://postgres:mdm@localhost:5432/postgres go test ./...
```

Without `TEST_DATABASE_URL` the database tests are skipped.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | required | PostgreSQL connection string |
| `MDM_ADDR` | `127.0.0.1:8080` | Listen address |
| `MDM_METRICS_ADDR` | `127.0.0.1:9090` | Address of the Prometheus metrics |
| `MDM_MODELS_DIR` | built in | Directory of domain definitions to start with instead of `models/` |
| `MDM_PUBLIC_URL` | required for sign-in | Address people use, such as `https://mdm.example.com` |
| `MDM_OIDC_ISSUER` | | Issuer of an OpenID Connect provider |
| `MDM_OAUTH_AUTH_URL`, `_TOKEN_URL`, `_USERINFO_URL` | | Addresses of a plain OAuth 2.0 provider, instead of the issuer |
| `MDM_OAUTH_CLIENT_ID`, `_CLIENT_SECRET` | | What the provider gave you for open-mdm |
| `MDM_OAUTH_SCOPES` | `openid email profile` with an issuer | Scopes to ask for, separated by spaces |
| `MDM_OAUTH_SUBJECT_FIELD`, `_EMAIL_FIELD`, `_NAME_FIELD` | usual names | Fields of the user information, for plain OAuth 2.0 |
| `MDM_ADMIN_EMAILS` | | Administrators, separated by commas |
| `MDM_DEFAULT_ROLE` | none | Role of new people: `viewer`, `steward` or empty |
| `MDM_SESSION_LIFE` | `12h` | How long a sign-in lasts |
| `MDM_INSECURE_NO_AUTH` | `false` | `true` lets everyone in as administrator; for local use only |

## Roles

| Role | May |
| --- | --- |
| Viewer | Read records, possible duplicates, quality and reference data |
| Steward | Also load data, decide on duplicates, split, correct, label and edit code lists |
| Administrator | Also delete, export, erase, change models and rules, and manage people, keys and webhooks |

The full list of API routes, with who may use each, is the `routes` table in
[`internal/api/api.go`](internal/api/api.go).

## Add a domain

Use "Create another domain" on the Model page. To ship a domain with the
program, add a JSON file to `models/`, following `models/customer.json`. Files
are read once, when the domain does not exist yet; after that the version in
the database counts, and changes are made on the Model page.

A pair merges automatically only if its score reaches the merge limit and the
values present on both records carry enough weight. Weaker pairs above the
review limits go to a person.

## Licence

[Apache License 2.0](LICENSE).
