// Narrow C ABI for Go. Application state and layout stay in Go.
#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif

typedef struct tc_surface tc_surface;
typedef struct { float x, y; } tc_vec;

// Paint roles outside the literal 24-bit RGB range. Task colors stay literal.
enum tc_paint {
    TC_NO_COLOR = 0x01000000,
    TC_PANEL, TC_INK, TC_TEXT, TC_MUTED, TC_FAINT,
    TC_BORDER, TC_LIGHT_BORDER, TC_DIVIDER, TC_FILL,
    TC_ACCENT, TC_ACCENT_TEXT, TC_ACCENT_SOFT, TC_ACCENT_EDGE, TC_ACCENT_FILL, TC_ON_ACCENT,
    TC_SUCCESS, TC_SUCCESS_SOFT, TC_SUCCESS_EDGE, TC_DANGER, TC_DANGER_SOFT, TC_DANGER_EDGE,
    TC_TITLE_BAR, TC_TITLE_INK, TC_FIELD, TC_FOCUS, TC_TODAY, TC_OVERDUE,
    TC_HOLIDAY, TC_HOLIDAY_SOFT, TC_HOLIDAY_EDGE, TC_WORKDAY_INK, TC_WORKDAY_SOFT, TC_WORKDAY_EDGE,
    TC_PAINT_END
};

typedef struct {
    uint32_t paint[TC_PAINT_END - TC_PANEL];
    uint32_t canvas, popup, field_ink, field_selection, pressed;
    uint32_t accent_hover, accent_pressed;
    uint32_t danger_fill, on_danger, danger_hover, danger_pressed;
    uint32_t scrollbar, scrollbar_hover, scrollbar_active;
} tc_palette;

enum tc_font_style {
    TC_FONT_SYSTEM, TC_FONT_YAHEI, TC_FONT_YAHEI_BOLD, TC_FONT_DENGXIAN, TC_FONT_SIMSUN, TC_FONT_COUNT
};
int tc_font_available(int font);
tc_surface* tc_create(uintptr_t window, int eager_renderer, int32_t* error);
void tc_destroy(tc_surface*);
void tc_release_renderer(tc_surface*);
intptr_t tc_message(tc_surface*, uint32_t message, uintptr_t w, uintptr_t l);
// 1 for a new frame, 0 for a hidden/empty window, negative HRESULT on failure.
int32_t tc_begin_frame(tc_surface*, int dark, int font, float scale, const tc_palette* colors);
int32_t tc_end_frame(tc_surface*);
// Offscreen export frame: renders into an internal texture instead of the
// swapchain. width/height are physical pixels. tc_export_end returns a
// malloc'd, tightly packed top-down RGBA buffer (free with free()).
int32_t tc_export_begin(tc_surface*, int dark, int font, float scale, const tc_palette* colors, int width, int height);
int32_t tc_export_end(tc_surface*, int width, int height, unsigned char** pixels);

void tc_root(void);
void tc_end_root(void);
tc_vec tc_mouse_pos(void);
float tc_mouse_click_slop(void);
int tc_mouse_down(void);
int tc_modal(const char* id, tc_vec size);
int tc_modal_backdrop_clicked(void);
int tc_modal_escape(void);
void tc_end_modal(void);
void tc_close_popup(void);
void tc_clear_active(void);
int tc_child(const char* id, tc_vec size, int flags);
void tc_end_child(void);
void tc_set_next_scroll(tc_vec offset);
void tc_set_next_content_size(tc_vec size);
void tc_set_scroll_x(float offset);
void tc_set_scroll_y(float offset);
tc_vec tc_scroll(void);
tc_vec tc_viewport(void);
float tc_scrollbar_size(void);
int tc_quantized_pixels(float logical);
void tc_content(tc_vec size);
void tc_mark_pointer_canceled(void);
void tc_clear_pointer_canceled(void);
int tc_pointer_canceled(void);
void tc_push_clip_rect(tc_vec min, tc_vec max);
void tc_pop_clip_rect(void);
tc_vec tc_available(void);
tc_vec tc_cursor(void);
void tc_place(tc_vec position);
void tc_space(float height);
void tc_same_line(void);
void tc_separator(void);
void tc_push_id(const char* id);
void tc_pop_id(void);
void tc_text(const char* text, int kind, int wrap);
float tc_text_width(const char* text);
tc_vec tc_text_size(const char* text, float font_size);
void tc_tip(const char* text);
int tc_button(const char* label, float width, int kind);
enum tc_icon { TC_ICON_ADD, TC_ICON_SETTINGS, TC_ICON_INFO, TC_ICON_BELL };
int tc_icon_button(const char* label, int icon);
int tc_icon_button_badge(const char* label, int icon, const char* badge);
void tc_disabled(int disabled);
void tc_end_disabled(void);
int tc_combo(const char* id, const char* preview, float width);
void tc_end_combo(void);
int tc_option(const char* label, int selected);
int tc_check(const char* label, int* checked);
char* tc_input(const char* id, const char* hint, const char* value, tc_vec size, int flags, int* submitted);
char* tc_password_input(const char* id, const char* value, tc_vec size, int revealed, const char* tip, int* toggled);
float tc_text_lines_height(const char* text, float width);
int tc_color_popup(const char* id, const char* label, uint32_t rgb, float width, float desired_height);
void tc_end_color_popup(void);
int tc_color_swatch(const char* id, uint32_t rgb, float size, int selected);
int tc_color_gradient(const char* id, uint32_t* rgb, float width);
uint32_t tc_resolve_paint(uint32_t paint);
void tc_focus_next(int show_cursor);
int tc_key(int key);
int tc_input_active(void);
unsigned tc_hit(const char* id, tc_vec size);
int tc_left_press_count(void);
float tc_page_wheel(void);
typedef struct { tc_vec delta, step; int ctrl, shift; } tc_wheel_input;
tc_wheel_input tc_timeline_wheel_input(tc_vec min, tc_vec max, tc_vec viewport);
float tc_picker_input(int* key_step);
int tc_click_area(const char* id, tc_vec min, tc_vec max);
enum tc_drag_kind { TC_DRAG_TASK, TC_DRAG_CATEGORY };
int tc_drag_source(int kind, const char* preview);
int tc_drag_handle(const char* id, tc_vec size, int kind, const char* preview);
int tc_drag_active(void);
int tc_drop_target(int kind, const char* id, tc_vec min, tc_vec max);
void tc_drag_scroll_x(float margin, float speed);
void tc_box(tc_vec min, tc_vec max, uint32_t fill, uint32_t border, float rounding);
void tc_rule(tc_vec min, tc_vec max, uint32_t color);
void tc_text_at(tc_vec min, tc_vec max, const char* text, uint32_t color, float font_size, float align, int strike);
float tc_wrapped_text_height(const char* text, float width, float font_size);
void tc_wrapped_text_at(tc_vec min, tc_vec max, const char* text, uint32_t color, float font_size);

#ifdef __cplusplus
} // extern "C"
#endif
