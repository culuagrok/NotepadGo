//! RaTeX for NotepadGo: a formula in, its SVG and size in ems out.

mod vietnamese;

use ratex_font::{font_and_metric_for_mathematical_alphanumeric, get_char_metrics, FontId};
use ratex_layout::{layout_with_fallback_metrics, to_display_list, validate_layout, LayoutOptions};
use ratex_parser::{parse, ParseNode};
use ratex_svg::{render_to_svg, SvgOptions};
use ratex_types::color::Color;
use ratex_types::display_item::{DisplayItem, DisplayList};
use ratex_types::math_style::MathStyle;
use vietnamese::Letters;

/// The units of an em in the SVG.
const EM: f64 = 1000.0;

/// The color formulas are laid out in, to tell what has the color of the text
/// around it from what the formula itself makes black.
const INK: Color = Color::rgb(1.0 / 255.0, 2.0 / 255.0, 3.0 / 255.0);
const INK_SVG: &str = "rgba(1,2,3,1)";

/// Leaves out the numbers of equations: each formula would start at (1).
fn unnumbered(tex: &str) -> String {
    let mut tex = tex.to_string();
    for env in ["equation", "align", "gather", "alignat"] {
        for at in ["begin", "end"] {
            tex = tex.replace(&format!("\\{at}{{{env}}}"), &format!("\\{at}{{{env}*}}"));
        }
    }
    tex
}

/// Finds a character in list that KaTeX's fonts lack. RaTeX takes it from a
/// font of the system, whose size it guesses, and cuts off what is larger.
fn foreign(list: &DisplayList, letters: &Letters) -> Option<char> {
    list.items.iter().find_map(|item| {
        let DisplayItem::GlyphPath {
            font, char_code, ..
        } = item
        else {
            return None;
        };
        let known = letters.has(*char_code)
            || font_and_metric_for_mathematical_alphanumeric(*char_code).is_some()
            || FontId::parse(font).is_some_and(|f| get_char_metrics(f, *char_code).is_some());
        if known {
            None
        } else {
            char::from_u32(*char_code)
        }
    })
}

fn draw(tex: &str, display: bool) -> Result<(String, [f64; 3]), String> {
    let (tex, letters) = Letters::take(&unnumbered(tex));
    if !letters.is_empty() && tex.contains("\\operatorname") {
        return Err("RaTeX does not measure Vietnamese letters in \\operatorname".into());
    }
    let style = if display {
        MathStyle::Display
    } else {
        MathStyle::Text
    };
    let options = LayoutOptions::default().with_style(style).with_color(INK);
    let lay = |nodes: &[ParseNode], fonts: &[String]| {
        let b = layout_with_fallback_metrics(nodes, &options, letters.metrics(fonts));
        validate_layout(&b)?;
        Ok::<_, String>(to_display_list(&b))
    };
    let nodes = parse(&tex).map_err(|e| letters.restore(&e.to_string()))?;
    let mut list = lay(&nodes, &[])?;
    if let Some(c) = foreign(&list, &letters) {
        return Err(format!("no font for {c}"));
    }
    let mut drawn = String::new();
    if !letters.is_empty() {
        let plain = parse(&letters.plain(&tex))
            .map_err(|e| e.to_string())
            .and_then(|nodes| lay(&nodes, &[]))
            .unwrap_or_default();
        let fonts = letters.fonts(&list, &plain);
        list = lay(&nodes, &fonts)?;
        drawn = letters.draw(&mut list, &fonts, EM);
    }
    let opts = SvgOptions {
        font_size: EM,
        padding: 0.0,
        stroke_width: 40.0,
        embed_glyphs: true,
        ..Default::default()
    };
    let mut svg = render_to_svg(&list, &opts);
    if !drawn.is_empty() {
        let end = svg.rfind("</svg>").ok_or("RaTeX made no picture")?;
        svg.insert_str(end, &drawn);
    }
    let svg = svg.replace(INK_SVG, "currentColor");
    Ok((svg, [list.width, list.height, list.depth]))
}

/// How much stack a formula may take. RaTeX recurses deeper than the small
/// stacks of Go's threads allow, and running out of stack ends the app.
const STACK: usize = 64 << 20;

/// Draws the TeX at tex. Returns 1 with the SVG in out and width, ascent and
/// depth in size, or 0 with the error in out. notepad_ratex_free frees out.
///
/// # Safety
/// tex holds len bytes; size, out and out_len can be written.
#[no_mangle]
pub unsafe extern "C" fn notepad_ratex_render(
    tex: *const u8,
    len: usize,
    display: usize,
    size: *mut [f64; 3],
    out: *mut *mut u8,
    out_len: *mut usize,
) -> usize {
    let bytes = std::slice::from_raw_parts(tex, len);
    let result = std::str::from_utf8(bytes)
        .map_err(|e| e.to_string())
        .and_then(|tex| {
            std::thread::scope(|s| {
                let thread = std::thread::Builder::new()
                    .stack_size(STACK)
                    .spawn_scoped(s, || draw(tex, display != 0));
                match thread.map(|t| t.join()) {
                    Ok(Ok(result)) => result,
                    Ok(Err(_)) => Err("RaTeX failed on this formula".into()),
                    Err(e) => Err(e.to_string()),
                }
            })
        });
    let (text, ok) = match result {
        Ok((svg, s)) => {
            *size = s;
            (svg, 1)
        }
        Err(e) => (e, 0),
    };
    let b = text.into_bytes().into_boxed_slice();
    *out_len = b.len();
    *out = Box::into_raw(b) as *mut u8;
    ok
}

/// Frees what notepad_ratex_render returned.
///
/// # Safety
/// p and len are those it gave, once.
#[no_mangle]
pub unsafe extern "C" fn notepad_ratex_free(p: *mut u8, len: usize) {
    if !p.is_null() {
        drop(Box::from_raw(std::ptr::slice_from_raw_parts_mut(p, len)));
    }
}
