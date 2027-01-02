# Deployment guide

open-mdm is one program and one PostgreSQL database. It keeps no files, so the
database is the only thing to back up, and you may run several copies of the
program against the same database.

## What you need

- PostgreSQL 16 or newer, with a database that open-mdm owns
- A reverse proxy that provides HTTPS, such as Caddy, nginx or a cloud load balancer
- A sign-in service that supports OpenID Connect or OAuth 2.0

Each release publishes an image at `ghcr.io/1112145/open-mdm`, tagged with its
version. If the registry refuses the download, run `docker login ghcr.io` with a
token that may read packages, or build the image yourself with `docker build`.

```sh
docker run -d --name open-mdm --restart unless-stopped \
  -p 127.0.0.1:8080:8080 -p 127.0.0.1:9090:9090 \
  --env-file /etc/open-mdm.env ghcr.io/1112145/open-mdm:v0.4.0
```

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

## HTTPS

Put the proxy in front and keep port 8080 unreachable from outside. The proxy
must pass the original `Host` header: open-mdm compares it with the page that
sent a request and refuses changes sent by other sites. With Caddy this is all:

```
mdm.example.com {
    reverse_proxy 127.0.0.1:8080
}
```

nginx also needs `proxy_set_header Host $host;` and `client_max_body_size 200m;`
for large imports.

People can use open-mdm from Claude, ChatGPT or Gemini only if it has a public
address. What else this needs is under
[What the server needs](assistants.md#what-the-server-needs).

## Sign-in

Register open-mdm with your provider as a web application with this redirect
address: `https://mdm.example.com/auth/callback`. Then set:

```sh
MDM_PUBLIC_URL=https://mdm.example.com
MDM_OAUTH_CLIENT_ID=...
MDM_OAUTH_CLIENT_SECRET=...
MDM_ADMIN_EMAILS=lan@example.com
```

Everyone who signs in for the first time has no access until an administrator
gives them a role, unless `MDM_DEFAULT_ROLE` is `viewer` or `steward`. People
in `MDM_ADMIN_EMAILS` become administrators at each sign-in, which is also the
way back in if nobody is left. Only list addresses if the provider makes sure
that people own the address they claim.

**OpenID Connect** needs only the issuer. The rest is discovered, so any
provider that follows the standard works without code changes.

| Provider | `MDM_OIDC_ISSUER` | Where to register the app |
| --- | --- | --- |
| Keycloak | `https://sso.example.com/realms/<realm>` | Clients, Create client: OpenID Connect, client authentication on, standard flow only |
| Microsoft Entra ID | `https://login.microsoftonline.com/<tenant id>/v2.0` | App registrations, platform "Web", accounts of this organization only |
| Google | `https://accounts.google.com` | Google Auth Platform, Clients: "Web application" |
| Another one | The address in front of `/.well-known/openid-configuration` | |

- **Keycloak:** mark addresses as verified. An administrator's address that is not verified gives no rights.
- **Microsoft Entra ID:** use the id of your tenant. `common` and `organizations` do not work. If accounts have no email address, set `MDM_OAUTH_EMAIL_FIELD=preferred_username` to use the sign-in name instead.
- **Google:** anyone with a Google account can sign in, so keep `MDM_DEFAULT_ROLE` empty or limit the app to your organization in Google's settings.

What was tested on 29 December 2026:

| Provider | Tested |
| --- | --- |
| Keycloak 26.8 | Everything, with a browser over HTTPS behind Caddy: sign-in, administrators by address, an unverified address, people without a role, a role change, sign-out, and a request sent by another site |
| Microsoft Entra ID, Google | Reading the provider's settings and sending people to its sign-in page. Not yet a full sign-in with a real account |

**Plain OAuth 2.0**, for a provider without OpenID Connect, needs three
addresses. This example is GitHub:

```sh
MDM_OAUTH_AUTH_URL=https://github.com/login/oauth/authorize
MDM_OAUTH_TOKEN_URL=https://github.com/login/oauth/access_token
MDM_OAUTH_USERINFO_URL=https://api.github.com/user
MDM_OAUTH_SCOPES=read:user
```

The user information must be a JSON object. open-mdm reads the user's id from
`sub` or `id`, the address from `email` and the name from `name` or `login`.
If your provider uses other fields, set `MDM_OAUTH_SUBJECT_FIELD`,
`MDM_OAUTH_EMAIL_FIELD` and `MDM_OAUTH_NAME_FIELD`. The id must never change
or be given to someone else.

Signing out ends the session in open-mdm, not at the provider. On a shared
computer, sign out there too, or the next person can sign in without a password.
To change to another person, choose **Sign in with another account**: it asks the
provider to show its sign-in page again (`prompt=login` of OpenID Connect). A
provider without OpenID Connect may ignore that.

If the provider has a certificate from a private authority, point
`SSL_CERT_FILE` at a file with that authority's certificate. The file replaces
the built-in list, so add the public authorities to it if you send webhooks to
public addresses.

A role change applies to the person's next request. Someone removed from the
provider keeps an open session until it ends (`MDM_SESSION_LIFE`, 12 hours by
default); set their role to "No access" to stop them at once.

## Secrets

Two secrets exist: the client secret and the database password in
`DATABASE_URL`. Keep them in a file that only the service can read, or in your
platform's secret store, never in the repository or an image. API keys and
sessions are stored only as hashes. Webhook signing secrets are stored as they
are, because they are needed to sign, so treat backups as secret.

## PostgreSQL

Defaults are fine for a trial. For millions of records set at least:

```
shared_buffers = 25% of memory
max_wal_size = 8GB
```

Use a direct connection or a pooler in session mode.

## Backup

```sh
pg_dump -Fc -f mdm-$(date +%F).dump "$DATABASE_URL"
```

Run it daily and copy the file to another place. It can run while open-mdm is
in use. If losing a day of work is too much, add continuous archiving, or use a
hosted PostgreSQL with point-in-time recovery.

## Restore

1. Stop open-mdm.
2. Create an empty database and fill it:

   ```sh
   createdb mdm_restored
   pg_restore --exit-on-error -j 4 -d mdm_restored mdm-2026-12-26.dump
   ```

3. Point `DATABASE_URL` at it, start open-mdm and check that `/readyz` answers `ok`.
4. Look up a few records you know, and check the newest entries under Admin, Audit log.
5. Repeat every erasure made after the backup. The backup brings those people back.
6. Tell systems that read the change feed to start again from position 0. New
   events reuse positions that were handed out after the backup, so a reader
   that continues from its old position would miss them.

This was carried out on 26 December 2026 with version 0.1.0: a dump of a
database with 506 source records, corrections, links, labels and keys was
restored into an empty database, every table was compared by content and was
identical, and the restored copy answered lookups and accepted a new record.
Practise it with your own data before you rely on it, and once a quarter after.

## Upgrade

1. Read the release notes and make a backup.
2. Stop every copy of open-mdm.
3. Start the new version. It updates the database by itself before it answers.

There is no way back except restoring the backup. Background jobs continue
where they stopped.

## Health and monitoring

| Address | Meaning |
| --- | --- |
| `:8080/healthz` | The process runs |
| `:8080/readyz` | The database answers too |
| `:9090/metrics` | Numbers for Prometheus, without personal data |

Port 9090 has no sign-in. Open it to your monitoring only. Outside the image it
listens on `127.0.0.1:9090`; change that with `MDM_METRICS_ADDR`.

Suggested alerts:

```yaml
groups:
  - name: open-mdm
    rules:
      - alert: OpenMdmDown
        expr: up{job="open-mdm"} == 0
        for: 2m
      - alert: OpenMdmErrors
        expr: sum(rate(mdm_http_request_seconds_count{status=~"5.."}[5m])) > 0.1
        for: 5m
      - alert: OpenMdmSlowLookups
        expr: histogram_quantile(0.99, sum by (le) (rate(mdm_http_request_seconds_bucket{route=~".*(lookup|golden/.id.)"}[5m]))) > 0.05
        for: 10m
      - alert: OpenMdmJobFailed
        expr: mdm_jobs_failed_last_day > 0
      - alert: OpenMdmJobStuck
        expr: mdm_jobs_open > 0 and rate(mdm_records_loaded_total[15m]) == 0
        for: 15m
      - alert: OpenMdmWebhookBehind
        expr: mdm_webhook_backlog > 10000
        for: 15m
      - alert: OpenMdmReviewsPileUp
        expr: mdm_reviews_pending > 5000
        for: 1d
```

`mdm_records_loaded_total` counts per process. With several copies, sum it.

## Personal data

- Under a record, an administrator can export everything held about it, or erase it with its sources and history. The audit log keeps that this happened, but no values.
- Tell the source systems too. A source that still holds the person sends them again at the next load.
- Refused rows of an import are deleted after 7 days.
- AI assistants are off at first. Once an administrator turns them on, what an assistant reads goes to the company behind it. See [Security and privacy](assistants.md#security-and-privacy).
- Backups keep erased people until they expire. Choose how long you keep them accordingly.
