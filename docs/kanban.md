# Kanban board

A board of cards in lanes such as **To do**, **Doing** and **Done**, kept as a Markdown table: each row is a card, its lane and an optional due date. Drag a card to another lane or another place in its lane, and the table changes with it.

In an untitled note or a Markdown file, open the command palette with **Ctrl+Shift+P** (**Cmd+Shift+P** on macOS) and choose **Insert Kanban Board**. Replace the sample with your own cards. It fits a sticky note (**Ctrl+Alt+N**): when the lanes don't fit side by side, they stack.

## Example

```md
<!-- kanban: To do, Doing, Done -->

| Card | Status | Due |
| --- | --- | --- |
| Plan sprint | To do | 2026-12-14 |
| Book flights | To do | |
| Write report | Doing | 2026-12-15 17:00 |
| Ship 1.0 | Done | |
```

On 2026-12-15 at 09:00 the board shows **1 overdue · 1 due today**: Plan sprint is **Overdue 1 day** and Write report is due **in 8h 00m**.

## Lanes

The marker names the lanes in order, separated by commas: `<!-- kanban: Backlog, In progress, Review, Done -->`. A plain `<!-- kanban -->` has the lanes **To do**, **Doing** and **Done**.

- A card goes in the lane its **Status** names, compared without case, so `doing` is in **Doing**.
- A card with a blank status is in the first lane.
- A status the marker doesn't name gets a lane of its own after the others, so no card is hidden.
- The last lane the marker names (**Done** for a plain marker) counts as done when it names two or more: its cards show no overdue badge and get no reminders, and the summary counts them, such as **3 of 7 done**, when no card is overdue or due today. Lanes of other statuses come after it and don't count as done.

Rename, add or reorder lanes by editing the marker.

## Columns

- **Card** is what the card says.
- **Status** is the lane, such as `Doing`.
- **Due** is optional: a date, `YYYY-MM-DD` or `YYYY/MM/DD`, optionally followed by a 24-hour time such as `2026-12-16 09:30`, in your local time. The card shows the time left in the same colors as the [task tracker](tasks.md#time-left-and-colors).

The headings may also be written `Task`, `Title` or `Name` for the card, and `Lane`, `Column` or `Stage` for the status. You can add more columns, such as notes or an owner. The board keeps them and doesn't show them. If the table has no **Due** column, the board adds one the first time you give a card a due date.

Rows with invalid data show a warning and are left out.

## Moving cards

- **Drag** a card onto a lane to put it at the end of that lane, or onto the top half of another card to put it before that card. The lane it would go to is highlighted while you drag.
- Open **…** beside a card, or right-click it, to **Move to** another lane, **Move up** or **Move down** in its lane, **Edit** or **Delete**.

A card's place in its lane is its row's place in the table, so moving a card moves its row, and moving it to another lane also rewrites its **Status**. Each move is one undo step (**Ctrl+Z**).

## Reminders

Click the bell beside **+ Add** and choose any option other than **Off** to get a desktop alert when a card is due: at its time, or at 09:00 on its date when it has no time. The setting is shared with the [task tracker](tasks.md#reminders), [subscriptions](subscriptions.md#desktop-reminders) and [accounts](accounts.md#reminders); for cards, the number of days only matters to the other trackers. Reminders start **off**.

- Each due date gets one alert. If the app wasn't running then, the alert comes when it next sees the card, marked overdue.
- Moving a card between lanes keeps its reminder; a card in the done lane, or without a date, doesn't remind. Changing its due date gives the new date its own alert.
- NotepadGo has to be running. Use **Hide to Tray for Reminders** to keep it checking with the windows hidden.

## Adding and editing cards

Click **+ Add** to add a card to the first lane, or the **+** at the top of a lane to add it there. Click a card to edit its text, lane and due date. Click the board's background to edit the Markdown directly.
