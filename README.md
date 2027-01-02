# open-mdm

A fast, self-hosted master data management system. It collects records from
several source systems, finds the ones that describe the same thing, and keeps
one trusted golden record for each.

**English** · [Tiếng Việt](README.vi.md)

It comes with two domains, customer and supplier. Others need only a definition,
which you can write in the web app. The app speaks English and Vietnamese. See the [roadmap](ROADMAP.md) for what is
left and the [build plan](docs/plan.md) for the reasons behind it.

## What it does

- **Load:** HTTP in batches or large files, and CSV import in the web app. Sending a record twice is harmless. About 7,000 records a second for the first million on a small server ([measurements](docs/performance.md)).
- **Match:** automatic merging on strong evidence, a review queue that explains each doubtful pair, Vietnamese accents, +84 numbers and typing mistakes.
- **Trust:** golden records built field by field, showing which source supplied each value. Values that fail a check are reported, not used.
- **Correct:** fix a value, split a wrong merge, map codes to a standard list. Matching never undoes a person's decision.
- **Measure:** label a sample, see how often the rules are right, and get suggestions for better ones.
- **Publish:** fast lookups, an ordered change feed and signed webhooks.
- **Ask:** people connect their own Claude, ChatGPT or Gemini over the Model Context Protocol. The assistant sees what they may see, can help to connect other systems if allowed, and is off until an administrator turns it on.
- **Control:** sign-in through any OpenID Connect or OAuth 2.0 service, three roles, a key for each source system, an audit log, and export or erasure of personal data.

## Guides

The same guide is inside the web app, in English and Vietnamese, and open to
everyone without signing in.

- [What open-mdm does](docs/introduction.md): the idea, an example and the words used
- [How it works](docs/how-it-works.md): how records are compared, merged and turned into a golden record
- [Using the web app](docs/using.md): loading files, deciding on duplicates, correcting values, roles
- [AI assistants](docs/assistants.md): connecting Claude, ChatGPT and Gemini, security, troubleshooting
- [Setting up a domain](docs/configuring.md): attributes, match rules, reference data, measuring quality
- [Deployment](docs/deployment.md): settings, HTTPS, sign-in, backup, restore, upgrades, monitoring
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

## Languages

Texts of the web app are English in the code and Vietnamese in
[`web/src/vi.ts`](web/src/vi.ts); `pnpm check` fails if one is missing.
Texts from the server are translated in [`web/src/server.ts`](web/src/server.ts).
The guide is in `docs/` and `docs/vi/`, and `pnpm build` fails if the two do not
have the same pages and headings, or if a link leads nowhere.

## Licence

[Apache License 2.0](LICENSE).
