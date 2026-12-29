# How it works

Every record goes through the same steps, whether it comes from a file or from
another system.

![Sources send records. open-mdm cleans the values, finds candidates and scores each pair. Strong evidence merges, doubtful pairs go to a person, the rest stay apart. The golden record is published to other systems.](images/flow.en.svg)

The numbers below are those of the customer domain as it comes. You can change
all of them; see [Setting up a domain](configuring.md).

## 1. Keep the record as it came

The source record is stored under the name of its source and the id it has
there, for example `crm` and `1001`. Sending it again changes nothing. Sending a
newer version replaces the old one. The original values always stay visible.

## 2. Clean the values

Each value is checked. One that fails, such as an email address without a
domain, stays visible on the source record with the reason, but is not used.

For comparing, values are brought into one form:

| Kind | As written | As compared |
| --- | --- | --- |
| Name | `Nguyễn Văn ĐỨC` | `nguyen van duc` |
| Email | `An@Example.COM` | `an@example.com` |
| Phone | `090 123 4567`, `+84 90 123 4567`, `0084901234567` | `84901234567` |
| Code | `VN-01` | `vn01` |

This form is used only for comparing and searching. The golden record shows the
value as the source wrote it.

## 3. Find candidates

Comparing every record with every other one would take forever: a million
records make 500 billion pairs. So open-mdm compares only records that share a
**key**. For customers the keys are the email address and the phone number.

A typing mistake in the key would hide a pair. For customers there is a second
way: records also meet if their names have the same initials and one half of the
email address or phone number is the same.

A value held by more than 100 records, such as `none@example.com`, is no longer
used as a key. It says nothing about who someone is.

## 4. Score each pair

For each attribute that **both** records have, open-mdm measures how alike the
values are, from 0 to 100%:

| Attribute | How it is compared | Weight |
| --- | --- | --- |
| Name | Similar text: the more letters in the same order, the higher | 0.40 |
| Email | 100% if equal, 80% with one typing mistake, otherwise 0 | 0.35 |
| Phone | The same as email | 0.25 |

The score is the average of these, where each attribute counts by its weight.
The weights of the attributes that could be compared, added up, say **how much
evidence** there is. Both numbers matter:

| Decision | Score at least | Evidence at least |
| --- | --- | --- |
| Merge by itself | 0.92 | 0.70 |
| Ask a person | 0.65 | 0.50 |
| Keep apart | everything else | |

Four pairs show how this works out:

| Pair | Name | Email | Phone | Score | Evidence | Decision |
| --- | --- | --- | --- | --- | --- | --- |
| Nguyễn Văn An and Nguyen Van An, same email and phone | 100% | 100% | 100% | 1.00 | 1.00 | Merge |
| Trần Thị Bình and Tran Thi Bnih, same email, one digit of the phone differs | 98% | 100% | 80% | 0.94 | 1.00 | Merge |
| Nguyễn Văn An and Nguyễn Vân Anh, same phone, one has no email | 99% | – | 100% | 0.99 | 0.65 | Ask |
| Trần Thị Bình and Lê Hoàng Nam, same phone, one has no email | 54% | – | 100% | 0.72 | 0.65 | Ask |

The third pair is worth a second look. Its score is almost perfect, and yet it
does not merge, because a name and a phone number alone are not enough evidence.
Families share phones. A name alone never even raises a question, because very
many people in Vietnam share one.

There is also a [statistical method](configuring.md#the-statistical-method) that
learns the weights from your data.

## 5. Merge, ask or keep apart

- **Merge:** the source records come under one golden record. The older golden record keeps its id, so ids that other systems hold stay valid.
- **Ask:** the pair appears on the Duplicates page until a steward decides.
- **Keep apart:** nothing happens. A later record may still bring the two together.

## 6. Build the golden record

The golden record is put together attribute by attribute, not copied from one
source:

1. If a steward corrected the value, the correction counts.
2. Otherwise the rule of the attribute decides: take the value of the **most trusted source**, or the **newest** one.
3. Values that failed a check, and empty ones, are never taken.

With the sources trusted in the order `crm`, `erp`, `web`, the record of An from
the [example](introduction.md#an-example) becomes:

| Attribute | CRM, November | Web shop, December | Rule | Golden record |
| --- | --- | --- | --- | --- |
| Name | Nguyễn Văn An | Nguyen Van An | Newest | Nguyen Van An |
| Email | an.nguyen@example.com | AN.NGUYEN@example.com | Most trusted | an.nguyen@example.com |
| Phone | 090 123 4567 | +84 901 234 567 | Most trusted | 090 123 4567 |
| Address | 12 Lê Lợi, Quận 1 | 45 Trần Hưng Đạo, Quận 5 | Newest | 45 Trần Hưng Đạo, Quận 5 |

The newest address is probably right. The newest name is right too, but has lost
its accents. If that bothers you, let the most trusted source decide about names
on the Model page, or correct this one value.

## 7. Publish the change

Every change of a golden record gets a version, a reason and an entry in the
history. Other systems read it through [lookups, the change feed or
webhooks](integration.md).

## Three promises

**A person always wins.** What a steward merged, kept apart, split or corrected
is remembered. Matching never undoes it, not even when the rules change. If a
new record would join two that someone kept apart, open-mdm asks again instead.

**Nothing is lost in a merge.** Source records stay complete, so every merge can
be split. Only an administrator can delete.

**The order does not matter to you.** Records may arrive twice, late, or in any
order. An older version never replaces a newer one, if the source sends the time
of its changes.
