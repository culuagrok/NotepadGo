# Changelog

## 1.12.0

- On Windows, notes with formulas use much less memory: one with 43 formulas went from 140 MB to 74 MB. [RaTeX](https://github.com/erweixin/RaTeX) now draws them, and draws them faster. MathJax still draws the few RaTeX can't, and formulas that use macros of your own.
- On every system, MathJax gives its memory back 30 seconds after it was last needed.
- On Windows, Vietnamese text inside formulas is evenly spaced, with no gaps around letters such as ế and ệ.

## 1.11.0

- Explorer now shows which file you are in. Open a note or switch tabs, and it expands the folders around the file, selects it and scrolls to it.
- On Windows, NotepadGo no longer opens a second copy of all your windows when it is started with a different temporary folder, as can happen after signing in. The two copies could overwrite each other’s tabs and unsaved text.

## 1.10.0

- Opening a file that is inside a folder you have open now shows it in that folder's workspace instead of the one you are in, such as Drafts.
- A power cut or crash in the middle of a save no longer loses text: the next launch has all of it in the tab, unsaved, and tells you. When the disk has no room for a longer version, the file keeps the one it had.
- Unsaved notes now survive a damaged list of open tabs. NotepadGo reopens the tabs of the launch before, brings back unsaved text that belongs to no tab as “Recovered”, and keeps the damaged list.
- PowerShell, Batch and AutoHotkey (v1 and v2) files are now colored, and INI files have colors of their own, so a # or an apostrophe in a value stays text.

## 1.9.0

- Keep several folders in one window. Open Folder now adds a workspace to the window instead of opening another one, and a bar at the left has a button for each: click it, or press Ctrl+Alt+PageDown and Ctrl+Alt+PageUp, to switch. Each workspace keeps its own tabs, folder and search, and a dot marks unsaved changes. The bar shows once there are two, and the next launch brings them all back.
- Drag a workspace's button to change the order, out of the window to give it a window of its own, or onto another NotepadGo window to move it there. View > Merge All Windows brings every window back into the one you are in, with unsaved text; sticky notes stay as they are.
- File > New Workspace adds one without a folder. Right-click a button to close its workspace or move it to a new window. For a window per folder, as before, set Open folders in to New window in Preferences.

## 1.8.0

- Choose File > Open Folder or drop a folder on a window to browse it in Explorer. Press Ctrl+B to hide or show the sidebar. Each window remembers its folder when you restart NotepadGo.
- Right-click in Explorer to create files and folders, rename them, or move them to the Recycle Bin or Trash. Save and close open files before renaming or trashing them. On Linux, Explorer disables renaming on drives that cannot guarantee a rename without overwriting another file.
- Open Folder reuses an empty window or brings an already open folder to the front. Otherwise it opens a new window. Choose another default in Preferences under Files.
- Quick Open (Ctrl+P) and Search All Notes (Ctrl+Shift+F) look in the open folder, whichever tab is shown. With no folder open they look in the current file's folder, as before.
- Windows and sticky notes go back to their monitor when it returns. NotepadGo now remembers where each window was for every monitor setup: switch from two monitors to one and back, and each window returns to its place and size, maximized ones too, whether NotepadGo stayed open or was started again in between.

## 1.7.1

- Sticky notes and windows that were minimized when NotepadGo quit no longer open off the screen, where only the taskbar showed them: they come back where they were, at the same size. Anything saved off the screen, or on a display that is no longer connected, now opens in the middle of the main display.
- Zooming in, or choosing a larger font, no longer cuts off the prices and dates of subscription and account trackers, or runs their badges into the row menus: the columns grow with the text.

## 1.7.0

- Search everything you have open with Search All Notes (Ctrl+Shift+F): every tab, sticky note and window, unsaved notes included, then recent files and the current file's folder. Matches are grouped by document. Press ↑ or ↓ to choose one, Enter to jump to it and F3 for the next. Regex, match case and whole word work here too, and Files turns the file search off.
- Bring back a tab you closed with Reopen Closed Tab (Ctrl+Shift+T), where it was, with its undo history and any changes you chose not to save. Press it again for earlier ones, up to 20. Quitting forgets them.
- Keep a kanban board in a Markdown note or sticky note with Insert Kanban Board. Drag cards between lanes such as To do, Doing and Done, or name your own lanes. Each move updates the Markdown table and can be undone. Give a card a due date to see the time left, and use the bell for a desktop reminder.
- Tint every other line with View > Alternate Line Colors, so long rows, logs and CSV data are easier to follow. Choose the odd and even line colors in Preferences.

## 1.6.1

- Faster typing and scrolling in long notes: Markdown live preview, the outline, multi-cursor edits, Paper Mode and trackers do less work on each keystroke and pointer move, and opening files in other encodings is quicker.

## 1.6.0

- Keep your unsaved edits when another program or person changes the same file. NotepadGo checks open files every 2 seconds and merges their changes into yours when they touch other lines, as one step you can undo. When both changed the same lines, a banner offers Merge, which marks each clashing part with `<<<<<<< yours`, `=======` and `>>>>>>> on disk` for you to settle, Keep Mine, Save As… or Revert. Saving merges first and only asks when parts clash.

## 1.5.0

- Add a time to any tracker date, such as 2026-12-18 11:00: a task's due date, an account's last access or a subscription's next renewal. The badge then counts down in days and hours, such as 2d 20h left, and the reminder on the day comes at that time. Mark as paid and Mark accessed today keep the time.

## 1.4.0

- Keep a to-do list in a Markdown note or sticky note with Insert Task Tracker. Give each task an optional due date and time and a repeat such as weekly or every 3 months, and the card shows what is overdue, what is due today and the time left for each task. Click the circle to check a task off: one-time tasks move under Completed, repeating tasks move to their next date.
- Get desktop reminders for account trackers, the chosen 1, 3 or 7 days before an account expires and on the day, and for tasks when they are due. Use the bell on any tracker; one setting, now called Reminders in Preferences, covers subscriptions, accounts and tasks.

## 1.3.0

- Track accounts that a service closes after days without a sign-in. Run Insert Account Tracker from the command palette (Ctrl+Shift+P), list each site, login, last access and the days allowed, and the preview shows when each account expires and how many days are left. Badges turn amber 7 days ahead and red once expired. Choose Mark accessed today after signing in, or open the site, copy the login, edit or delete a row.
- Show peak and off-peak hours in a Markdown note or sticky note with Insert Peak Hours: the current rate, when it changes and a bar for today, in your local time. Write the schedule in UTC or a fixed offset such as UTC+8, add an optional title such as DeepSeek API, and click the arrow to see the full schedule.
- Hide the totals under a subscription tracker's title with the new arrow to keep only the list. Each tab remembers this and the peak hours choice across restarts.

## 1.2.0

- Track subscriptions in Markdown files and sticky notes. Open the command palette (Ctrl+Shift+P) and choose Insert Subscription Tracker to start with a sample table.
- Add or edit services in the preview, pause a plan, record a cancellation or mark a payment to advance its next date. Changes stay in the Markdown table and support undo and redo. Payments and cancellations still happen with the provider.
- Use the bell to turn on desktop reminders for renewals and trial endings in open notes. Choose 1, 3 or 7 days ahead, snooze an alert or hide the app to the system tray to keep reminders running. Reminders start off.
- Click the chart to see monthly and yearly costs by currency and a 12-month forecast. Select a month to see individual renewal dates, or run Subscription Insights to combine all open trackers.

## 1.1.0

- Open File > Preferences (Ctrl+,) to search settings for editing, fonts, themes, Paper Mode, sticky notes and backgrounds. Choose Edit JSON to see your overrides beside read-only defaults. Valid changes apply across open windows.
- Open File > Keyboard Shortcuts (Ctrl+K, Ctrl+S) to record a shortcut or two-key chord, add alternatives or remove a binding. See suggestions from Notepad++, Sublime Text and VS Code, and check which command already uses a key before reassigning it.
- The editor imports your existing preferences on first use. Settings and shortcuts live in settings.json and keybindings.json in the User folder. Use More in Preferences to restore a backup or reset a file.
- LaTeX in the Markdown live preview: `$x^2$` and `\(…\)` show as formulas within the text, and `$$…$$` or `\[…\]` blocks as centered display math, in tables too. Move the caret onto a line to edit its TeX. Amounts such as $5 stay text. Formulas are drawn by MathJax inside NotepadGo, with no browser or network.
- New tabs (Ctrl+N or +) open right after the tab you are on, not at the end.
- File > New Note Mode chooses how new tabs and sticky notes open: Plain Text, Markdown Preview or Paper Mode. The choice is kept for the next launch.
- Ctrl+Alt+N (View > Sticky Note) on a window with several tabs turns only the tab you are on into a sticky note. Before, the whole window and all its tabs became one. The note's window button, or Ctrl+Alt+N again, puts it back among the tabs of your window.
- Paper Mode is in the View menu, checked for tabs on paper.
- More of Sublime Text's editing commands, by its names, in the command palette (Ctrl+Shift+P): Permute Lines · Shuffle, Permute Selections (Sort, Sort (Case Sensitive), Reverse, Unique, Shuffle), Convert Case · Swap Case, Wrap Paragraph at 70, 78, 80, 100 or 120 Characters (keeping list and quote marks), Invert Selection, Expand Selection to Paragraph, Expand Selection to Indentation, and Paste and Indent. Typing "permute" also finds Reverse Lines and Unique Lines.
- Built on MyGo 1.0 (beta 13): Undo, Cut and Paste from the Edit menu show their result at once, a shortcut no longer also types its key on Windows, the command palette follows the theme, and idle windows free their graphics memory again.

## 1.0.0

- Press Ctrl+Shift+P to run commands by name. The palette remembers your last three commands across restarts. Press Enter to repeat the most recent one. Selection and window actions are available from the palette, keeping the menu bar compact.
- Press Ctrl+P to search open tabs, recent files and nearby folders. Quick Open switches to the right window when a file is already open.
- Turn a tab into a notebook with Ctrl+Alt+P. Paper Mode includes nine paper patterns, adjustable ink and spacing, and two handwriting fonts. The file stays plain text.
- Add an image from View > Background. Drag it, pin it to a corner or turn on Repeat pattern. Tiles can keep their original size or scale with the page. Adjust size and opacity for one note or share the background across normal notes, sticky notes or Paper Mode.
- Change Font and Reset Font apply to the active writing mode. Normal windows and sticky notes remember separate fonts, zoom levels and paper settings.
- Convert Japanese character widths, kana and encodings from the palette. You can also sort lines, change case, convert indentation, and decode Base64 or uuencoded data to a file.
- Outline: a Markdown document shows its headings in a column at the right of the window, indented by level, with the section you are in marked. Click one to jump to it, and drag its left edge to make it wider or narrower (a double click puts it back). View > Outline (Ctrl+Shift+O), or the × at its top, hides or shows it in every window, and the next launch keeps your choice and its width.
- A file opened from Explorer (Open With, or a double-click) opens in a tab of the window you last used, not in a sticky note that happened to be in front. With only sticky notes open, it opens in a new window.
- Closing the last window with tabs, while sticky notes are open, now quits as File > Exit does, asking nothing: your tabs, untitled ones too, and your notes come back at the next launch. Before, it asked to save each untitled document.
- Fixed a crash after turning a sticky note back into a window and then dragging its tab onto another window, or clicking elsewhere in it.

## 0.7.0

- Markdown live preview, as in Obsidian: Ctrl+Shift+V (View > Markdown Preview) now shows the rendered document right in the editor, and you edit it there. Off the line you are on, the marks hide: headings show large, **bold**, *italic*, `code` and links show as they read, bullets as dots, quotes with a bar, and tasks as check boxes you click to tick. Tables, pictures and rules are drawn in place; click one, or move onto a line, to edit its Markdown. Markdown files open with it, and an untitled document reads as Markdown once it is on. It replaces the side-by-side preview.
- Mermaid diagrams: a ```mermaid code block shows as its diagram, drawn by [Pele](https://pele.run) inside NotepadGo, with no browser or network, in light and dark themes.

## 0.6.0

- New themes in View > Theme: Paper, warm yellowed paper like an old book, and Mint, both light, and Gray, Midnight and Coffee, which are dark. Paper and Coffee color code in warm inks too, and your choice is kept for the next launch.
- Sticky notes: right-click a tab and choose Open as Sticky Note, or press Ctrl+Alt+N (View > Sticky Note), and the document becomes a small note with no title bar, menu bar, tabs or status bar, only a slim bar to drag it by. Alt still shows the menus, and the window button on the bar turns it back into a window.
- Click the pin on a note's bar to keep it above other windows: it turns red. Ctrl+Alt+T (View > Always on Top) does the same, for windows too.
- Each note can have its own color: yellow, green, pink, purple, blue, orange, charcoal, or the theme's. Pick it with the drop button on the bar, or right-click the bar.
- Ctrl+N in a note makes another note. Opening a file from a note asks whether it opens in a new sticky note or in place of the note's document, unless the note is empty.
- Notes come back at the next launch where they were, in their colors, pinned or not.

## 0.5.1

- The title bar no longer flashes when you switch tabs or open or focus a window.
- Built on MyGo 1.0 (beta 6).

## 0.5.0

- Built on MyGo 1.0 (beta 4), whose interface updates only what changes rather than drawing the whole window again: typing lays out and paints just the line you type in, and the tabs, title and status bar follow your edits without rebuilding the rest.

## 0.4.0

- Drag files from Explorer (or Finder, or a file manager) onto the window to open them in tabs. The window shows "Drop to open" while files are over it; a file already open is shown instead of opened twice, and folders are left out.
- Zoom, as in Notepad++: Ctrl + mouse wheel (or a touchpad's pinch) makes the text larger or smaller in every tab, the Markdown preview too. View > Zoom In (Ctrl+=), Zoom Out (Ctrl+-) and Restore Default Zoom (Ctrl+0) do the same. The status bar shows the zoom while it is not 100%, and clicking it restores it; the next launch keeps it.
- View > Word Wrap (Alt+Z), as in Notepad++: long lines wrap at the window's edge instead of scrolling sideways, in every tab. Until you first toggle it, Markdown files wrap and other files don't; the next launch keeps your choice.
- Tabs move between windows, as in browsers: drag a tab out of the window and let go to open it in a window of its own there, or let go over another NotepadGo window to move it there. Drop a tab on another tab to reorder them. A tab's right-click menu has Move to New Window, and File > New Window (Ctrl+Shift+N) opens an empty one. Every window comes back at the next launch; closing one of several windows closes its tabs, asking to save unsaved changes first.
- Multiple selections, as in Sublime Text, with a new Selection menu: Quick Add Next (Ctrl+D) and Quick Skip Next (Ctrl+K, Ctrl+D), Split into Lines (Ctrl+Shift+L), Add Previous / Next Line (Ctrl+Alt+Up / Down), Expand Selection to Line (Ctrl+L), Select All Occurrences (Alt+F3), Single Selection, and Soft Undo / Redo (Ctrl+U, Ctrl+Shift+U). Alt+click adds or removes a caret, Alt+Shift+drag selects a column, and Escape goes back to one caret. The status bar counts the selections.
- Alt+Enter in the find panel (or its Find All button) selects every match and puts you back in the text, as in Sublime Text, so typing edits them all at once.

## 0.3.0

- Tabs: one window holds every open document, each in a tab with its own undo history, find panel and Markdown preview. New Tab (Ctrl+N), the + button, Close Tab (Ctrl+W), Close All Tabs (Ctrl+Shift+W), Save All (Ctrl+Alt+S), Next and Previous Tab (Ctrl+Tab, Ctrl+Shift+Tab, Ctrl+PageDown, Ctrl+PageUp). A dot marks a tab with unsaved changes; a middle click closes a tab, and its right-click menu has Close Others, Close Tabs to the Right, Close All, Copy Full Path, Copy File Name and Show in Folder.
- Session snapshot, as in Notepad++: your tabs, and whatever they hold unsaved, untitled ones included, are backed up a moment after you type. Quitting no longer asks to save: the next launch opens the same tabs, still edited. A file another program changed meanwhile comes back with the Revert / Save bar.
- Files opened while NotepadGo runs (from Explorer or the command line) open as tabs of the running window.
- Find and Replace panel at the bottom of the window, as in Sublime Text: toggles for regular expression (Alt+R), match case (Alt+C), whole word (Alt+W) and in selection, a live match count, Find / Find Prev / Find All, and Replace / Replace All (one undo step). An invalid regular expression says why.
- Regular-expression replacements take `\1` or `$1` for groups, and `\n` and `\t` for a newline and a tab.
- New Find menu: Find (Ctrl+F), Find Next (F3), Find Previous (Shift+F3), Find All (Alt+F3), Replace (Ctrl+H), Replace Next (Ctrl+Shift+H), Use Selection for Find (Ctrl+E), Find in Selection and Go to Line (Ctrl+G).

## 0.2.0

- Syntax highlighting: Markdown, and about 40 other formats such as JSON, YAML, HTML and Go, chosen by the file's name. Plain text stays plain.
- Markdown preview: View > Markdown Preview (Ctrl+Shift+V) shows the rendered document beside the text and updates as you type. Markdown files open with it.
- The editor now has line numbers, find and replace (Ctrl+F), go to line (Ctrl+G) and multiple cursors.
- The Windows icon is built into NotepadGo.exe, and the portable download is smaller.
- Built on MyGo 0.11: faster drawing, no white flash when a window opens, and better handling of files other programs change.

## 0.1.0

- The app is now called NotepadGo.
- Automatic updates: NotepadGo checks for a new version in the background after it starts, asks before downloading, installs the signed update and offers to restart. Check by hand with Help > Check for Updates.
- Added Help > About NotepadGo.
- New app identifier: window layout and the theme choice start from their defaults once.

## 0.0.5

- Added File > Line Endings (CR+LF, LF, CR) with detection on open and the line ending in the status bar.

## 0.0.4

- Earlier versions: File menu with Encoding and Reopen with Encoding.
