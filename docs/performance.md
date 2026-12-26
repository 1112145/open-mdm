# Performance

Measured on 26 December 2026 with version 0.1.0 on one virtual machine: 4 cores
of an Intel Xeon at 2.1 GHz, 15 GB of memory, PostgreSQL 16 on the same machine
with `shared_buffers = 4GB` and `max_wal_size = 8GB`.

The data is generated: Vietnamese names, 30% of the records repeat an earlier
customer, and some of the copies have typing mistakes or missing values.

## Loading and lookups

| | 1 million records | 10 million records |
| --- | --- | --- |
| Database size | 1.8 GB | 17 GB |
| Lookup by golden id, median and 99th percentile | 0.54 and 1.0 ms | 0.71 and 1.6 ms |
| Lookup by source id | 0.12 and 0.32 ms | 0.25 and 0.76 ms |
| Lookup by email | 0.19 and 0.42 ms | 0.32 and 0.85 ms |
| Text search for a name and an email | 6.7 and 15.9 ms | 58 and 147 ms |
| Text search for a common name | 8.0 and 57 ms | 77 ms and 2.0 s |

Times are taken at the store, one call at a time, without HTTP. Lookups meet the
goal of 10 ms with room to spare. Use them, not text search, from other systems.

Loading speed depends on whether the database fits in memory:

| Records already stored | Records loaded per second |
| --- | --- |
| Up to 100,000 | 10,591 |
| Up to 1 million, average | 7,136 |
| 1 to 6 million | 5,700 to 6,700 |
| 9 to 10 million, database larger than memory | 700 to 800 |

The figures beyond 1 million are rougher, because tests ran on the same machine
at the time and the loader was improved at 8 million.

**The goal of 10,000 records per second is reached only for small databases on
this machine, and loading slows sharply once the database outgrows memory.**
For 10 million records, our estimate is a database server with at least 32 GB.
That is not tested. Beyond memory, most of the time goes to reading the
`match_keys` index from disk. Within memory, program and database share the four
cores about equally, so a separate database server should help too. Turning off
the search for typing mistakes gives about a third more speed. The foundation
loaded about 530 records per second.

## Search for typing mistakes

`typo_blocking` also compares records that share only the initials of the name
and half of the email or phone. On 100,000 records:

| | Off | On |
| --- | --- | --- |
| True pairs merged or sent to a person | 95.8% | 98.4% |
| Pairs compared | 34,807 | 297,739 |
| Loading | 13,035 records/s | 9,539 records/s |

## Match quality on generated data

At 1 million records, 99.998% of the merged pairs were right, 75.6% of the true
pairs merged by themselves, and 80,875 pairs waited for a person. At 10
million, 99.95% of the merged pairs were right, probably because more people
then look alike by chance. Generated mistakes are simpler than real ones. Only a
labelled sample of your own data, on the Quality page, tells how the rules do
for you.

## Repeat it

The tool refuses a database that already holds records.

```sh
createdb bench
DATABASE_URL=postgres://localhost/bench go run ./cmd/mdm-bench -records 1000000
```
