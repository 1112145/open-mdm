# Integration guide

## API keys

An administrator creates keys under Admin. Send one as `Authorization: Bearer
mdm_...`. A key with a source may only load records of that source. A key
without one may only read.

For people who want to ask questions in Claude, ChatGPT or Gemini, see
[AI assistants](assistants.md). Such an assistant can also
[do most of what this page describes](assistants.md#connect-another-system).

## Load records

| Need | Call |
| --- | --- |
| Up to 1,000 records, result at once | `POST /api/v1/domains/{domain}/records` |
| Large files, up to 200 MB | `POST /api/v1/domains/{domain}/loads`, then `GET /api/v1/jobs/{id}` |

```json
{"records": [{
  "source": "crm", "source_id": "c-17", "updated_at": "2026-12-01T08:00:00Z",
  "attributes": {"name": "Nguyễn Văn An", "email": "an@example.com"},
  "links": [{"type": "contact_of", "source": "erp", "source_id": "s-3"}]
}]}
```

- Each record replaces what the source sent before under the same `source_id`, so send all attributes every time.
- Sending the same record again changes nothing. An older `updated_at` is ignored.
- Leave `links` out to keep the stored links; send `[]` to remove them. The target may arrive later.
- `/records` accepts all records or none. `/loads` sets bad rows aside and loads the rest.

## Look up a golden record

```
GET /api/v1/domains/customer/lookup?source=crm&source_id=c-17
GET /api/v1/domains/customer/lookup?attribute=email&value=an@example.com
GET /api/v1/golden/{id}
```

Lookup by value works for the attributes marked "Find duplicates and look up by
it" in the model. The id of a record that was merged into another leads to the
one that remains.

## Follow changes

`GET /api/v1/changes?after=0&limit=1000` returns events in order. Store `next`
and pass it as `after` the next time. No event is ever added below a position
you have seen.

```json
{"items": [{"position": 41, "entity_type": "customer", "golden_id": "...", "version": 3,
  "kind": "updated", "at": "...", "attributes": {"name": "..."}}], "next": 41}
```

`attributes` are the values at the time you ask, not at the time of the event.
The kinds are:

| Kind | Meaning |
| --- | --- |
| `created` | A new golden record |
| `updated` | Its values changed |
| `merged` | It became part of the record in `merged_into` |
| `deleted` | It is gone, for example after an erasure; delete your copy |

## Webhooks

A webhook receives the same events as `{"items": [...]}`, at most 100 per
request. Answer with any 2xx status once you have stored them. Otherwise, and
on a redirect, the same events come again after 2, 4, 8 and more seconds, up to
an hour apart, and later events wait. You may therefore receive an event twice:
skip positions you have already handled.

Check the signature before you trust a request:

```python
import hashlib, hmac, time

def genuine(secret: str, header: str, body: bytes) -> bool:
    parts = dict(p.split("=", 1) for p in header.split(","))  # Mdm-Signature
    want = hmac.new(secret.encode(), parts["t"].encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(want, parts["v1"]) and abs(time.time() - int(parts["t"])) < 300
```

## All routes

The full list of API routes, with who may use each, is the `routes` table in
[`internal/api/api.go`](../internal/api/api.go).
