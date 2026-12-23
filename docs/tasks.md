# Task tracker

A to-do list in a Markdown table: each task has a name, an optional due date and time, and an optional repeat. The card shows what's overdue, what's due today and the time left for each task. Check a task off with its circle.

In an untitled note or a Markdown file, open the command palette with **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Task Tracker**. Replace the sample with your own tasks. It fits a sticky note (**Ctrl+Alt+N**).

## Example

```md
<!-- tasks -->

| Task | Due | Repeat | Done |
| --- | --- | --- | --- |
| Pay rent | 2026-12-20 | monthly | |
| Team meeting | 2026-12-16 09:30 | weekly | |
| Submit report | 2026-12-14 | | |
| Buy groceries | | | |
```

On 2026-12-15 at 09:00 the card shows **1 overdue**: Submit report first, then Team meeting tomorrow at 09:30, Pay rent in 5 days, and Buy groceries with no date.

## Columns

- **Task** is what to do.
- **Due** is a date, `YYYY-MM-DD` or `YYYY/MM/DD`, optionally followed by a 24-hour time such as `2026-12-16 09:30`. Leave it blank for a task without a date. Dates and times are in your local time.
- **Repeat** is blank for a one-time task, or `daily`, `weekdays`, `weekly`, `biweekly`, `monthly`, `yearly`, or `every N days`, `weeks`, `months` or `years`, such as `every 3 months`. A repeating task needs a due date.
- **Done** is blank while a task is open. The card writes the date you checked it off. Any other value, such as `x`, also counts as done.

The card works out the time left, so you don't keep it in the table. The headings may also be written `Name`, `Deadline` or `Recurrence`. You can add more columns, such as a hand-written `Time left` or notes. The tracker keeps them and doesn't show them. If the table has no **Done** column, the card adds one the first time you check off a one-time task.

Rows with invalid data show a warning and are left out.

## Time left and colors

![Task, account and subscription trackers with times in their dates, counting down “in 2d 20h”, “2d 20h left” and “In 2d 20h”](timed-countdowns.png)

Add a time to a date to count down to the minute. The same works for an [account's last access](accounts.md#columns) and a [subscription's next date](subscriptions.md#editing-a-tracker).

Open tasks are sorted by due date, with undated tasks last.

- A red badge means overdue, such as **Overdue 1 day**, or **Overdue 2h 10m** for a task with a time.
- An amber badge means due today: **Today**, or **in 3h 05m** for a task with a time.
- A blue badge means later: **Tomorrow** or **in 5 days**. A task with a time counts down in days and hours, such as **in 2d 20h** for `2026-12-18 11:00` on 2026-12-15 at 15:00.

The card updates every minute.

## Checking off tasks

Click the circle in front of a task:

- A one-time task moves to **Completed** at the bottom of the card. Click **Completed** to show or hide finished tasks. Each tab remembers this choice. Click a filled circle to mark the task not done.
- A repeating task stays open and moves to its next date after today, such as next week for `weekly`. A monthly task due on the 31st falls on the last day of shorter months.

Click **+ Add** for a new task. Open **…** beside a task, or right-click it, to **Complete**, **Mark not done**, **Edit** or **Delete**. Each change is one undo step (**Ctrl+Z**). Click the card's background to edit the Markdown directly.

## Reminders

Click the bell beside **+ Add** and choose any option other than **Off** to get a desktop alert when a task is due: at its time, or at 09:00 on its date when it has no time. The setting is shared with [subscription reminders](subscriptions.md#desktop-reminders), [account reminders](accounts.md#reminders) and [Kanban card reminders](kanban.md#reminders). For tasks, the number of days only matters to subscriptions and accounts. Reminders start **off**.

- Each due date gets one alert. If the app wasn't running then, the alert comes when it next sees the task, marked overdue.
- Checking off a repeating task moves its date, so the next occurrence gets its own alert. Finished and undated tasks don't remind.
- NotepadGo has to be running. Use **Hide to Tray for Reminders** to keep it checking with the windows hidden.
