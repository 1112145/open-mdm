# Roadmap

The software for all four phases is built. The items still open need something
only the project's owner has: real data, a decision or an account. The reasons
behind the phases are in the [build plan](docs/plan.md).

Issue status lives on GitHub. This page shows the order of work and what each
phase must prove.

## [Phase 1: Safe with real data](https://github.com/1112145/open-mdm/milestone/1)

A steward can work a real customer file without help, and every action is tied to a signed-in person.

| Work item | Depends on |
| --- | --- |
| [#1](https://github.com/1112145/open-mdm/issues/1) Confirm the first domain, source systems and data volume |  |
| [#2](https://github.com/1112145/open-mdm/issues/2) Decide on repository visibility and licence |  |
| [#3](https://github.com/1112145/open-mdm/issues/3) Sign in with single sign-on (OpenID Connect or OAuth 2.0) |  |
| [#4](https://github.com/1112145/open-mdm/issues/4) Add roles: viewer, steward and admin | [#3](https://github.com/1112145/open-mdm/issues/3) |
| [#5](https://github.com/1112145/open-mdm/issues/5) Give each source system its own API key | [#4](https://github.com/1112145/open-mdm/issues/4) |
| [#6](https://github.com/1112145/open-mdm/issues/6) Record who made each decision | [#3](https://github.com/1112145/open-mdm/issues/3) |
| [#7](https://github.com/1112145/open-mdm/issues/7) Import records from a CSV file | [#4](https://github.com/1112145/open-mdm/issues/4) |
| [#8](https://github.com/1112145/open-mdm/issues/8) Validate attribute values and report data quality errors |  |
| [#9](https://github.com/1112145/open-mdm/issues/9) Let stewards correct a golden value | [#6](https://github.com/1112145/open-mdm/issues/6) |
| [#10](https://github.com/1112145/open-mdm/issues/10) Delete source records and handle personal data requests | [#4](https://github.com/1112145/open-mdm/issues/4), [#6](https://github.com/1112145/open-mdm/issues/6) |
| [#11](https://github.com/1112145/open-mdm/issues/11) Write a deployment, backup and restore guide |  |

## [Phase 2: Fast at volume](https://github.com/1112145/open-mdm/milestone/2)

Load 10,000 records per second, and answer 99% of lookups in under 10 ms with 10 million records.

Measured on a 4-core machine: about 7,100 records per second over the first
million, and lookups under 2 ms with 10 million records. Loading drops below
1,000 per second once the database outgrows memory. See [performance](docs/performance.md).

| Work item | Depends on |
| --- | --- |
| [#12](https://github.com/1112145/open-mdm/issues/12) Add a repeatable load test |  |
| [#13](https://github.com/1112145/open-mdm/issues/13) Load records in bulk instead of one at a time | [#12](https://github.com/1112145/open-mdm/issues/12) |
| [#14](https://github.com/1112145/open-mdm/issues/14) Match large loads in the background | [#13](https://github.com/1112145/open-mdm/issues/13) |
| [#15](https://github.com/1112145/open-mdm/issues/15) Let several writers load the same domain | [#13](https://github.com/1112145/open-mdm/issues/13) |
| [#16](https://github.com/1112145/open-mdm/issues/16) Publish a change feed for other systems |  |
| [#17](https://github.com/1112145/open-mdm/issues/17) Keep lookups fast at 10 million records | [#12](https://github.com/1112145/open-mdm/issues/12) |
| [#18](https://github.com/1112145/open-mdm/issues/18) Add metrics and health reporting |  |

## [Phase 3: Better matching](https://github.com/1112145/open-mdm/milestone/3)

Match quality is measured on a labelled sample of real data, and the matcher learns from steward decisions.

| Work item | Depends on |
| --- | --- |
| [#19](https://github.com/1112145/open-mdm/issues/19) Build a labelled sample and a match quality report | [#1](https://github.com/1112145/open-mdm/issues/1) |
| [#20](https://github.com/1112145/open-mdm/issues/20) Score pairs with a statistical model | [#19](https://github.com/1112145/open-mdm/issues/19) |
| [#21](https://github.com/1112145/open-mdm/issues/21) Find candidates that share no exact key | [#19](https://github.com/1112145/open-mdm/issues/19) |
| [#22](https://github.com/1112145/open-mdm/issues/22) Suggest rule changes from steward decisions | [#20](https://github.com/1112145/open-mdm/issues/20) |

## [Phase 4: More domains](https://github.com/1112145/open-mdm/milestone/4)

A second domain goes live without code changes.

| Work item | Depends on |
| --- | --- |
| [#23](https://github.com/1112145/open-mdm/issues/23) Add a supplier domain using configuration only | [#1](https://github.com/1112145/open-mdm/issues/1) |
| [#24](https://github.com/1112145/open-mdm/issues/24) Manage reference data and code mappings |  |
| [#25](https://github.com/1112145/open-mdm/issues/25) Link records across domains | [#23](https://github.com/1112145/open-mdm/issues/23) |
| [#26](https://github.com/1112145/open-mdm/issues/26) Edit domain models in the web app | [#23](https://github.com/1112145/open-mdm/issues/23), [#14](https://github.com/1112145/open-mdm/issues/14) |

## What is left

1. [#1](https://github.com/1112145/open-mdm/issues/1): confirm the first domain, the source systems and the data volume.
2. [#2](https://github.com/1112145/open-mdm/issues/2): decide who may see the repository, and the licence.
3. [#3](https://github.com/1112145/open-mdm/issues/3): connect the real sign-in service. It is tested only against imitations so far.
4. [#11](https://github.com/1112145/open-mdm/issues/11): publish release `v0.1.0` on GitHub. The release workflow then builds and publishes the image.
5. After the first real load, label a sample on the Quality page, and switch to the statistical method only if the report shows that it does better on your data.
