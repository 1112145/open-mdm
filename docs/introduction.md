# What open-mdm does

Most organizations keep the same customer or supplier in several systems. Sales
has one spelling, accounting another, and the web shop a third with a new phone
number. Nobody can say how many customers there really are, or which address is
the right one.

open-mdm collects the records from all those systems, finds the ones that
describe the same person or company, and keeps **one trusted record** for each.
This is called master data management, or MDM.

## An example

Three systems hold these records:

| System | Name | Email | Phone |
| --- | --- | --- | --- |
| CRM | Nguyễn Văn An | an.nguyen@example.com | 090 123 4567 |
| Web shop | Nguyen Van An | AN.NGUYEN@example.com | +84 901 234 567 |
| ERP | Nguyễn Vân Anh | | 0901234567 |

To a computer that compares letter by letter, these are three different people.
open-mdm sees more:

- The first two have the same name, email address and phone number, only written differently. It **merges** them by itself.
- The third has the same phone number and a very similar name, but no email address. An and Anh may be one person with a typing mistake, or two people who share a phone. It **asks a person**.

The result is one golden record for An, made of the best values of both
systems, and a question waiting for someone who can decide about Anh.

## The words used here

| Word | Meaning |
| --- | --- |
| Domain | A kind of thing you keep master data about, such as customers or suppliers |
| Source | A system that sends records, such as `crm` or `erp` |
| Source record | One record as a source sent it. It is kept as it came |
| Golden record | The one trusted record for a person or company, built from all its source records |
| Attribute | One field, such as name, email or phone |
| Match | To compare two source records and decide whether they are the same |
| Merge | To put source records under one golden record |
| Steward | The person who decides when the evidence is not clear |

## What you get

- **One answer.** Any system can ask for the golden record by its own id, by email or by phone, and gets it in a few milliseconds.
- **Changes as they happen.** Other systems follow a list of changes, or receive them as signed requests.
- **Reasons.** Every golden value shows which source it came from. Every change is recorded, with the reason and who made it.
- **A way back.** Source records are never lost in a merge, so a wrong merge can be split again.

## What it is not

- It does not write back to your systems by itself. It publishes the golden record; each system decides what to do with it.
- It is not a CRM. There are no sales, tickets or campaigns in it.
- It does not guess missing values or look people up elsewhere. It only knows what the sources send.

## Where to go next

| You want to | Read |
| --- | --- |
| Understand how it decides | [How it works](how-it-works.md) |
| Load files, decide on duplicates, correct values | [Using the web app](using.md) |
| Ask Claude, ChatGPT or Gemini about your records | [AI assistants](assistants.md) |
| Change the rules or add a domain | [Setting up a domain](configuring.md) |
| Connect another system | [Integration guide](integration.md) |
| Install and run it | [Deployment guide](deployment.md) |
