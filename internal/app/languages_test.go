package app

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui/editor"
)

var kindNames = map[editor.TokenKind]string{
	editor.TokenKeyword: "key", editor.TokenType: "type", editor.TokenFunction: "func", editor.TokenProperty: "prop",
	editor.TokenConstant: "const", editor.TokenNumber: "num", editor.TokenString: "str", editor.TokenEscape: "esc",
	editor.TokenComment: "com", editor.TokenAttribute: "attr", editor.TokenMeta: "meta",
}

// showTokens returns text with its colored tokens marked, as «key if».
// Operators, punctuation and plain words stay as they are.
func showTokens(path, text string) string {
	var out strings.Builder
	var state uint64
	for i, line := range strings.Split(text, "\n") {
		if i > 0 {
			out.WriteByte('\n')
		}
		var toks []editor.Token
		toks, state = languageFor(path).Tokenizer.Tokenize(line, state, nil)
		start := 0
		for _, t := range toks {
			if name := kindNames[t.Kind]; name != "" {
				out.WriteString("«" + name + " " + line[start:t.End] + "»")
			} else {
				out.WriteString(line[start:t.End])
			}
			start = t.End
		}
	}
	return out.String()
}

func TestScriptColors(t *testing.T) {
	for _, c := range []struct{ path, text, want string }{
		{"x.ps1", `#Requires -Version 7
<# block
 still #> using namespace System.IO
[CmdletBinding()]
param([Parameter(Mandatory = $true)][string[]]$Path, [int]$Max = 10MB)
function Get-Thing { Get-ChildItem -Path $env:TEMP -Recurse | Where-Object { $_.Length -gt 1.5kb -and $_.Name -notlike '*.log' } }
$text = "Year $((Get-Date).Year) of $($a["x"]) ` + "`" + `$5 ${my var}"
$json = @"
{ "@type": "$name", 'x': 1 }
"@ | ConvertTo-Json -Depth 3
if ($x -eq $null) { return } elseif (-not $y) { throw 'it''s' } else { .\run.ps1 @args }
foreach ($i in 1..10) { [Math]::Round($i, 2); $i.ToString('N') }
$h = @{ Name = 'a'; Size = 0x1F }
git commit -m "x" --amend # done
Write-Host C# if in the end
class Dog : Animal { [int] Bark([string]$s) { return $s - 1 } }`, `«com #Requires -Version 7»
«com <# block»
«com  still #>» «key using» «key namespace» «type System.IO»
[«meta CmdletBinding»()]
«key param»([«meta Parameter»(«prop Mandatory» = «const $true»)][«type string»[]]«prop $Path», [«type int»]«prop $Max» = «num 10MB»)
«key function» «func Get-Thing» { «func Get-ChildItem» «attr -Path» «prop $env:TEMP» «attr -Recurse» | «func Where-Object» { «prop $_».Length -gt «num 1.5kb» -and «prop $_».Name -notlike «str '*.log'» } }
«prop $text» = «str "Year »«esc $(»(«func Get-Date»).Year«esc )»«str  of »«esc $(»«prop $a»[«str "x"»]«esc )»«str  »«esc ` + "`" + `$»«str 5 »«prop ${my var}»«str "»
«prop $json» = «str @"»
«str { "@type": "»«prop $name»«str ", 'x': 1 }»
«str "@» | «func ConvertTo-Json» «attr -Depth» «num 3»
«key if» («prop $x» -eq «const $null») { «key return» } «key elseif» (-not «prop $y») { «key throw» «str 'it''s'» } «key else» { «func .\run.ps1» «prop @args» }
«key foreach» («prop $i» «key in» «num 1»..«num 10») { [«type Math»]::«func Round»(«prop $i», «num 2»); «prop $i».«func ToString»(«str 'N'») }
«prop $h» = @{ «prop Name» = «str 'a'»; «prop Size» = «num 0x1F» }
«func git» commit «attr -m» «str "x"» «attr --amend» «com # done»
«func Write-Host» C# if in the end
«key class» «type Dog» : Animal { [«type int»] «func Bark»([«type string»]«prop $s») { «key return» «prop $s» - «num 1» } }`},
		{"x.bat", `@echo off
rem a comment if
:: another
setlocal EnableDelayedExpansion
set "NAME=John %USER%"
set /a count+=1
set PATH=%PATH%;C:\bin if
:start
if not exist "%~dp0out" mkdir out
if /i "%1"=="help" goto usage
if %count% geq 10 (echo Do it if (you) can) else (echo no)
for /f "tokens=1,2 delims=," %%a in ('dir /b') do echo %%a %%~nxb !count!
copy /y a.txt b.txt >nul 2>&1 && echo 100%% done & call :sub arg 5
cd..
echo one ^
if two
goto :eof`, `@«func echo» «const off»
«com rem a comment if»
«com :: another»
«key setlocal» EnableDelayedExpansion
«key set» «str "»«prop NAME»=«str John »«prop %USER%»«str "»
«key set» «attr /a» «prop count»+=«num 1»
«key set» «prop PATH»=«prop %PATH%»;C:\bin if
«func :start»
«key if» «key not» «key exist» «str "»«prop %~dp0»«str out"» «func mkdir» out
«key if» «attr /i» «str "»«prop %1»«str "»==«str "help"» «key goto» «func usage»
«key if» «prop %count%» «key geq» «num 10» («func echo» Do it if (you) can) «key else» («func echo» no)
«key for» «attr /f» «str "tokens=1,2 delims=,"» «prop %%a» «key in» ('dir «attr /b'») «key do» «func echo» «prop %%a» «prop %%~nxb» «prop !count!»
«func copy» «attr /y» a.txt b.txt >«const nul» «num 2»>&1 && «func echo» 100«esc %%» done & «key call» «func :sub» arg «num 5»
«func cd»..
«func echo» one «esc ^»
if two
«key goto» «func :eof»`},
		{"x.ini", `; comment
[Section One]
Name = It's #1; ok ; note
Color=#ff0000
Path="C:\a ; b" ; c
On=true
N=42
plain line`, `«com ; comment»
«type [Section One]»
«prop Name» = It's #1; ok «com ; note»
«prop Color»=#ff0000
«prop Path»=«str "C:\a ; b"» «com ; c»
«prop On»=«const true»
«prop N»=«num 42»
plain line`},
		{"x.ahk", `#Requires AutoHotkey v2.0
; comment
#HotIf WinActive("ahk_exe code.exe")
^!s::Send "Hi` + "`" + `n{Enter}" ; go
#n::Run "notepad.exe"
~LButton & a up::return
::btw::by the way
:X:run::MsgBox("x")
MsgBox, Hello %name%, if it's you
/* block
 if */
class Foo extends Bar {
  static Go(x := 0x10) {
    if (x > 5 and !this.done)
      MsgBox 'a;b' . A_Now
    else Sleep 100
    return {key: true, b: arr[1]}
  }
}
text := "
(
 if raw "quoted"
)" . more
start:
x := y ? "don't" : z
don't
Loop Files, "*.txt"
Reload`, `«meta #Requires» AutoHotkey v2.0
«com ; comment»
«meta #HotIf» «func WinActive»(«str "ahk_exe code.exe"»)
«meta ^!s::»«func Send» «str "Hi»«esc ` + "`" + `n»«str {Enter}"» «com ; go»
«meta #n::»«func Run» «str "notepad.exe"»
«meta ~LButton & a up::»«key return»
«meta ::btw::»«str by the way»
«meta :X:run::»«func MsgBox»(«str "x"»)
«func MsgBox», Hello «prop %name%», if it's you
«com /* block»
«com  if */»
«key class» «type Foo» «key extends» «type Bar» {
  «key static» «func Go»(x := «num 0x10») {
    «key if» (x > «num 5» «key and» !«key this».done)
      «func MsgBox» «str 'a;b'» . «const A_Now»
    «key else» «func Sleep» «num 100»
    «key return» {«prop key»: «const true», «prop b»: arr[«num 1»]}
  }
}
text := «str "»
(
«str  if raw "quoted"»
)«str "» . more
«func start:»
x := y ? «str "don't"» : z
don't
«key Loop» Files, «str "*.txt"»
«func Reload»`},
	} {
		got, want := strings.Split(showTokens(c.path, c.text), "\n"), strings.Split(c.want, "\n")
		if len(got) != len(want) {
			t.Fatalf("%s: %d lines, want %d", c.path, len(got), len(want))
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s line %d:\n got %s\nwant %s", c.path, i+1, got[i], want[i])
			}
		}
	}
}

func TestScriptLanguage(t *testing.T) {
	for path, want := range map[string]string{
		`C:\x\Build.PS1`: "PowerShell", "a.psm1": "PowerShell", "a.psd1": "PowerShell",
		"run.bat": "Batch", "run.CMD": "Batch", "desktop.ini": "INI", "driver.inf": "INI",
		"keys.ahk": "AutoHotkey", "keys.ah2": "AutoHotkey", "Cargo.toml": "TOML", "main.go": "Go",
	} {
		if l := languageFor(path); l == nil || l.Name != want || l != languageFor(path) {
			t.Errorf("languageFor(%q) = %v, want %s", path, l, want)
		}
	}
}

// Every line is split whole, at characters, whatever it holds.
func TestScriptTokensCoverLines(t *testing.T) {
	parts := strings.Fields("\" ' ` $ $( ( ) { } [ ] @\" \"@ @' <# #> /* */ # ; : :: = == - -eq % %a% %%a ! ^ & | < > . \\ / if in do for set echo rem call goto class a-b é 漢 1.5 0x ,")
	parts = append(parts, " ", "  ", "\t")
	r := rand.New(rand.NewPCG(1, 2))
	for _, path := range []string{"a.ps1", "a.bat", "a.ini", "a.ahk"} {
		var state uint64
		for range 20000 {
			var b strings.Builder
			for range r.IntN(12) {
				b.WriteString(parts[r.IntN(len(parts))])
			}
			line, was := b.String(), state
			before := []editor.Token{{End: 99}}
			var toks []editor.Token
			toks, state = languageFor(path).Tokenizer.Tokenize(line, was, before)
			if toks[0] != before[0] {
				t.Fatalf("%s: %q in state %#x changed the tokens before it", path, line, was)
			}
			end := 0
			for _, k := range toks[1:] {
				if k.End <= end || k.End > len(line) || k.End < len(line) && !utf8.RuneStart(line[k.End]) {
					t.Fatalf("%s: %q in state %#x: a token from %d to %d", path, line, was, end, k.End)
				}
				end = k.End
			}
			if end != len(line) {
				t.Fatalf("%s: %q in state %#x: tokens end at %d of %d", path, line, was, end, len(line))
			}
		}
	}
}
