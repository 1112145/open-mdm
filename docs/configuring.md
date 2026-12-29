# Setting up a domain

A domain is described by a **model**: its attributes, how they are compared and
when records merge. Customer and Supplier are included. An administrator changes
them, or adds another, on the **Model** page, without any programming.

## Before you start

Answer these four questions, best together with the people who know the data:

1. **Which systems send records**, and which one do you trust most?
2. **Which attributes identify** one thing? For a company a tax code, for a person an email address or phone number.
3. **Which attributes are only useful to know**, such as an address?
4. **What is worse: a wrong merge or a missed one?** For most, a wrong merge. Then keep the limits high and let people decide more.

## Attributes

| Setting | Meaning |
| --- | --- |
| Label, Label in Vietnamese | What people see. Without a Vietnamese label, the other one is shown in both languages |
| Name in the API | What other systems send. Lowercase letters, digits and `_` |
| Kind | How values are brought into one form for comparing: text, name, email, phone or code |
| When sources differ | Whether the newest value or that of the most trusted source counts |
| Compare as | Exact, one typo allowed, similar text, or not compared |
| Weight | How much the attribute counts in the score |
| Required | A record without it is refused |
| Find duplicates and look up by it | Makes it a key: records that share the value are compared, and other systems can look records up by it |

**Checks** refuse values that cannot be right: a format, a longest length, a
pattern, a fixed list of values, or a [code list](#reference-data). A value that
fails stays visible but is not used.

**Words to ignore** are left out when comparing. For suppliers these are words
such as `công ty`, `tnhh` and `co ltd`, so that Công ty TNHH Hoa Sen and Hoa Sen
Co., Ltd are the same name.

Choose at least one key that nearly every record has. Records that share no key
are never compared, however alike they are.

## When records merge

Four numbers decide. [How it works](how-it-works.md#4-score-each-pair) explains
the score.

| Setting | Customer | Meaning |
| --- | --- | --- |
| Merge from score | 0.92 | From here on a pair merges by itself |
| with this much weight present | 0.70 | and at least this much evidence |
| Ask a person from score | 0.65 | From here on a steward is asked |
| with this much weight present | 0.50 | and at least this much evidence |

For customers the weights are name 0.40, email 0.35 and phone 0.25. That is why
a name and an email address (0.75) can merge, and a name and a phone number
(0.65) cannot.

- Too many obvious questions on the Duplicates page: lower the score needed to merge, a little at a time.
- A wrong merge: raise the weight needed to merge, or lower the weight of the attribute that caused it.
- Too many hopeless questions: raise the score needed to ask.

"Also find duplicates whose keys contain a typo" compares more pairs and finds
more. Loading becomes about a quarter slower; see
[performance](performance.md#search-for-typing-mistakes).

## Try before you save

**Preview the effect** tests the new model on up to 2,000 random records and says
how many pairs would be decided differently. Only then can you save.

Saving creates a new version, and all records are matched again in the
background. Records that are already merged stay together, because someone may
rely on them. To go back, open an earlier version at the bottom of the page and
save it.

## Reference data

Sources write the same thing in different ways: `VN`, `Vietnam`, `084`. A code
list on the **Reference data** page holds the standard codes and how each source
writes them.

1. Create the list, for example `country`, with its standard codes.
2. On the Model page, choose the list under the checks of an attribute.
3. Load records. Codes that nobody has mapped appear under "Waiting for a mapping", with the number of records.
4. Map them. The records are updated by themselves.

## Links between domains

A customer can be the contact person of a supplier. Add a link to the model with
a label, a name and the domain it points to. Sources then send it with the
record; see the [integration guide](integration.md#load-records). Links follow
merges and splits by themselves.

## Measure the rules

Whether the rules are good can only be said by comparing them with people. The
**Quality** page does this:

1. An administrator draws a sample. It holds up to 150 pairs: some that merge, some that would be asked about and some that stay apart.
2. Stewards label each pair as same or different. The score is hidden, so that it does not sway them. Labels merge nothing.
3. The page shows how well the rules agree.

| Figure | Meaning | Good is |
| --- | --- | --- |
| Automatic merges that are right | Of all merges without a person, how many are correct | As close to 100% as possible |
| True duplicates merged automatically | How much work the rules take off people | High, but never at the cost of the first |
| True duplicates merged or sent to a person | How much is found at all | High |
| Compared pairs sent to a person | How much work is left for people | Low |

Pairs that share no key are not in the sample. The page cannot tell how many
duplicates were never compared.

**Suggest from past decisions** looks for better weights and limits. It learns
from half of the labels and decisions and is tested on the other half. It needs
60 pairs, with at least 10 of each answer. Nothing changes until you accept.

## The statistical method

Weights set by hand treat every name alike. But two people called Nguyễn Văn An
say less than two called with a rare name. The statistical method, known as
Fellegi-Sunter, takes this into account. It learns from the stored records:

- how often the values of the **same** person agree,
- how often the values of **two different** people agree by chance,
- which values are common and therefore say less.

Together they give the probability that a pair is the same. On the Duplicates
page each attribute then speaks for or against, in bits: one bit doubles the
odds.

It needs at least 500 records to train, and a labelled sample of at least 60
pairs to judge it. Press **Train the statistical method** on the Quality page,
and use the result only if the comparison shows that it does better on your data.

## Add a domain

Choose **Create another domain** at the bottom of the Model page. Start with few
attributes, load a small file, decide on some duplicates and then refine.

To ship a domain with the program instead, add a JSON file to
[`models/`](../models/customer.json) or point `MDM_MODELS_DIR` at a folder of
your own. Files are read once, while the domain does not exist yet. From then on
the version in the database counts.
