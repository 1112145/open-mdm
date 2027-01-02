# Using the web app

This page follows the menu of the app from top to bottom. What you see depends on
your role, and an administrator gives you one after your first sign-in.

| Role | May |
| --- | --- |
| Viewer | Read records, possible duplicates, quality and reference data |
| Steward | Also load data, decide on duplicates, split, correct, label and edit code lists |
| Administrator | Also delete, export, erase, change models and rules, and manage people, keys and webhooks |

The list at the top of the menu chooses the domain, such as Customer or Supplier;
the pages right below it belong to that domain. The language is chosen at the
bottom of the menu. On a phone, the button at the top right opens the menu.

## Try it with your own file

1. Export a few hundred customers from one system as CSV. Load the file on the **Import** page and call the source `crm`.
2. Do the same with a second system, and call it `web`.
3. Open **Duplicates** and decide on ten pairs. Read why each pair is there.
4. Open **Records**, search for someone you know and open the record. Check where each value came from.

After this you have seen everything a steward does. If the questions on the
Duplicates page are often obvious, or a merge was wrong, adjust the
[rules](configuring.md) before you load everything.

## Load a file

The **Import** page takes a CSV file with a header line, up to 200 MB. Commas,
semicolons and tabs all work. Files from Excel work too; if accents look broken,
save the file as "CSV UTF-8".

1. Choose the file.
2. Name the **source system**. Always use the same name for the same system: together with the id it tells open-mdm which record it already knows.
3. Choose the **column with the source's own id**. The id must stay the same in every export. A line number will not do.
4. Match the columns to the attributes. Those with a familiar name are filled in.
5. Check the first rows and press **Import**.

You arrive on the **Jobs** page, where a bar shows the progress. You may close
the browser.

A row that cannot be stored, for example without a name, is refused, and the
others are loaded. Download the refused rows from the Jobs page. The file has a
column that says what is wrong with each. Correct it and load it again, with
`source_id` as the id column. Refused rows are deleted after 7 days.

Each load replaces the earlier values of the same records. A column that you
leave out becomes empty for this source.

## Find a record

The **Records** page searches all golden values. Capitals, accents and the order
of the words do not matter: `nguyen an` finds Nguyễn Văn An. For a phone number,
type the digits the way they are written in the record.

Open a record to see where it comes from:

![A golden record. Each row is an attribute, with the golden value first and the value of each source beside it. The values in use are highlighted.](images/record.en.png)

- The second column is the golden record. The others are the source records behind it.
- A highlighted value is the one in use.
- "Not used" under a value says which check it failed.
- **History** lists every version, with the reason and the person.

## Decide on possible duplicates

The **Duplicates** page shows pairs that are too alike to ignore and not certain
enough to merge.

![A pair of source records side by side. For each attribute the table shows how alike the values are and how much this adds to the score.](images/review.en.png)

- **Alike** says how similar the two values are.
- **Adds to score** says how much that attribute contributes. All of them together give the match in the top left corner.
- **Not compared** means that one side has no usable value, or that the attribute has no rule.

Then choose:

- **Same, merge** puts both under one golden record, along with everything already merged with them.
- **Different, keep apart** is remembered. The pair does not come back.

If you do not know, leave the pair where it is. Nothing breaks while it waits.
Asking the customer or looking into the source system is better than guessing.

Some hints:

| You see | It is often |
| --- | --- |
| The same phone, different names | A family, or a company number |
| The same email, a similar name | The same person with a typing mistake |
| The same name and phone, no email | Probably the same person; compare the address |

## Correct a value

Press **Correct** beside the golden value, type the right one and save. Your
value now counts, whatever the sources send later. **Use sources again** removes
the correction.

A correction changes the golden record only. If the value is wrong in the source
system, have it corrected there too.

## Undo a wrong merge

Open the golden record and press **Split off** under the source record that does
not belong. It gets a golden record of its own, and the two are not merged again.

Splitting is also a sign: if it happens often, the [rules](configuring.md) merge
too easily.

## Follow long work

The **Jobs** page shows loads, and the matching that runs again after a change of
the rules. A job that was interrupted, for example by a restart, continues where
it stopped.

## Ask an AI assistant

On the **AI assistants** page you connect your own Claude, ChatGPT or Gemini, if
an administrator has turned this on. You can then ask about records in your own
words. The page lists your connections and ends them.
[AI assistants](assistants.md) explains each step.

## Administer

The **Admin** page has five parts:

- **People:** everyone who has signed in. Give them a role, or take it away with "No access", which works at once.
- **API keys:** one for each system that connects. A key with a source may only load records of that source; a key without one may only read. The key is shown once.
- **Webhooks:** addresses that receive every change. See the [integration guide](integration.md#webhooks).
- **AI assistants:** which assistants people may connect, and whether these may make changes and set up integrations. It is off at first. See [Turn it on](assistants.md#turn-it-on).
- **Audit log:** who did what and when. It never holds values of a record.

Under each golden record an administrator also finds:

- **Delete**, for a single source record.
- **Export everything held**, to answer a person who asks what you know about them.
- **Erase this record**, to remove a person with all sources and history. It cannot be undone. Remove the person from the source systems too, or the next load brings them back.

## When something looks wrong

**Two records should have merged, but did not.** Look on the Duplicates page
first. If the pair is not there, one of these is the reason:

- They share no email address and no phone number, so they were never compared.
- One of the values failed a check. Open both records and look for "Not used".
- Someone kept them apart or split them earlier.
- The shared value is held by more than 100 records and no longer counts.

**Two records merged, but should not have.** Split them. Then see which value
they share. An address such as `info@` or the phone number of a front desk is
better left out of the source, or its weight lowered.

**A golden value is not the one I expect.** The rule of the attribute decides
between the newest and the most trusted source. If the sources send no time of
change, the time of loading counts as newest.

**An erased person is back.** A source still holds them and sent them again.
