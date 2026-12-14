# Subscription tracker

In an untitled note or a Markdown file, open the command palette with **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Subscription Tracker**. Replace the sample with your own services. Save the note as a `.md` file to keep the live preview when you reopen it.

Click the tracker to edit the table. Move the caret to a line outside the marker and table to see the totals again. **Ctrl+Shift+V** toggles the whole preview. **Ctrl+Alt+N** turns the document into a sticky note.

## Example

Copy the comment and table together. Leave a blank line above the marker and below the table for the caret. The insert command does this automatically.

```md
<!-- subscriptions -->

| Name | Price | Currency | Cycle | Next | Status |
| --- | --- | --- | --- | --- | --- |
| Music | 9.99 | USD | monthly | 2027-01-01 | active |
| Storage | 120 | USD | yearly | 2027-01-03 | active |
| Hosting | 150000 | VND | monthly | 2027-01-14 | active |
| Video | 12 | USD | monthly | 2027-01-04 | trial |
```

Music and Storage cost an average of **19.99 USD per month** or **239.88 USD per year** together. Hosting appears in a separate VND total. Video starts contributing when you change its status to `active`.

## Editing a tracker

- Put `<!-- subscriptions -->` on its own line before each tracker. Only blank lines may separate it from the table. Each tracker has independent totals.
- Use the six headings shown above. Enter a nonnegative price per billing cycle (up to 32 characters) with a decimal point if needed, and a three-letter currency code such as USD or VND.
- Use `weekly`, `monthly`, `quarterly`, `yearly`, or `free` for the cycle. Enter 0 for a free service. Estimates use 52 weeks, 12 months, or 4 quarters per year.
- Enter the next renewal or trial end as `YYYY-MM-DD`. The date can be blank for free, paused, or cancelled services.
- Use `active`, `trial`, `paused`, or `cancelled`. Only active services contribute to the totals.
- After paying, edit **Next** to the following renewal date. The countdown follows your local calendar. It leaves overdue dates in place until you update them.

Rows with invalid data show a warning and are left out of the totals. Dates due today, tomorrow or earlier appear in red, and those due in two or three days appear in amber.

The tracker reads the note locally. Editing a status only changes your note. Manage payments and cancellations with the provider.
