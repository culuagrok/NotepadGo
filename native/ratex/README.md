# RaTeX for NotepadGo (trial)

Wraps [RaTeX](https://github.com/erweixin/RaTeX) v0.1.16 (MIT) as a library that
takes a formula and gives its SVG and size.

    cargo build --release

Put `target/release/notepad_ratex.dll` beside `NotepadGo.exe`. Without it,
NotepadGo draws formulas with MathJax. `NOTEPAD_MATH` chooses the engines, in
order: `ratex`, `gotex`, `ratexwasm`, `mathjax`.

To compare the engines, set `NOTEPAD_RATEX` to the DLL's path and
`NOTEPAD_MATH_SHEETS` to a folder for the pictures, then run
`go test ./internal/latex -run TestCompareEngines -v`.
