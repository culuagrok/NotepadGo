//! RaTeX for NotepadGo: a formula in, its SVG and size in ems out.

use ratex_layout::{layout, to_display_list, validate_layout, LayoutOptions};
use ratex_parser::parse;
use ratex_svg::{render_to_svg, SvgOptions};
use ratex_types::math_style::MathStyle;

fn draw(tex: &str, display: bool) -> Result<(String, [f64; 3]), String> {
    let nodes = parse(tex).map_err(|e| e.to_string())?;
    let style = if display { MathStyle::Display } else { MathStyle::Text };
    let b = layout(&nodes, &LayoutOptions::default().with_style(style));
    validate_layout(&b)?;
    let list = to_display_list(&b);
    let opts = SvgOptions { font_size: 1000.0, padding: 0.0, stroke_width: 40.0, embed_glyphs: true, ..Default::default() };
    Ok((render_to_svg(&list, &opts), [list.width, list.height, list.depth]))
}

/// Draws the TeX at tex. Returns 1 with the SVG in out and width, ascent and
/// depth in size, or 0 with the error in out. notepad_ratex_free frees out.
///
/// # Safety
/// tex holds len bytes; size, out and out_len can be written.
#[no_mangle]
pub unsafe extern "C" fn notepad_ratex_render(
    tex: *const u8, len: usize, display: usize, size: *mut [f64; 3], out: *mut *mut u8, out_len: *mut usize,
) -> usize {
    let bytes = std::slice::from_raw_parts(tex, len);
    let result = std::panic::catch_unwind(|| {
        let tex = std::str::from_utf8(bytes).map_err(|e| e.to_string())?;
        draw(tex, display != 0)
    })
    .unwrap_or_else(|_| Err("RaTeX failed on this formula".into()));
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

/// Allocates len bytes for the TeX, which notepad_ratex_free frees: for
/// WebAssembly, whose memory is its own.
#[no_mangle]
pub extern "C" fn notepad_ratex_alloc(len: usize) -> *mut u8 {
    Box::into_raw(vec![0u8; len].into_boxed_slice()) as *mut u8
}
