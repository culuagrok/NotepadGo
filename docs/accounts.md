# Account tracker

Some services close a free account after a number of days without a sign-in. The account tracker shows when each account expires and how many days are left, so you sign in before it's gone.

In an untitled note or a Markdown file, open the command palette with **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Account Tracker**. Replace the sample with your own accounts. It fits a sticky note (**Ctrl+Alt+N**).

## Example

```md
<!-- accounts -->

| Site | Account | Last access | Expires after |
| --- | --- | --- | --- |
| https://filen.io | name@example.com | 2026-12-14 | 90 |
| https://www.4shared.com/ | name@example.com | 2026-09-05 | 179 |
| degoo.com | other@example.com | 2026-12-14 | 90 |
```

On 2026-12-15 the card lists 4shared.com first: it expires on 2027-03-03, 78 days left. filen.io and degoo.com expire on 2027-03-14.

## Columns

- **Site** is a web address, a domain such as `degoo.com`, or a name. A web address or domain shows as its domain and can be opened from the card.
- **Account** is the login, usually an email address. It can be blank.
- **Last access** is the date you last signed in, as `YYYY-MM-DD` or `YYYY/MM/DD`, optionally followed by a 24-hour time such as `2026-12-14 11:00`. Dates and times are in your local time.
- **Expires after** is how many days without a sign-in the service allows, such as `90`.

The card computes the expiry date (last access plus that many days) and the days left, so you don't keep them in the table. The headings may also be written `Web / App`, `Last login` or `Expired in`. You can add more columns after the four, such as notes. The tracker keeps them and doesn't show them.

Rows with invalid data show a warning and are left out.

## Colors and warnings

Accounts are sorted by days left. When **Last access** has a time, the account expires at that time on its last day and the badge counts down in days and hours, such as **2d 20h left** or **Expired 3h 10m ago**. A badge turns amber 7 days before the expiry date and red on the day it expires or after. To warn earlier, change the marker, for example `<!-- accounts warn=14 -->`.

## Actions

Click **+ Add** for a new account. Open **…** beside an account, or right-click it:

| Action | What it does |
| --- | --- |
| Mark accessed today | Sets **Last access** to today, in the same date style, after you signed in. A last access with a time gets the current time. |
| Open site | Opens the site in your browser. |
| Copy account | Copies the login. |
| Edit | Changes the site, account, last access or days. |
| Delete | Removes the row. |

Each change is one undo step (**Ctrl+Z**). Click the card's background to edit the Markdown directly.

## Reminders

Click the bell beside **+ Add** to get a desktop alert before an account expires. Choose **1 day**, **3 days** or **7 days** before. The setting is shared with [subscription reminders](subscriptions.md#desktop-reminders), [task reminders](tasks.md#reminders) and [Kanban card reminders](kanban.md#reminders), and starts **off**.

- You get one alert when an account enters that window and another on the day it expires, at its time when **Last access** has one. If the app wasn't running, one alert comes when it next sees the row.
- The alert names the site, the login and the expiry date. Click it to open the note.
- **Mark accessed today** moves the expiry date, so alerts start again for the new date.
- NotepadGo has to be running. Use **Hide to Tray for Reminders** to keep it checking with the windows hidden.
