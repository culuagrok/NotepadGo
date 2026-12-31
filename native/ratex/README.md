# RaTeX for NotepadGo

A small library around [RaTeX](https://github.com/erweixin/RaTeX) 0.1.16 that
takes a formula and returns its SVG and size. NotepadGo draws formulas with it
on Windows; MathJax draws the few it can't, and all of them on macOS and Linux.
With a note of 43 formulas open, NotepadGo took 74 MB with RaTeX and 140 MB with
MathJax, which runs in a JavaScript engine.

The built library is in `internal/latex/ratex`, packed, and goes into the exe.
The app unpacks it to `%LocalAppData%\NotepadGo\ratex`, as Windows loads
libraries from files only. After changing anything here, build it again and
commit the result (it needs Rust and the Visual C++ build tools):

    .\scripts\build-ratex.ps1

## Vietnamese

KaTeX's fonts, which RaTeX draws with, lack most Vietnamese letters, and RaTeX
0.1.16 drops the marks of some, such as ệ. `src/vietnamese.rs` draws them from
the four fonts in `fonts`: Latin Modern Roman 10 cut down to these letters with
`pyftsubset`, and without its names.

## Licenses

In `licenses`: RaTeX is under the MIT License, KaTeX's fonts under the SIL Open
Font License 1.1, and Latin Modern under the GUST Font License.

## go-tex/math, for later

[go-tex/math](https://github.com/go-tex/math) draws formulas in plain Go: as
little memory as RaTeX, no library to unpack, and the same on every system. It
would suit NotepadGo better once it can do more. In 0.68.0 (December 2026):

- It fails on `\ce`, `\cancel`, `\color`, `\textcolor`, `\cfrac`, `\tag`,
  `\hline`, `align` and `\newcommand`: 11 of 62 test formulas, where RaTeX
  failed on 1.
- It draws `\overbrace` and `\underbrace` as flat lines and doesn't stretch
  `\widehat` and `\widetilde`, without an error, so MathJax can't step in.
- Its default font, STIX Two, sets small fractions wider apart than MathJax.

The trial, with code to compare the engines side by side, is commit 42df4e6.
