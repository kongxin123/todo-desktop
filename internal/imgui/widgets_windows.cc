#include "bridge.h"
#include "imgui.h"
#include "imgui_internal.h"
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <string>
#include <unordered_set>

constexpr ImVec4 transparent(0, 0, 0, 0);

// The Win32 surface owns a copy of the resolved palette for its context.
static const tc_palette& palette() {
    return *static_cast<const tc_palette*>(ImGui::GetIO().UserData);
}
uint32_t tc_resolve_paint(uint32_t paint) {
    return paint >= TC_PANEL && paint < TC_PAINT_END ? palette().paint[paint - TC_PANEL] : paint;
}
static ImU32 color(uint32_t paint) {
    const uint32_t rgb = tc_resolve_paint(paint);
    return IM_COL32((rgb >> 16) & 255, (rgb >> 8) & 255, rgb & 255, 255);
}
static ImVec4 rgba(uint32_t rgb) { return ImGui::ColorConvertU32ToFloat4(color(rgb)); }
static float scale() { return ImGui::GetStyle().FontScaleDpi; }
static ImVec2 vec(tc_vec p) { const float s = scale(); return {p.x*s, p.y*s}; }
static tc_vec logical(ImVec2 p) { const float s = scale(); return {p.x/s, p.y/s}; }

void tc_theme(bool dark) {
    const auto& p = palette();
    auto& t = ImGui::GetStyle();
    if (dark) ImGui::StyleColorsDark(&t);
    else ImGui::StyleColorsLight(&t);
    const auto set = [&](ImGuiCol idx, uint32_t rgb) { t.Colors[idx] = rgba(rgb); };
    set(ImGuiCol_Text, TC_TEXT); set(ImGuiCol_TextDisabled, TC_MUTED);
    set(ImGuiCol_WindowBg, p.canvas); set(ImGuiCol_PopupBg, p.popup);
    t.Colors[ImGuiCol_ChildBg] = transparent;
    set(ImGuiCol_Border, TC_BORDER);
    set(ImGuiCol_FrameBg, TC_FIELD); set(ImGuiCol_FrameBgHovered, TC_FIELD); set(ImGuiCol_FrameBgActive, TC_FIELD);
    set(ImGuiCol_Button, TC_PANEL); set(ImGuiCol_ButtonHovered, TC_FILL); set(ImGuiCol_ButtonActive, p.pressed);
    set(ImGuiCol_Header, TC_ACCENT_SOFT); set(ImGuiCol_HeaderHovered, TC_FILL); set(ImGuiCol_HeaderActive, p.pressed);
    set(ImGuiCol_Separator, TC_DIVIDER);
    t.Colors[ImGuiCol_ScrollbarBg] = transparent;
    set(ImGuiCol_ScrollbarGrab, p.scrollbar); set(ImGuiCol_ScrollbarGrabHovered, p.scrollbar_hover); set(ImGuiCol_ScrollbarGrabActive, p.scrollbar_active);
    set(ImGuiCol_CheckMark, TC_ACCENT); set(ImGuiCol_TextSelectedBg, p.field_selection); set(ImGuiCol_NavCursor, TC_FOCUS);
    set(ImGuiCol_SliderGrab, TC_ACCENT); set(ImGuiCol_SliderGrabActive, TC_ACCENT_TEXT);
    set(ImGuiCol_InputTextCursor, p.field_ink);
    t.Colors[ImGuiCol_ModalWindowDimBg] = ImVec4(0, 0, 0, dark ? .65f : .50f);
}

ImVec4 tc_canvas_color() { return ImGui::GetStyle().Colors[ImGuiCol_WindowBg]; }

void tc_style(float s) {
    auto& t = ImGui::GetStyle();
    // Rebuild from logical dimensions so changing size never compounds scaling.
    t = ImGuiStyle{};
    t.FontSizeBase = 14;
    t.FontScaleDpi = s;
    t.WindowPadding = {16, 16};
    t.FramePadding = {12, 9};
    t.ItemSpacing = {8, 8};
    t.ItemInnerSpacing = {8, 4};
    t.WindowRounding = t.FrameRounding = t.ChildRounding = t.PopupRounding = t.GrabRounding = 4;
    t.WindowBorderSize = 0;
    t.FrameBorderSize = t.ChildBorderSize = t.PopupBorderSize = 1;
    t.ScrollbarSize = 8;
    t.ScrollbarRounding = 4;
    t.GrabMinSize = 14;
    t.ScaleAllSizes(s);
}

void tc_root() {
    ImGui::SetNextWindowPos({0, 0});
    ImGui::SetNextWindowSize(ImGui::GetIO().DisplaySize);
    ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0));
    ImGui::Begin("##desktop", nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove |
        ImGuiWindowFlags_NoSavedSettings | ImGuiWindowFlags_NoScrollbar | ImGuiWindowFlags_NoScrollWithMouse);
    ImGui::PopStyleVar();
}
void tc_end_root() { ImGui::End(); }

tc_vec tc_mouse_pos() {
    return logical(ImGui::GetIO().MousePos);
}
// Use the same logical coordinates as widgets at every DPI/font scale.
float tc_mouse_click_slop() { return ImGui::GetIO().MouseDoubleClickMaxDist / scale(); }
// Whether the left button is held, for drags that run outside any item.
int tc_mouse_down() { return ImGui::IsMouseDown(ImGuiMouseButton_Left) ? 1 : 0; }

// ImGui may dismiss a non-modal popup in NewFrame, before the enclosing
// dialog draws. The same Escape must not also discard that dialog's draft.
static thread_local bool modal_child_was_open;
void tc_widgets_before_frame() {
    // Font size belongs to appearance settings. In particular, Ctrl+wheel in
    // the timeline changes date geometry, never ImGui's legacy window scale.
    ImGui::GetIO().FontAllowUserScaling = false;
    const auto& stack = ImGui::GetCurrentContext()->OpenPopupStack;
    modal_child_was_open = stack.Size > 1;
}
int tc_modal_escape() {
    return !modal_child_was_open && ImGui::IsKeyPressed(ImGuiKey_Escape, false);
}

int tc_modal(const char* id, tc_vec size) {
    if (!ImGui::IsPopupOpen(id)) ImGui::OpenPopup(id);
    const ImVec2 display = ImGui::GetIO().DisplaySize, requested = vec(size);
    ImGui::SetNextWindowPos({display.x*.5f, display.y*.5f}, ImGuiCond_Always, {.5f, .5f});
    ImGui::SetNextWindowSize({std::min(requested.x, display.x - 24*scale()),
                             std::min(requested.y, display.y - 24*scale())}, ImGuiCond_Always);
    ImGui::PushStyleVar(ImGuiStyleVar_WindowRounding, 8.0f * scale());
    const bool shown = ImGui::BeginPopupModal(id, nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove |
        ImGuiWindowFlags_NoSavedSettings);
    ImGui::PopStyleVar();
    return shown;
}
static bool left_click_released() {
    constexpr auto button = ImGuiMouseButton_Left;
    const auto& io = ImGui::GetIO();
    if (!ImGui::IsMouseReleased(button) || io.AppFocusLost || ImGui::IsMouseDragPastThreshold(button)) return false;
    // A last move and mouse-up may be processed in the same frame.
    const float dx = io.MousePos.x - io.MouseClickedPos[button].x, dy = io.MousePos.y - io.MouseClickedPos[button].y;
    return dx*dx + dy*dy < io.MouseDragThreshold*io.MouseDragThreshold;
}

int tc_modal_backdrop_clicked() {
    if (!left_click_released()) return 0;
    const auto& io = ImGui::GetIO();
    const ImRect backdrop({0, 0}, io.DisplaySize);
    const ImRect modal = ImGui::GetCurrentWindowRead()->Rect();
    const ImVec2 press = io.MouseClickedPos[ImGuiMouseButton_Left], release = io.MousePos;
    return backdrop.Contains(press) && backdrop.Contains(release) && !modal.Contains(press) && !modal.Contains(release);
}
void tc_end_modal() { ImGui::EndPopup(); }
void tc_close_popup() { ImGui::CloseCurrentPopup(); }
void tc_clear_active() { ImGui::ClearActiveID(); }

int tc_child(const char* id, tc_vec size, int flags) {
    ImGuiChildFlags child = ImGuiChildFlags_None;
    ImGuiWindowFlags window = ImGuiWindowFlags_NoSavedSettings;
    if (flags & 1) child |= ImGuiChildFlags_Borders;
    if (flags & 2) window |= ImGuiWindowFlags_HorizontalScrollbar;
    if (flags & 4) window |= ImGuiWindowFlags_NoScrollbar | ImGuiWindowFlags_NoScrollWithMouse;
    if (flags & 8) child |= ImGuiChildFlags_AlwaysUseWindowPadding;
    if (flags & 16) window |= ImGuiWindowFlags_NoScrollWithMouse;
    if (!(flags & 8)) ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0));
    const bool shown = ImGui::BeginChild(id, vec(size), child, window);
    if (!(flags & 8)) ImGui::PopStyleVar();
    return shown;
}
void tc_end_child() { ImGui::EndChild(); }
void tc_set_next_scroll(tc_vec offset) { ImGui::SetNextWindowScroll(vec(offset)); }
void tc_set_next_content_size(tc_vec size) { ImGui::SetNextWindowContentSize(vec(size)); }
void tc_set_scroll_x(float offset) { ImGui::SetScrollX(offset * scale()); }
void tc_set_scroll_y(float offset) { ImGui::SetScrollY(offset * scale()); }
tc_vec tc_scroll() {
    return logical({ImGui::GetScrollX(), ImGui::GetScrollY()});
}
tc_vec tc_viewport() { return logical(ImGui::GetCurrentWindowRead()->InnerRect.GetSize()); }
float tc_scrollbar_size() { return ImGui::GetStyle().ScrollbarSize / scale(); }
int tc_quantized_pixels(float logical) { return static_cast<int>(logical * scale()); }
void tc_content(tc_vec size) { ImGui::Dummy(vec(size)); }
static std::unordered_set<ImGuiContext*> pointer_canceled_contexts;
void tc_mark_pointer_canceled() {
    pointer_canceled_contexts.insert(ImGui::GetCurrentContext());
}
void tc_clear_pointer_canceled() {
    pointer_canceled_contexts.erase(ImGui::GetCurrentContext());
}
int tc_pointer_canceled() {
    const bool canceled = pointer_canceled_contexts.erase(ImGui::GetCurrentContext()) != 0 || ImGui::GetIO().AppFocusLost;
    return canceled ? 1 : 0;
}
// Clips subsequent widgets and drawing to a logical rectangle. Used while a
// calendar page slides in and out of the card.
void tc_push_clip_rect(tc_vec min, tc_vec max) { ImGui::PushClipRect(vec(min), vec(max), true); }
void tc_pop_clip_rect(void) { ImGui::PopClipRect(); }
tc_vec tc_available() { return logical(ImGui::GetContentRegionAvail()); }
tc_vec tc_cursor() { return logical(ImGui::GetCursorScreenPos()); }
void tc_place(tc_vec pos) { ImGui::SetCursorScreenPos(vec(pos)); }
void tc_space(float h) { ImGui::Dummy({0, std::max(0.0f, h) * scale()}); }
void tc_same_line() { ImGui::SameLine(); }
void tc_separator() { ImGui::Separator(); }
void tc_push_id(const char* id) { ImGui::PushID(id); }
void tc_pop_id() { ImGui::PopID(); }

void tc_text(const char* text, int kind, int wrap) {
    constexpr uint32_t colors[] = {TC_TEXT, TC_MUTED, TC_INK, TC_MUTED, TC_DANGER};
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(colors[kind]));
    const bool sized = kind == 2 || kind == 3;
    if (sized) ImGui::PushFont(nullptr, kind == 2 ? 18.0f : 12.0f);
    if (wrap) ImGui::PushTextWrapPos(0);
    ImGui::TextUnformatted(text);
    if (wrap) ImGui::PopTextWrapPos();
    if (sized) ImGui::PopFont();
    ImGui::PopStyleColor();
}
float tc_text_width(const char* text) { return logical(ImGui::CalcTextSize(text)).x; }
tc_vec tc_text_size(const char* text, float font_size) {
    ImGui::PushFont(nullptr, font_size);
    const auto size = logical(ImGui::CalcTextSize(text, nullptr, false));
    ImGui::PopFont();
    return size;
}
void tc_tip(const char* text) {
    if (ImGui::IsItemHovered(ImGuiHoveredFlags_DelayNormal) && ImGui::BeginTooltip()) {
        ImGui::PushTextWrapPos(ImGui::GetCursorPosX() + 360 * scale());
        ImGui::TextUnformatted(text);
        ImGui::PopTextWrapPos();
        ImGui::EndTooltip();
    }
}

int tc_button(const char* label, float width, int kind) {
    const auto& p = palette();
    uint32_t face = TC_PANEL, over = TC_FILL, down = p.pressed, text = TC_TEXT, edge = TC_BORDER;
    if (kind == 1) { face = TC_ACCENT_FILL; edge = TC_ACCENT; over = p.accent_hover; down = p.accent_pressed; text = TC_ON_ACCENT; }
    if (kind == 2) { face = edge = p.danger_fill; over = p.danger_hover; down = p.danger_pressed; text = p.on_danger; }
    if (kind >= 3) { face = edge = TC_NO_COLOR; text = kind == 4 ? TC_TEXT : TC_ACCENT_TEXT; }
    ImGui::PushStyleColor(ImGuiCol_Button, face == TC_NO_COLOR ? transparent : rgba(face));
    ImGui::PushStyleColor(ImGuiCol_ButtonHovered, rgba(over));
    ImGui::PushStyleColor(ImGuiCol_ButtonActive, rgba(down));
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(text));
    ImGui::PushStyleColor(ImGuiCol_Border, edge == TC_NO_COLOR ? transparent : rgba(edge));
    const auto padding = ImGui::GetStyle().FramePadding;
    if (width > 0) ImGui::PushStyleVar(ImGuiStyleVar_FramePadding, ImVec2(6*scale(), padding.y));
    const bool pressed = ImGui::Button(label, {width*scale(), 32*scale()});
    if (width > 0) ImGui::PopStyleVar();
    if (kind == 5) {
        const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
        ImGui::GetWindowDrawList()->AddRectFilled({lo.x, hi.y - 2 * scale()}, hi, color(TC_ACCENT));
    }
    ImGui::PopStyleColor(5);
    return pressed;
}

static void draw_icon_button_icon(ImDrawList* draw, ImVec2 center, int icon, ImU32 ink, float s, float stroke) {
    const auto point = [&](float x, float y) { return ImVec2(center.x + x*s, center.y + y*s); };
    if (icon == TC_ICON_ADD) {
        draw->AddLine(point(-6, 0), point(6, 0), ink, stroke);
        draw->AddLine(point(0, -6), point(0, 6), ink, stroke);
    } else if (icon == TC_ICON_INFO) {
        // A stroked lowercase i: a dot above a vertical stem.
        draw->AddCircleFilled(point(0, -5.4f), 1.35f*s, ink);
        draw->AddLine(point(0, -1.6f), point(0, 6), ink, stroke);
    } else if (icon == TC_ICON_BELL) {
        // A bell: a dome that flares into a flat rim, with a clapper below.
        // The outline is one closed polyline sampled symmetrically from the
        // right half and mirrored, so both shoulders match exactly.
        constexpr float base = 3.2f, rim = 6.2f, shoulderY = -2.2f, radius = 4.4f;
        const ImVec2 rimR = point(rim, base), c1 = point(5.6f, 1.4f), c2 = point(4.4f, -0.1f);
        ImVector<ImVec2> right;
        right.push_back(rimR);
        for (int i = 1; i <= 10; ++i) {
            const float t = i / 10.0f, u = 1 - t;
            right.push_back(ImVec2(u*u*u*rimR.x + 3*u*u*t*c1.x + 3*u*t*t*c2.x + t*t*t*(center.x + radius*s),
                                   u*u*u*rimR.y + 3*u*u*t*c1.y + 3*u*t*t*c2.y + t*t*t*(center.y + shoulderY*s)));
        }
        draw->PathLineTo(right[0]);
        for (int i = 1; i < right.Size; ++i) draw->PathLineTo(right[i]);
        constexpr int arcSteps = 24;
        for (int i = 1; i <= arcSteps; ++i) {
            const float a = -IM_PI * i / arcSteps;
            draw->PathLineTo(point(std::cos(a) * radius, shoulderY + std::sin(a) * radius));
        }
        for (int i = right.Size - 1; i >= 0; --i)
            draw->PathLineTo(ImVec2(2*center.x - right[i].x, right[i].y));
        draw->PathStroke(ink, ImDrawFlags_Closed, stroke);
        draw->AddCircleFilled(point(0, 5.4f), 1.35f*s, ink);
    } else {
        // Six teeth and a round hub, drawn in logical pixels without a font glyph.
        constexpr float pitch = 2*IM_PI / 6;
        constexpr float angles[] = {-.5f, -.30f, -.20f, .20f, .30f};
        constexpr float radii[] = {6.2f, 6.2f, 8.2f, 8.2f, 6.2f};
        for (int tooth = 0; tooth < 6; ++tooth) {
            for (int i = 0; i < 5; ++i) {
                const float a = (tooth + angles[i])*pitch - IM_PI*.5f;
                draw->PathLineTo(point(std::cos(a)*radii[i], std::sin(a)*radii[i]));
            }
        }
        draw->PathStroke(ink, ImDrawFlags_Closed, stroke);
        draw->AddCircle(center, 2.6f*s, ink, 0, stroke);
    }
}

// draw_icon_button_badge paints the unread count over the button's top-right
// corner. The pill widens with the text so "99+" stays legible, and a ring in
// the button face colour keeps the icon outline from touching the badge.
static void draw_icon_button_badge(ImDrawList* draw, ImVec2 lo, ImVec2 hi, const char* text, bool hot, bool held) {
    const float s = scale();
    constexpr float fontSize = 9.0f, height = 11.0f, padX = 3.0f, ring = 1.5f;
    ImGui::PushFont(nullptr, fontSize);
    const ImVec2 textSize = ImGui::CalcTextSize(text);
    ImGui::PopFont();
    const float w = std::max(height*s, textSize.x + 2*padX*s), h = height*s;
    // The pill sits on the button's top-right corner and rises into the gap
    // above it, so the dome of the bell stays visible behind it; the ring of
    // button face separates the two outlines where they touch.
    const ImVec2 max(hi.x - s, lo.y - 3*s + h), min(max.x - w, max.y - h);
    const ImU32 face = ImGui::GetColorU32(held && hot ? ImGuiCol_ButtonActive : hot ? ImGuiCol_ButtonHovered : ImGuiCol_Button);
    const float rounding = h * 0.5f;
    draw->AddRectFilled({min.x - ring*s, min.y - ring*s}, {max.x + ring*s, max.y + ring*s}, face, rounding + ring*s);
    draw->AddRectFilled(min, max, color(TC_ACCENT_FILL), rounding);
    const ImVec2 at(std::floor(min.x + (w - textSize.x)*0.5f), std::floor(min.y + (h - textSize.y)*0.5f));
    ImGui::PushFont(nullptr, fontSize);
    draw->AddText(at, color(TC_ON_ACCENT), text);
    ImGui::PopFont();
}

static int icon_button(const char* label, int icon, const char* badge) {
    ImGui::PushID(label);
    const bool pressed = tc_button("##icon", 32, 0);
    ImGui::PopID();
    if (!ImGui::IsItemVisible()) return pressed;

    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    const ImVec2 center((lo.x + hi.x) * .5f, (lo.y + hi.y) * .5f);
    const float s = scale(), stroke = 1.5f * s;
    const bool hot = ImGui::IsItemHovered(), held = ImGui::IsItemActive();
    const auto ink = ImGui::GetColorU32(rgba(icon == TC_ICON_ADD || hot ? TC_ACCENT_TEXT : TC_TEXT));
    auto* draw = ImGui::GetWindowDrawList();
    draw_icon_button_icon(draw, center, icon, ink, s, stroke);
    if (badge && *badge) draw_icon_button_badge(draw, lo, hi, badge, hot, held);
    if (hot) ImGui::SetMouseCursor(ImGuiMouseCursor_Hand);
    tc_tip(label);
    return pressed;
}

int tc_icon_button(const char* label, int icon) { return icon_button(label, icon, nullptr); }
int tc_icon_button_badge(const char* label, int icon, const char* badge) { return icon_button(label, icon, badge); }

void tc_disabled(int disabled) { ImGui::BeginDisabled(disabled != 0); }
void tc_end_disabled() { ImGui::EndDisabled(); }

int tc_combo(const char* id, const char* preview, float width) {
    ImGui::SetNextItemWidth(width > 0 ? width*scale() : -FLT_MIN);
    ImGui::PushStyleColor(ImGuiCol_ButtonHovered, rgba(TC_FILL));
    const bool open = ImGui::BeginCombo(id, preview);
    ImGui::PopStyleColor();
    return open;
}
void tc_end_combo() { ImGui::EndCombo(); }
int tc_option(const char* label, int selected) {
    // Span the row so the selected/hover fill covers the whole popup or list
    // width, like an Element Plus option, not just the text.
    const bool picked = ImGui::Selectable("##option", selected != 0, 0, {0, 26*scale()});
    if (selected) ImGui::SetItemDefaultFocus();
    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    tc_text_at(logical({lo.x + 6*scale(), lo.y}), logical({hi.x - 4*scale(), hi.y}), label,
               selected ? TC_ACCENT_TEXT : TC_TEXT, 14, 0, 0);
    return picked;
}

int tc_check(const char* label, int* checked) {
    const auto at = tc_cursor();
    const auto text = logical(ImGui::CalcTextSize(label));
    ImGui::PushID(label);
    const unsigned hit = tc_hit("##check", {22+text.x, 24});
    ImGui::PopID();
    if (hit & 1) *checked = !*checked;
    const auto end = tc_vec{at.x+14,at.y+19};
    tc_box({at.x,at.y+5}, end, *checked ? TC_ACCENT_FILL : TC_FIELD,
           (*checked || (hit & 4)) ? TC_ACCENT : TC_BORDER, 2);
    if (*checked) {
        tc_rule({at.x+3.5f, at.y+12}, {at.x+6, at.y+15}, TC_ON_ACCENT);
        tc_rule({at.x+6, at.y+15}, {at.x+10.5f, at.y+9}, TC_ON_ACCENT);
    }
    tc_text_at({at.x+22,at.y}, {at.x+23+text.x,at.y+24}, label, *checked ? TC_ACCENT_TEXT : TC_TEXT, 14, 0, 0);
    return (hit & 1) != 0;
}

static int resize_input(ImGuiInputTextCallbackData* d) {
    auto& text = *static_cast<std::string*>(d->UserData);
    text.resize(d->BufTextLen);
    d->Buf = text.data();
    return 0;
}

// Multi-line fields with EnterReturnsTrue use plain Enter to submit, as
// single-line fields do. Alt+Enter must insert a line break instead: Alt is a
// modifier, so neither ImGui nor the Win32 backend turns it into a character.
// The callback inserts the break at the caret once per key press.
struct tc_split_input {
    std::string text;
    bool submit = false;
};

static int split_input(ImGuiInputTextCallbackData* d) {
    auto* input = static_cast<tc_split_input*>(d->UserData);
    if (d->EventFlag == ImGuiInputTextFlags_CallbackResize) {
        input->text.resize(d->BufTextLen);
        d->Buf = input->text.data();
        return 0;
    }
    const bool enter = ImGui::IsKeyPressed(ImGuiKey_Enter, false) || ImGui::IsKeyPressed(ImGuiKey_KeypadEnter, false);
    if (!enter) return 0;
    const bool form = (d->Flags & 8) != 0; // Enter keeps its line break.
    if (!ImGui::GetIO().KeyAlt) {
        if (form) return 0; // ImGui already inserted the line break.
        // Plain Enter submits; ImGui already inserted a break because this is
        // a multi-line field, so remove it again.
        if (d->CursorPos > 0 && d->Buf[d->CursorPos-1] == '\n') d->DeleteChars(d->CursorPos-1, 1);
        input->submit = true;
        return 0;
    }
    // Alt+Enter does not match ImGui's Enter shortcut, so add the break.
    static ImGuiID inserted = 0;
    const ImGuiID once = d->Ctx->ActiveId ^ (ImGuiID)ImGui::GetFrameCount();
    if (inserted == once) return 0;
    inserted = once;
    d->InsertChars(d->CursorPos, "\n");
    return 0;
}

// Logical height a word-wrapped multi-line input needs to show text at the
// given logical width, including its frame padding, so the row grows with its
// content and no inner scrollbar appears. The wrap width is slightly narrower
// than the field to stay conservative around the reserved scrollbar column.
float tc_text_lines_height(const char* text, float width) {
    ImGuiContext& g = *ImGui::GetCurrentContext();
    const float wrap = std::max(1.0f, width * scale() - g.Style.FramePadding.x - g.Style.ScrollbarSize - 2 * scale());
    const char* end = text + std::strlen(text);
    int lines = 1;
    for (const char* s = text; s < end;) {
        const char* eol = static_cast<const char*>(std::memchr(s, '\n', end - s));
        const char* stop = eol ? eol : end;
        while (s < stop) {
            const char* next = ImFontCalcWordWrapPositionEx(g.Font, g.FontSize, s, stop, wrap, ImDrawTextFlags_WrapKeepBlanks);
            if (next <= s) next = s + ImTextCountUtf8BytesFromChar(s, stop);
            s = next;
            if (s < stop) ++lines;
        }
        if (!eol) break;
        ++lines;
        s = eol + 1;
    }
    return std::ceil(lines * g.FontSize + g.Style.FramePadding.y * 2.0f) / scale();
}

char* tc_input(const char* id, const char* hint, const char* value, tc_vec size, int flags, int* submitted) {
    const bool multiline = (flags & 2) != 0, split = multiline && submitted;
    // Flag 8: a multi-line field inside a form, where Enter only adds a line.
    const bool lines = split || ((flags & 8) != 0 && multiline);
    tc_split_input field;
    std::string draft(value);
    ImGuiInputTextFlags mode = ImGuiInputTextFlags_CallbackResize;
    if (flags & 1) mode |= ImGuiInputTextFlags_Password;
    if (flags & 4) mode |= ImGuiInputTextFlags_ReadOnly;
    // Flag 16: wrap long lines in a multi-line field instead of scrolling horizontally.
    if ((flags & 16) && multiline) mode |= ImGuiInputTextFlags_WordWrap;
    if (lines) mode |= ImGuiInputTextFlags_CallbackAlways;
    // Split fields report Enter from the callback instead: EnterReturnsTrue
    // would also deactivate the field on Alt+Enter.
    if (submitted && !split) mode |= ImGuiInputTextFlags_EnterReturnsTrue;
    ImGui::SetNextItemWidth(size.x > 0 ? size.x*scale() : -FLT_MIN);
    const ImGuiID input_id = ImGui::GetID(id);
    const bool active = ImGui::GetActiveID() == input_id;
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(palette().field_ink));
    if (active) ImGui::PushStyleColor(ImGuiCol_Border, rgba(TC_FOCUS));
    bool activated = false, split_submitted = false;
    int* submit_flag = submitted;
    if (submitted) *submitted = 0;
    if (lines) {
        field.text = value;
        const char* shown_hint = hint && *hint ? hint : nullptr;
        // Split rows wrap long names instead of scrolling horizontally.
        if (size.y > 0) mode |= ImGuiInputTextFlags_WordWrap;
        activated = ImGui::InputTextEx(id, shown_hint, field.text.data(), field.text.capacity()+1,
            {size.x > 0 ? size.x*scale() : -FLT_MIN, (size.y > 0 ? size.y : 88)*scale()},
            mode | ImGuiInputTextFlags_Multiline, split_input, &field);
        draft = field.text;
        if (field.submit) {
            // CallbackAlways replaces EnterReturnsTrue for this field, so the
            // submit is reported here instead of the widget return value.
            split_submitted = true;
            if (!draft.empty() && draft.back() == '\n') draft.pop_back();
        }
        // Keyboard focus moves to the next row on Enter and starts on the
        // first row when the dialog opens. Put the caret at the end so typing
        // appends to an existing name instead of inserting at its start.
        ImGuiContext* ctx = ImGui::GetCurrentContext();
        if (ctx && ctx->ActiveId == input_id && ctx->ActiveIdPreviousFrame != input_id &&
            ctx->ActiveIdSource == ImGuiInputSource_Keyboard) {
            if (ImGuiInputTextState* state = ImGui::GetInputTextState(input_id))
                if (state->TextLen > 0) state->ReloadUserBufAndMoveToEnd();
        }
    } else {
        activated = multiline
            ? ImGui::InputTextMultiline(id, draft.data(), draft.capacity()+1,
                  {size.x > 0 ? size.x*scale() : -FLT_MIN, (size.y > 0 ? size.y : 88)*scale()}, mode, resize_input, &draft)
            : ImGui::InputText(id, draft.data(), draft.capacity()+1, mode, resize_input, &draft);
    }
    ImGui::PopStyleColor(active ? 2 : 1);
    // With EnterReturnsTrue the return value is submission, not a text edit.
    // A split field returns a text edit from the widget; only its callback
    // decides that Enter submitted the row.
    if (submit_flag) *submit_flag = (split ? split_submitted : activated) ? 1 : 0;
    if (!activated && !split_submitted && !(submit_flag && ImGui::IsItemEdited())) return nullptr;
    const auto n = std::strlen(draft.c_str()) + 1;
    auto* result = static_cast<char*>(std::malloc(n));
    if (result) std::memcpy(result, draft.c_str(), n);
    return result;
}

// PasswordInput follows a NutUI-style password field: the value is masked
// unless revealed, and an eye button inside the field's right edge toggles
// plain text. The frame is drawn over the full width; the text area stops
// before the eye column so the button never overlaps typed text and never
// steals the caret position while the field is being edited.
static void draw_password_eye(ImDrawList* draw, ImVec2 center, float s, ImU32 ink, bool revealed) {
    const float stroke = 1.5f * s;
    const auto pt = [&](float x, float y) { return ImVec2(center.x + x * s, center.y + y * s); };
    draw->PathLineTo(pt(-8.0f, 0.0f));
    draw->PathBezierQuadraticCurveTo(pt(0.0f, -8.6f), pt(8.0f, 0.0f));
    draw->PathBezierQuadraticCurveTo(pt(0.0f, 8.6f), pt(-8.0f, 0.0f));
    draw->PathStroke(ink, 0, stroke);
    draw->AddCircleFilled(center, 2.4f * s, ink);
    if (!revealed) draw->AddLine(pt(-7.4f, 7.4f), pt(7.4f, -7.4f), ink, stroke);
}

char* tc_password_input(const char* id, const char* value, tc_vec size, int revealed, const char* tip, int* toggled) {
    if (toggled) *toggled = 0;
    ImGuiWindow* window = ImGui::GetCurrentWindow();
    if (window->SkipItems) return nullptr;
    const ImGuiStyle& style = ImGui::GetStyle();
    const float s = scale();
    const float width = size.x > 0 ? size.x * s : ImGui::GetContentRegionAvail().x;
    const float height = ImGui::GetFrameHeight();
    const float button = height;
    const ImVec2 frame_min = window->DC.CursorPos;
    const ImVec2 frame_max(frame_min.x + width, frame_min.y + height);
    const ImGuiID input_id = window->GetID(id);
    auto* draw = window->DrawList;
    draw->AddRectFilled(frame_min, frame_max, ImGui::GetColorU32(ImGuiCol_FrameBg), style.FrameRounding);

    std::string draft(value);
    ImGuiInputTextFlags mode = ImGuiInputTextFlags_CallbackResize;
    if (!revealed) mode |= ImGuiInputTextFlags_Password;
    // The input takes the text column only; the eye sits on the frame's
    // right end. Both share one frame drawn by this widget.
    ImGui::SetNextItemWidth(width - button);
    ImGui::PushStyleColor(ImGuiCol_FrameBg, transparent);
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(palette().field_ink));
    ImGui::PushStyleVar(ImGuiStyleVar_FrameBorderSize, 0.0f);
    const bool hide_nav = window->DC.NavHideHighlightOneFrame;
    window->DC.NavHideHighlightOneFrame = true;
    const bool edited = ImGui::InputText(id, draft.data(), draft.capacity() + 1, mode, resize_input, &draft);
    window->DC.NavHideHighlightOneFrame = hide_nav;
    ImGui::PopStyleVar();
    ImGui::PopStyleColor(2);
    const bool active = ImGui::GetActiveID() == input_id;
    draw->AddRect(frame_min, frame_max, color(active ? TC_FOCUS : TC_BORDER), style.FrameRounding, 0,
                  std::max(1.0f, style.FrameBorderSize));

    ImGui::PushID(id);
    ImGui::SetCursorScreenPos(ImVec2(frame_max.x - button, frame_min.y));
    const bool pressed = ImGui::InvisibleButton("##eye", ImVec2(button, height), ImGuiButtonFlags_EnableNav);
    const bool eye_focused = ImGui::IsItemFocused() && ImGui::GetIO().NavVisible;
    const bool eye_hovered = ImGui::IsItemHovered();
    ImGui::PopID();
    if (pressed && toggled) *toggled = 1;
    if (eye_hovered) ImGui::SetMouseCursor(ImGuiMouseCursor_Hand);
    const ImVec2 center(frame_max.x - button * 0.5f, (frame_min.y + frame_max.y) * 0.5f);
    draw_password_eye(draw, center, s, color(eye_hovered || eye_focused ? TC_ACCENT_TEXT : TC_MUTED), revealed != 0);
    if (eye_focused)
        draw->AddRect(frame_min, frame_max, ImGui::GetColorU32(ImGuiCol_NavCursor), style.FrameRounding, 0, 2.0f);
    if (eye_hovered && tip && *tip) ImGui::SetTooltip("%s", tip);

    if (!edited) return nullptr;
    const auto n = std::strlen(draft.c_str()) + 1;
    auto* result = static_cast<char*>(std::malloc(n));
    if (result) std::memcpy(result, draft.c_str(), n);
    return result;
}
int tc_color_popup(const char* id, const char* label, uint32_t rgb, float width, float desired_height) {
    constexpr const char* popup = "##swatches";
    const float s = scale();
    ImGui::PushID(id);
    const bool clicked = tc_button("##color", width, 0);
    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    if (ImGui::IsItemVisible() && hi.x - lo.x >= 36*s) {
        auto* draw = ImGui::GetWindowDrawList();
        const float y = (lo.y + hi.y)*.5f, arrow = hi.x - 12*s;
        const ImVec2 chip_min(lo.x + 7*s, y - 8*s), chip_max(lo.x + 23*s, y + 8*s);
        draw->AddRectFilled(chip_min, chip_max, color(rgb), 2*s);
        draw->AddRect(chip_min, chip_max, color(TC_MUTED), 2*s);
        draw->AddTriangleFilled({arrow - 3*s, y - s}, {arrow + 3*s, y - s}, {arrow, y + 2*s}, color(TC_MUTED));
        if (*label && arrow - lo.x > 38*s)
            tc_text_at(logical({lo.x + 30*s, lo.y}), logical({arrow - 7*s, hi.y}), label, TC_TEXT, 14, 0, 0);
    }
    if (clicked) ImGui::OpenPopup(popup);
    bool open = false;
    if (ImGui::IsPopupOpen(popup)) {
        const auto display = ImGui::GetIO().DisplaySize;
        const float margin = 4*s, popup_width = std::max(1.0f, std::min(236*s, display.x - 2*margin));
        const float below = display.y - hi.y - 2*margin, above = lo.y - 2*margin;
        const bool down = below >= desired_height*s || below >= above;
        const float x = std::clamp(lo.x, margin, std::max(margin, display.x - popup_width - margin));
        ImGui::SetNextWindowPos({x, down ? hi.y + margin : lo.y - margin}, ImGuiCond_Always, {0, down ? 0.0f : 1.0f});
        ImGui::SetNextWindowSizeConstraints({popup_width, 0}, {popup_width, std::max(s, down ? below : above)});
        ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(9*s, 8*s));
        open = ImGui::BeginPopup(popup, ImGuiWindowFlags_NoMove);
        ImGui::PopStyleVar();
        // BeginPopup restores a parent's ID stack only after EndPopup. When
        // open, remove the trigger scope from that parent, not the popup.
        if (open && ImGui::IsKeyPressed(ImGuiKey_Escape, false)) {
            ImGui::CloseCurrentPopup();
            ImGui::EndPopup();
            open = false;
        }
    }
    if (open) ImGui::PushStyleVar(ImGuiStyleVar_ItemSpacing, ImVec2(3*s, 3*s));
    else ImGui::PopID();
    return open;
}

void tc_end_color_popup() {
    ImGui::PopStyleVar();
    ImGui::EndPopup();
    ImGui::PopID();
}

int tc_color_swatch(const char* id, uint32_t rgb, float size, int selected) {
    const float s = scale();
    const bool pressed = ImGui::InvisibleButton(id, {size*s, size*s}, ImGuiButtonFlags_EnableNav);
    if (!ImGui::IsItemVisible()) return pressed;
    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    auto* draw = ImGui::GetWindowDrawList();
    const bool hot = ImGui::IsItemHovered(), focused = ImGui::IsItemFocused() && ImGui::GetIO().NavVisible;
    if (hot) ImGui::SetMouseCursor(ImGuiMouseCursor_Hand);
    const float pad = (hot || focused || selected) ? 1.5f*s : .75f*s;
    const ImVec2 inner_lo(lo.x + pad, lo.y + pad), inner_hi(hi.x - pad, hi.y - pad);
    draw->AddRectFilled(inner_lo, inner_hi, color(rgb), 2*s);
    draw->AddRect(inner_lo, inner_hi, color(TC_BORDER), 2*s);
    if (hot || focused || selected) draw->AddRect(lo, hi, color(focused ? TC_FOCUS : TC_INK), 3*s, 0, 1.2f*s);
    if (selected) {
        ImVec2 center((lo.x + hi.x)*.5f, (lo.y + hi.y)*.5f);
        const auto tick = ((rgb >> 16 & 255)*299 + (rgb >> 8 & 255)*587 + (rgb & 255)*114) >= 144000 ? IM_COL32_BLACK : IM_COL32_WHITE;
        draw->AddLine({center.x - 4*s, center.y}, {center.x - s, center.y + 3*s}, tick, 1.4f*s);
        draw->AddLine({center.x - s, center.y + 3*s}, {center.x + 4*s, center.y - 3*s}, tick, 1.4f*s);
        ImGui::SetItemDefaultFocus();
    }
    return pressed;
}

int tc_color_gradient(const char* id, uint32_t* rgb, float width) {
    const auto c = rgba(*rgb);
    float v[] = {c.x, c.y, c.z};
    ImGui::SetNextItemWidth(width * scale());
    if (!ImGui::ColorPicker3(id, v, ImGuiColorEditFlags_NoInputs | ImGuiColorEditFlags_NoSidePreview |
                                    ImGuiColorEditFlags_PickerHueBar | ImGuiColorEditFlags_NoLabel |
                                    ImGuiColorEditFlags_NoOptions)) return 0;
    const auto out = ImGui::ColorConvertFloat4ToU32({v[0], v[1], v[2], 1});
    *rgb = ((out & 255) << 16) | (out & 0xff00) | ((out >> 16) & 255);
    return 1;
}
void tc_focus_next(int show_cursor) {
    ImGui::SetKeyboardFocusHere();
    // ImGui ignores Enter on a focused button while the navigation cursor is hidden.
    if (show_cursor) ImGui::SetNavCursorVisible(true);
}
int tc_key(int key) {
    constexpr ImGuiKey keys[] = {ImGuiKey_Enter, ImGuiKey_Escape, ImGuiKey_Delete, ImGuiKey_Space};
    return ImGui::IsKeyPressed(keys[key], false) || (key == 0 && ImGui::IsKeyPressed(ImGuiKey_KeypadEnter, false));
}
int tc_input_active() {
    auto& g = *ImGui::GetCurrentContext();
    return g.ActiveId != 0 && g.InputTextState.ID == g.ActiveId;
}
unsigned tc_hit(const char* id, tc_vec size) {
    if (size.x <= 0 || size.y <= 0) return 0;
    const bool pressed = ImGui::InvisibleButton(id, vec(size), ImGuiButtonFlags_EnableNav);
    const bool hover = ImGui::IsItemHovered();
    // IsItemFocused() stays true after a mouse press, so callers must also
    // check the separate NavVisible bit (256) before drawing a focus ring.
    // Keyboard focus remains available for Enter/Delete shortcuts.
    return (pressed ? 1 : 0) | (hover && ImGui::IsMouseClicked(ImGuiMouseButton_Left) ? 2 : 0) |
        (hover ? 4 : 0) | (ImGui::IsItemActive() ? 8 : 0) |
        (hover && ImGui::IsMouseClicked(ImGuiMouseButton_Right) ? 16 : 0) |
        (hover && ImGui::IsMouseDoubleClicked(ImGuiMouseButton_Left) ? 32 : 0) |
        (ImGui::IsItemFocused() ? 64 : 0) |
        (pressed && ImGui::IsMouseReleased(ImGuiMouseButton_Left) && !ImGui::GetIO().AppFocusLost ? 128 : 0) |
        (ImGui::GetIO().NavVisible ? 256 : 0) |
        (hover && ImGui::IsMouseClicked(ImGuiMouseButton_Middle) ? 512 : 0) |
        (hover && ImGui::IsMouseDoubleClicked(ImGuiMouseButton_Middle) ? 1024 : 0);
}

int tc_left_press_count() { return ImGui::GetMouseClickedCount(ImGuiMouseButton_Left); }

// Normal scrolling runs before drawing. Only expose unused vertical wheel
// input over this window; a scrollable task column keeps it even at its edge.
float tc_page_wheel() {
    const auto& g = *ImGui::GetCurrentContext();
    const auto& io = g.IO;
    if (io.MouseWheel == 0 || io.KeyCtrl || io.MouseWheelRequestAxisSwap || io.MouseWheelH != 0 ||
        g.WheelingWindowScrolledFrame == g.FrameCount || g.OpenPopupStack.Size != 0 ||
        !ImGui::TestKeyOwner(ImGuiKey_MouseWheelY, ImGuiKeyOwner_NoOwner) ||
        !ImGui::IsWindowHovered(ImGuiHoveredFlags_ChildWindows)) return 0;
    return io.MouseWheel;
}
tc_wheel_input tc_timeline_wheel_input(tc_vec min, tc_vec max, tc_vec viewport) {
    auto& g = *ImGui::GetCurrentContext();
    const auto& io = g.IO;
    tc_wheel_input input{};
    const ImRect rect(vec(min), vec(max));
    if (rect.GetWidth() <= 0 || rect.GetHeight() <= 0 || !rect.Contains(io.MousePos) ||
        io.AppFocusLost || io.KeyAlt || io.KeySuper || g.OpenPopupStack.Size != 0 || tc_input_active() ||
        !ImGui::IsWindowHovered(ImGuiHoveredFlags_ChildWindows | ImGuiHoveredFlags_AllowWhenBlockedByActiveItem)) return input;
    // The timeline body's NoScrollWithMouse flag prevents NewFrame's default
    // wheel handling. Its parents are also non-scrolling. Read the original X/Y
    // here: MouseWheelRequestAxisSwap otherwise discards physical X with Shift.
    const ImGuiID owner = ImGui::GetID("##timeline-wheel");
    if (ImGui::TestKeyOwner(ImGuiKey_MouseWheelX, owner)) input.delta.x = io.MouseWheelH;
    if (ImGui::TestKeyOwner(ImGuiKey_MouseWheelY, owner)) input.delta.y = io.MouseWheel;
    if (input.delta.x != 0) ImGui::SetKeyOwner(ImGuiKey_MouseWheelX, owner, ImGuiInputFlags_LockThisFrame);
    if (input.delta.y != 0) ImGui::SetKeyOwner(ImGuiKey_MouseWheelY, owner, ImGuiInputFlags_LockThisFrame);
    // Match Dear ImGui's physical-wheel sensitivity, including DPI rounding.
    const auto size = vec(viewport);
    input.step = logical({ImTrunc(std::min(2 * g.FontSize, size.x * .67f)),
                          ImTrunc(std::min(5 * g.FontSize, size.y * .67f))});
    input.ctrl = io.KeyCtrl;
    input.shift = io.KeyShift;
    return input;
}
static bool tc_window_scrolled() {
    const auto& g = *ImGui::GetCurrentContext();
    return g.WheelingWindow != nullptr && g.WheelingWindow->ScrollMax.y > 0;
}
float tc_picker_input(int* key_step) {
    const ImGuiID id = ImGui::GetItemID();
    *key_step = 0;
    if (ImGui::IsItemFocused()) {
        // Keep vertical navigation in this column; Tab and left/right can
        // still move focus between controls.
        ImGui::SetKeyOwner(ImGuiKey_UpArrow, id);
        ImGui::SetKeyOwner(ImGuiKey_DownArrow, id);
        *key_step = static_cast<int>(ImGui::IsKeyPressed(ImGuiKey_DownArrow, ImGuiInputFlags_Repeat, id))
                  - static_cast<int>(ImGui::IsKeyPressed(ImGuiKey_UpArrow, ImGuiInputFlags_Repeat, id));
    }
    if (!ImGui::IsItemHovered()) return 0;
    const bool already_scrolled = ImGui::GetKeyOwner(ImGuiKey_MouseWheelY) == ImGuiKeyOwner_NoOwner && tc_window_scrolled();
    ImGui::SetItemKeyOwner(ImGuiKey_MouseWheelY);
    return already_scrolled ? 0 : -ImGui::GetIO().MouseWheel;
}
int tc_click_area(const char* id, tc_vec min, tc_vec max) {
    const ImRect rect(vec(min), vec(max));
    if (rect.GetWidth() <= 0 || rect.GetHeight() <= 0) return 0;
    const auto key = ImGui::GetID(id);
    // Own the mouse gesture without adding content or a keyboard tab stop.
    if (!ImGui::ItemAdd(rect, key, nullptr, ImGuiItemFlags_NoNav) ||
        !ImGui::ButtonBehavior(rect, key, nullptr, nullptr, ImGuiButtonFlags_NoNavFocus)) return 0;
    return left_click_released();
}

static const char* drag_type(int kind) { return kind == TC_DRAG_CATEGORY ? "TC_CATEGORY" : "TC_TASK_ROW"; }
int tc_drag_source(int kind, const char* preview) {
    if (!ImGui::BeginDragDropSource(ImGuiDragDropFlags_SourceNoPreviewTooltip)) return 0;
    // Only carry the typed drag gesture here. Go owns the source ID.
    ImGui::SetDragDropPayload(drag_type(kind), nullptr, 0, ImGuiCond_Once);
    ImGui::EndDragDropSource();
    // Use normal tooltip placement so a preview near a window edge can flip sides.
    if (ImGui::BeginTooltip()) {
        ImGui::PushTextWrapPos(ImGui::GetCursorPosX() + 280 * scale());
        ImGui::TextUnformatted(preview);
        ImGui::PopTextWrapPos();
        ImGui::EndTooltip();
    }
    return 1;
}
int tc_drag_handle(const char* id, tc_vec size, int kind, const char* preview) {
    if (size.x <= 0 || size.y <= 0) return 0;
    // A drag-only region isn't a keyboard tab stop or a click action.
    ImGui::InvisibleButton(id, vec(size));
    const bool active = ImGui::IsItemActive();
    if (active || ImGui::IsItemHovered()) ImGui::SetMouseCursor(ImGuiMouseCursor_Hand);
    return active && tc_drag_source(kind, preview);
}
int tc_drag_active() { return ImGui::IsDragDropActive(); }
int tc_drop_target(int kind, const char* id, tc_vec min, tc_vec max) {
    // Targets in the board can include its separately scrolling column children.
    const ImRect rect(vec(min), vec(max));
    if (!ImGui::BeginDragDropTargetCustom(rect, ImGui::GetID(id))) return 0;
    const auto* payload = ImGui::AcceptDragDropPayload(drag_type(kind),
        ImGuiDragDropFlags_AcceptBeforeDelivery | ImGuiDragDropFlags_AcceptNoDrawDefaultRect);
    int result = 0;
    // Win32 can queue the final move and button-up for the same frame. Commit
    // on the actual release even when this column wasn't hovered last frame.
    if (payload) {
        if (ImGui::IsMouseReleased(ImGuiMouseButton_Left)) result = 2;
        else if (ImGui::IsMouseDown(ImGuiMouseButton_Left)) result = 1;
    }
    ImGui::EndDragDropTarget();
    return result;
}
void tc_drag_scroll_x(float margin, float speed) {
    if (!ImGui::IsMouseDown(ImGuiMouseButton_Left) || ImGui::GetScrollMaxX() <= 0 ||
        !ImGui::IsWindowHovered(ImGuiHoveredFlags_ChildWindows | ImGuiHoveredFlags_AllowWhenBlockedByActiveItem)) return;
    const auto& clip = ImGui::GetCurrentWindowRead()->InnerClipRect;
    const auto& io = ImGui::GetIO();
    if (!clip.Contains(io.MousePos)) return;
    const float zone = std::min(margin * scale(), clip.GetWidth() * .5f);
    const float elapsed = std::min(io.DeltaTime, .05f);
    const float scroll = ImGui::GetScrollX();
    const float step = speed * scale() * elapsed;
    if (io.MousePos.x < clip.Min.x + zone)
        ImGui::SetScrollX(std::max(0.0f, scroll - step));
    else if (io.MousePos.x >= clip.Max.x - zone)
        ImGui::SetScrollX(std::min(ImGui::GetScrollMaxX(), scroll + step));
}

void tc_box(tc_vec min, tc_vec max, uint32_t inside, uint32_t edge, float rounding) {
    if (min.x >= max.x || min.y >= max.y) return;
    auto* dl = ImGui::GetWindowDrawList();
    if (inside != TC_NO_COLOR) dl->AddRectFilled(vec(min), vec(max), color(inside), rounding*scale());
    if (edge != TC_NO_COLOR) dl->AddRect(vec(min), vec(max), color(edge), rounding*scale());
}
void tc_rule(tc_vec min, tc_vec max, uint32_t rgb) {
    ImGui::GetWindowDrawList()->AddLine(vec(min), vec(max), color(rgb), std::max(1.0f, scale()));
}
float tc_wrapped_text_height(const char* text, float width, float font_size) {
    ImGui::PushFont(nullptr, font_size);
    const float height = ImGui::CalcTextSize(text, nullptr, false, width * scale()).y / scale();
    ImGui::PopFont();
    return height;
}
void tc_wrapped_text_at(tc_vec min, tc_vec max, const char* text, uint32_t rgb, float font_size) {
    if (min.x >= max.x || min.y >= max.y || !*text) return;
    auto* dl = ImGui::GetWindowDrawList();
    const ImVec2 lo = vec(min), hi = vec(max);
    if (!ImGui::IsRectVisible(lo, hi)) return;
    ImGui::PushFont(nullptr, font_size);
    dl->PushClipRect(lo, hi, true);
    dl->AddText(ImGui::GetFont(), ImGui::GetFontSize(), lo, color(rgb), text, nullptr, hi.x - lo.x);
    dl->PopClipRect();
    ImGui::PopFont();
}
void tc_text_at(tc_vec min, tc_vec max, const char* text, uint32_t rgb, float font_size, float align, int strike) {
    if (min.x >= max.x || min.y >= max.y || !*text) return;
    auto* dl = ImGui::GetWindowDrawList();
    const ImVec2 lo = vec(min), hi = vec(max);
    if (!ImGui::IsRectVisible(lo, hi)) return;
    ImGui::PushFont(nullptr, font_size);
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(rgb));
    const char* end = text + std::strcspn(text, "\r\n");
    const auto size = ImGui::CalcTextSize(text, end, false);
    const auto position = ImVec2(lo.x + std::max(0.0f, hi.x - lo.x - size.x)*align,
                                 lo.y + std::max(0.0f, hi.y - lo.y - size.y)*.5f);
    dl->PushClipRect(lo, hi, true);
    ImGui::RenderTextEllipsis(dl, position, hi, hi.x, text, end, &size);
    if (strike && size.x > 0) {
        const float y = std::floor(position.y + size.y * .55f);
        dl->AddLine({position.x, y}, {std::min(hi.x, position.x + size.x), y}, color(rgb), scale());
    }
    dl->PopClipRect();
    ImGui::PopStyleColor();
    ImGui::PopFont();
}
