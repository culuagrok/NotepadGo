# Subscription tracker

In an untitled note or a Markdown file, open the command palette with **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Subscription Tracker**. Replace the sample with your own services. Save the note as a `.md` file to keep the live preview when you reopen it.

Click the tracker background to edit its Markdown. Move the caret to a line outside the marker and table to see the totals again. **Ctrl+Shift+V** toggles the whole preview. **Ctrl+Alt+N** turns the document into a sticky note.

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
- After paying, choose **Mark as paid** or edit **Next** directly. The countdown follows your local calendar. It leaves overdue dates in place until you update them.

Rows with invalid data show a warning and are left out of the totals. Dates due today, tomorrow or earlier appear in red, and those due in two or three days appear in amber.

## Tracking renewals

Use **+ Add** to create a row. Right-click a service or open **…** beside it to edit it or record a payment. Each saved change is a single undo step. Press **Ctrl+Z** to undo and **Ctrl+Shift+Z** to redo. A wider editor shows the same subscriptions in aligned columns.

| Action | What changes in the note |
| --- | --- |
| Edit | Adjust the price, cycle, renewal date, status, management link or auto-renew setting. |
| Mark as paid | Advance **Next** by one cycle from the listed date. A trial becomes active. Overdue payments advance one at a time. |
| Pause / Resume | Exclude an active service from the totals or include it again. If the renewal date is missing, the form asks for one. |
| Cancel subscription | Keep the row, mark it cancelled and clear auto-renew. |
| Delete | Remove the row. The empty tracker remains available for new entries. |
| Manage subscription | Open the saved HTTP or HTTPS address in your browser. Available when a URL is present. |

**Payments and cancellations happen at the provider.** Auto-renew records the setting you chose there. The tracker never assumes a payment succeeded. Confirm it with **Mark as paid**.

### Optional columns

The tracker adds columns after **Status** as needed, in the order `URL`, `AutoRenew`, `Anchor`. Older six-column rows stay valid. You can omit empty cells at the end of a row.

- **URL** holds the provider's management page. Use a web address without embedded credentials.
- **AutoRenew** takes `yes`, `no` or a blank cell. The preview marks a service with **Auto** when enabled.
- **Anchor** preserves the original day when a billing month is shorter. A January 31 renewal moves to February 28 in a common year, then March 31. The tracker fills and clears this column automatically. Editing the date or cycle in the form starts a new schedule.
