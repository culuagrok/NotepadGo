# NotepadGo live preview test

Open this file in NotepadGo and press **Ctrl+Shift+V** to turn the live preview on or off. Move the caret onto any line to see its Markdown; click a table, picture, rule or diagram to edit it.

## Headings

# Heading 1
## Heading 2
### Heading 3
#### Heading 4
##### Heading 5
###### Heading 6

Setext heading 1
================

Setext heading 2
----------------

## Inline formatting

Plain text with **bold**, __bold with underscores__, *italic*, _italic with underscores_, ***bold and italic***, ~~strikethrough~~ and `inline code`.

Nested: **bold with *italic* inside** and *italic with **bold** inside*, and a `code span with **stars** that stay`.

Double backticks: `` code with a ` backtick ``.

Not emphasis: 2 * 3 * 4 = 24, snake_case_name, a lone * star, and escaped \*stars\* and \_underscores\_.

Hard line break with two spaces at the end of this line  
and this is the next line of the same paragraph.

## Links

An [inline link](https://pele.run), one [with a title](https://github.com/egoist/mygo "MyGo on GitHub"), a [reference link][mygo], a [collapsed reference][], and a [shortcut reference].

Autolinks: <https://example.com>, https://example.org and www.example.net.

Link with **bold text**: [**Pele** renders *Mermaid*](https://pele.run/api).

[mygo]: https://github.com/egoist/mygo
[collapsed reference]: https://example.com/collapsed
[shortcut reference]: https://example.com/shortcut

## Pictures

A picture alone in its paragraph is drawn in place of its source:

![NotepadGo screenshot](screenshot.png)

Two pictures side by side:

![Icon](../assets/icon.png) ![Icon again](../assets/icon.png)

A picture inside a sentence stays as text: here is ![the icon](../assets/icon.png) in a line.

A missing picture shows its description:

![This file does not exist](missing.png)

## Lists

- First bullet
- Second bullet with **bold**
  - Nested bullet
    - Deeper bullet
- Third bullet

* Star bullets
* work too

+ Plus bullets
+ as well

1. First numbered item
2. Second numbered item
   1. Nested numbered item
   2. Another one
3. Third numbered item

1) Parenthesis numbers
2) also work

- A loose list item

- With blank lines between items

  And a second paragraph inside the item.

## Tasks

- [ ] Click this box to tick it
- [x] This one is done
- [ ] A task with **bold**, *italic* and `code`
  - [ ] A nested task
  - [x] A nested task that is done
- A plain bullet between tasks
* [ ] A task with a star bullet

## Quotes

> A simple quote.

> A quote over
> several lines, with **bold** and a [link](https://example.com).
>
> And a second paragraph.

> Outer quote
>> Nested quote
>>> Third level

> - A list inside a quote
> - [ ] A task inside a quote
> 1. A numbered item inside a quote

> [!NOTE]
> A GitHub alert: note.

> [!WARNING]
> A GitHub alert: warning.

## Rules

Above a rule made of dashes.

---

Above a rule made of stars.

***

Above a rule made of underscores.

___

## Tables

| Left | Center | Right |
|:-----|:------:|------:|
| a | b | c |
| **bold** | *italic* | `code` |
| [link](https://example.com) | ~~struck~~ | 1,234.56 |

| Name | Language | Stars |
| --- | --- | --- |
| NotepadGo | Go | ⭐⭐⭐ |
| Pele | TypeScript | ⭐⭐⭐⭐ |
| A long cell that goes on and on to test how the table handles wide content | x | y |

## Code

```go
package main

import "fmt"

func main() {
	// A comment with **stars** that stay as they are
	fmt.Println("Hello, NotepadGo!")
}
```

```json
{
  "name": "NotepadGo",
  "features": ["tabs", "sticky notes", "live preview"],
  "mermaid": true
}
```

```python
def greet(name: str) -> str:
    return f"Hello, {name}!"
```

```
A fence without a language.
# Not a heading, - not a bullet, **not bold**
```

~~~js
// A fence made of tildes
console.log("tildes");
~~~

    Indented code: four spaces.
    It stays as typed.

## Peak and off-peak hours

```peak-hours
Mon-Fri UTC: 01:00-04:00, 06:00-10:00
Off-peak: 50%
Holidays: CN
```

## Mermaid diagrams

### Flowchart

```mermaid
flowchart LR
  A[Write Markdown] --> B{Live preview on?}
  B -->|yes| C[See it rendered]
  B -->|no| D[See the source]
  C --> E((Done))
  D --> E
```

### Top-down flowchart with shapes

```mermaid
flowchart TD
  start([Start]) --> input[/Read file/]
  input --> parse[[Parse Markdown]]
  parse --> check{Valid?}
  check -->|yes| render[(Render)]
  check -->|no| error>Show error]
  render --> finish([End])
  error --> finish
```

### Sequence diagram

```mermaid
sequenceDiagram
  participant U as User
  participant E as Editor
  participant P as Pele
  U->>E: Type a mermaid block
  E->>P: render(source)
  P-->>E: SVG
  E-->>U: Show the diagram
  Note over E,P: Drawn off the main thread
```

### Class diagram

```mermaid
classDiagram
  class Note {
    +string path
    +string text
    +bool preview
    +togglePreview()
  }
  class Workspace {
    +[]Note notes
    +newTab()
  }
  Workspace "1" --> "*" Note : holds
```

### State diagram

```mermaid
stateDiagram-v2
  [*] --> Source
  Source --> Rendered : caret leaves the line
  Rendered --> Source : caret enters the line
  Rendered --> [*]
```

### Entity relationship

```mermaid
erDiagram
  WINDOW ||--o{ TAB : contains
  TAB ||--|| NOTE : shows
  NOTE }o--o{ FILE : saves
```

### Pie chart

```mermaid
pie title Time spent
  "Writing" : 55
  "Editing" : 30
  "Drawing diagrams" : 15
```

### Gantt chart

```mermaid
gantt
  title Release plan
  dateFormat YYYY-MM-DD
  section Build
  Live preview   :done, a1, 2026-12-01, 5d
  Mermaid        :active, a2, after a1, 3d
  section Ship
  Test build     :a3, after a2, 2d
  Release        :milestone, after a3, 0d
```

### Mind map

```mermaid
mindmap
  root((NotepadGo))
    Editing
      Tabs
      Multiple selections
    Markdown
      Live preview
      Mermaid
    Notes
      Sticky notes
      Colors
```

### Git graph

```mermaid
gitGraph
  commit
  branch live-preview
  checkout live-preview
  commit
  commit
  checkout main
  merge live-preview
  commit
```

### Timeline

```mermaid
timeline
  title NotepadGo
  0.5 : MyGo 1.0
  0.6 : Themes : Sticky notes
  0.7 : Live preview : Mermaid
```

### A broken diagram shows its error

```mermaid
flowchart LR
  A --> 
  this is not valid ]]]
```

## Math, footnotes and HTML

Inline math: \(E = mc^2\), and display math:

$$
\int_0^1 x^2 \, dx = \frac{1}{3}
$$

A sentence with a footnote.[^1] And another one.[^note]

[^1]: The first footnote.
[^note]: A named footnote with **bold**.

Inline HTML: <b>bold</b>, <i>italic</i>, <kbd>Ctrl</kbd>+<kbd>Shift</kbd>+<kbd>V</kbd>, H<sub>2</sub>O and x<sup>2</sup>.

<details>
<summary>An HTML block</summary>

Its content.

</details>

## Long lines, other scripts and emoji

This is a very long line to test word wrap in the live preview: Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.

Tiếng Việt: **Xin chào**, đây là *ghi chú* với `mã`.

中文：**结论。**后文，以及*斜体*。

日本語：**太字**と*斜体*。

Emoji: 🚀 ✅ 📝 🎉

## Edge cases

**Unclosed bold at the end of a line

*Unclosed italic

[Unclosed link text

# Heading with **bold** and `code` and a [link](https://example.com)

- **Bullet starting with bold**
- [A bullet that is a link](https://example.com)

Last line without a newline at the end.
