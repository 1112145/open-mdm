# Performance

Measured on 26 December 2026 with version 0.1.0 on one virtual machine: 4 cores
of an Intel Xeon at 2.1 GHz, 15 GB of memory, PostgreSQL 16 on the same machine
with `shared_buffers = 4GB` and `max_wal_size = 8GB`.

The data is generated: Vietnamese names, 30% of the records repeat an earlier
customer, and some of the copies have typing mistakes or missing values.

## Loading and lookups

| | 1 million records |
| --- | --- |
| Loading, average | 7,136 records/s |
| Loading, first and last 100,000 | 10,591 and 5,457 records/s |
| Lookup by golden id, median and 99th percentile | 0.54 ms and 1.0 ms |
| Lookup by source id | 0.12 ms and 0.32 ms |
| Lookup by email | 0.19 ms and 0.42 ms |
| Text search for a name and an email | 6.7 ms and 15.9 ms |
| Text search for a common name | 8.0 ms and 57 ms |

Times are taken at the store, one call at a time, without HTTP.

**The goal of 10,000 records per second is reached only for small databases on
this machine.** The foundation loaded about 530. Program and database share the
four cores, each taking about half of the time, so a separate database server
is the first thing to try. The next limit is writing indexes. Turning off the
search for typing mistakes gives about a third more speed.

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
pairs merged by themselves, and 80,875 pairs waited for a person. Generated
mistakes are simpler than real ones. Only a labelled sample of your own data,
on the Quality page, tells how the rules do for you.

## Repeat it

The tool refuses a database that already holds records.

```sh
createdb bench
DATABASE_URL=postgres://localhost/bench go run ./cmd/mdm-bench -records 1000000
```
