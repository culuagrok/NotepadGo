//! Vietnamese letters, which TeX's own fonts lack: RaTeX drops the marks of
//! some, such as ệ, and draws others in a font of the system. They are drawn
//! here from Latin Modern, the same design as KaTeX's fonts with the letters.

use std::collections::HashMap;
use std::fmt::Write;
use std::sync::{Arc, OnceLock};

use ratex_layout::FallbackGlyphMetrics;
use ratex_types::display_item::{DisplayItem, DisplayList};
use ttf_parser::{Face, OutlineBuilder};
use unicode_normalization::UnicodeNormalization;

const LETTERS: &str = "àáảãạăằắẳẵặâầấẩẫậđèéẻẽẹêềếểễệìíỉĩịòóỏõọôồốổỗộơờớởỡợùúủũụưừứửữựỳýỷỹỵ";

/// The first of the private characters that stand for the letters while RaTeX
/// lays the formula out, one for each place a letter is at.
const FIRST: u32 = 0xF0000;
const MOST: usize = 0xFFFD;

fn face(font: &str) -> &'static Face<'static> {
    static FACES: OnceLock<[Face<'static>; 4]> = OnceLock::new();
    let faces = FACES.get_or_init(|| {
        [
            &include_bytes!("../fonts/vietnamese-regular.otf")[..],
            &include_bytes!("../fonts/vietnamese-bold.otf")[..],
            &include_bytes!("../fonts/vietnamese-italic.otf")[..],
            &include_bytes!("../fonts/vietnamese-bold-italic.otf")[..],
        ]
        .map(|data| Face::parse(data, 0).expect("a font of ours"))
    });
    // KaTeX's names: Main-Bold, Main-Italic, Main-BoldItalic, Math-Italic.
    &faces[font.contains("Bold") as usize + 2 * font.contains("Italic") as usize]
}

/// The Vietnamese letters of a formula, in order.
pub struct Letters(Vec<char>);

impl Letters {
    /// Takes the letters out of tex, leaving a private character for each.
    pub fn take(tex: &str) -> (String, Letters) {
        let mut letters = Vec::new();
        let tex = tex
            .nfc()
            .map(|c| {
                let known = !c.is_ascii() && c.to_lowercase().all(|l| LETTERS.contains(l));
                if !known || letters.len() == MOST {
                    return c;
                }
                letters.push(c);
                char::from_u32(FIRST + letters.len() as u32 - 1).unwrap()
            })
            .collect();
        (tex, Letters(letters))
    }

    pub fn is_empty(&self) -> bool {
        self.0.is_empty()
    }

    fn at(&self, code: u32) -> Option<(usize, char)> {
        let i = code.checked_sub(FIRST)? as usize;
        Some((i, *self.0.get(i)?))
    }

    /// Whether code stands for a letter.
    pub fn has(&self, code: u32) -> bool {
        self.at(code).is_some()
    }

    /// Puts the letters back in a message.
    pub fn restore(&self, text: &str) -> String {
        text.chars()
            .map(|c| self.at(c as u32).map_or(c, |(_, l)| l))
            .collect()
    }

    /// The formula with a plain letter for each: e for ệ.
    pub fn plain(&self, tex: &str) -> String {
        let base = |l: char| match l {
            'đ' => 'd',
            'Đ' => 'D',
            _ => l.nfd().next().unwrap_or(l),
        };
        let mut plain = String::with_capacity(tex.len());
        let mut command = false; // within the name of one, as in \alpha
        for c in tex.chars() {
            if let Some((_, letter)) = self.at(c as u32) {
                if command {
                    plain.push(' '); // or it would be part of the name
                }
                command = false;
                plain.push(base(letter));
                continue;
            }
            command = c == '\\' && !plain.ends_with('\\') || command && c.is_ascii_alphabetic();
            plain.push(c);
        }
        plain
    }

    /// The font each letter is in. RaTeX forgets it for a character its fonts
    /// lack, so it comes from the same place of plain, the formula laid out
    /// with plain letters.
    pub fn fonts(&self, list: &DisplayList, plain: &DisplayList) -> Vec<String> {
        let mut fonts = vec![String::from("Main-Regular"); self.0.len()];
        if list.items.len() != plain.items.len() {
            return fonts;
        }
        for (item, same) in list.items.iter().zip(&plain.items) {
            if let (DisplayItem::GlyphPath { char_code, .. }, DisplayItem::GlyphPath { font, .. }) =
                (item, same)
            {
                if let Some((i, _)) = self.at(*char_code) {
                    fonts[i] = font.clone();
                }
            }
        }
        fonts
    }

    /// The sizes of the letters in fonts, for RaTeX to lay them out.
    pub fn metrics(&self, fonts: &[String]) -> Arc<HashMap<char, FallbackGlyphMetrics>> {
        let mut metrics = HashMap::new();
        for (i, (&letter, font)) in self.0.iter().zip(fonts).enumerate() {
            let face = face(font);
            let em = f64::from(face.units_per_em());
            let Some(glyph) = face.glyph_index(letter) else {
                continue;
            };
            let (top, bottom) = face
                .glyph_bounding_box(glyph)
                .map_or((0, 0), |b| (b.y_max, b.y_min));
            metrics.insert(
                char::from_u32(FIRST + i as u32).unwrap(),
                FallbackGlyphMetrics {
                    width: f64::from(face.glyph_hor_advance(glyph).unwrap_or(0)) / em,
                    height: f64::from(top.max(0)) / em,
                    depth: f64::from(-bottom.min(0)) / em,
                },
            );
        }
        Arc::new(metrics)
    }

    /// Takes the letters out of list and returns them as SVG, em units large.
    /// RaTeX would fill the parts of an outline one by one, holes too.
    pub fn draw(&self, list: &mut DisplayList, fonts: &[String], em: f64) -> String {
        let mut svg = String::new();
        list.items.retain(|item| {
            let DisplayItem::GlyphPath {
                x,
                y,
                scale,
                char_code,
                color,
                ..
            } = item
            else {
                return true;
            };
            let Some((i, letter)) = self.at(*char_code) else {
                return true;
            };
            let face = face(&fonts[i]);
            let mut outline = Outline {
                x: x * em,
                y: y * em,
                k: scale * em / f64::from(face.units_per_em()),
                d: String::new(),
            };
            if let Some(glyph) = face.glyph_index(letter) {
                face.outline_glyph(glyph, &mut outline);
            }
            let byte = |v: f32| (v.clamp(0.0, 1.0) * 255.0).round() as u8;
            let _ = write!(
                svg,
                r#"<path d="{}" fill="rgba({},{},{},{})"/>"#,
                outline.d,
                byte(color.r),
                byte(color.g),
                byte(color.b),
                color.a
            );
            false
        });
        svg
    }
}

/// Writes an outline as the data of an SVG path, y down.
struct Outline {
    x: f64,
    y: f64,
    k: f64,
    d: String,
}

impl Outline {
    fn add(&mut self, command: char, points: &[(f32, f32)]) {
        self.d.push(command);
        for (x, y) in points {
            let (x, y) = (
                self.x + f64::from(*x) * self.k,
                self.y - f64::from(*y) * self.k,
            );
            let _ = write!(self.d, "{x:.1} {y:.1} ");
        }
    }
}

impl OutlineBuilder for Outline {
    fn move_to(&mut self, x: f32, y: f32) {
        self.add('M', &[(x, y)]);
    }
    fn line_to(&mut self, x: f32, y: f32) {
        self.add('L', &[(x, y)]);
    }
    fn quad_to(&mut self, x1: f32, y1: f32, x: f32, y: f32) {
        self.add('Q', &[(x1, y1), (x, y)]);
    }
    fn curve_to(&mut self, x1: f32, y1: f32, x2: f32, y2: f32, x: f32, y: f32) {
        self.add('C', &[(x1, y1), (x2, y2), (x, y)]);
    }
    fn close(&mut self) {
        self.add('Z', &[]);
    }
}
