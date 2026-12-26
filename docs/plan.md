# Build plan

open-mdm collects records from many systems, matches the ones that describe the
same thing, and publishes one trusted golden record for each. Customers and
suppliers are included. Other domains follow as configuration.

## Choices

| Layer | Choice | Reason |
| --- | --- | --- |
| Backend | Go, standard library HTTP server | Close to Rust in our matching test, and several times faster to build |
| Database | PostgreSQL | Transactions, JSON attributes and fuzzy text search in one place |
| Frontend | Vue 3, TypeScript, Vite | Built into the same binary as the API |
| Change feed | PostgreSQL outbox | No message broker to run on day one |

Measured on a 4-core Linux machine with a small test program:

| | Go 1.27 | Rust 1.100 |
| --- | --- | --- |
| Name comparisons per second, one core | 1.2 million | 1.2 to 1.5 million |
| First build | 13 s | 59 s |
| Rebuild after a one-line change | 0.6 s | 4.6 s |

## How a record flows

1. Save the source record under its source and source id. It is never lost in a merge.
2. Normalize the values used for matching.
3. Find candidates that share an email or phone, or parts of them when there is a typing mistake.
4. Score each pair. Strong evidence merges, doubtful pairs wait for a steward, the rest stay apart.
5. Build the golden record field by field, by source priority or by most recent value.
6. Write a history entry if anything changed.

Two rules protect the data. A steward's decision always beats the matcher, and
a merge never deletes a source record, so it can be split again.

## Phases

The software for all phases is built. What is left needs real data and decisions;
see the roadmap. The work items for each phase are in the [roadmap](../ROADMAP.md).

| Phase | Delivers | Done when |
| --- | --- | --- |
| 0. Foundation (this repository) | Load, match, review, merge, split, search, web app, CI | Tests pass and the app runs from one command |
| 1. Safe to use with real data | Single sign-on, roles, audit of who decided what, CSV import, backup guide | A steward can work a real customer file without help |
| 2. Fast at volume | Set-based bulk loading, background matching, change feed, load tests | 10,000 records per second loaded; lookups under 10 ms at the 99th percentile with 10 million records |
| 3. Better matching | Statistical scoring in the style of Splink, tuning from steward decisions, match quality report | Precision and recall measured on a labelled sample of your data |
| 4. More domains | Supplier, product and reference data, links between records, model editor | A second domain goes live without code changes |

## Speed today

About 7,100 records per second on average for the first million, up from 530 in
the foundation, on the same 4-core machine that also runs PostgreSQL. Lookups
by id or email take under 2 ms at the 99th percentile with 10 million records. The goal of
10,000 per second is met only for small databases on this machine, and loading slows sharply once the database outgrows memory. See
[performance](performance.md).

## CI

Backend and web jobs run side by side, with cached dependencies. The container
image builds only on `main`, after both pass. The target is under 3 minutes for
a pull request. A version tag publishes the image. The first run, with empty caches, took 1 minute 52 seconds for
the slower of the two jobs.

## Risks

- **Wrong merges.** Automatic merging needs a high score and enough shared attributes. Weak evidence goes to review.
- **Common Vietnamese names.** A name alone never merges or queues a pair.
- **Two writers, one person.** Small writes that share a match key wait for each other, so that two halves of a duplicate cannot slip past matching; others run side by side. Large loads and deletions take turns within a domain.
- **Personal data.** Access needs sign-in and a role, and records can be exported and erased. Backups still hold erased people until they expire.
