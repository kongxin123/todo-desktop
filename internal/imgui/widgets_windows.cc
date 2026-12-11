#include "bridge.h"
#include "imgui.h"
#include "imgui_internal.h"
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <string>

constexpr uint32_t white = 0xffffff;
constexpr ImVec4 transparent(0, 0, 0, 0);

struct tc_palette {
    uint32_t paint[TC_PAINT_END - TC_PANEL];
    uint32_t canvas, field, pressed;
    uint32_t accent_hover, accent_pressed;
    uint32_t danger_fill, danger_hover, danger_pressed;
    uint32_t scrollbar, scrollbar_hover;
    // The appearance this palette was built for, so a context that already
    // applied it can skip rebuilding and restyling every frame.
    uint32_t accent;
    int dark;
};

// The light values retain Element Plus 2.11.8 Theme Chalk. Paint entries
// follow tc_paint: panel/text, borders/fill, accent, success, danger.
static constexpr tc_palette light{
    {0xffffff, 0x303133, 0x606266, 0x909399, 0xa8abb2,
     0xdcdfe6, 0xe4e7ed, 0xebeef5, 0xf5f7fa,
     0x409eff, 0x337ecc, 0xecf5ff, 0xd9ecff, 0x409eff,
     0x67c23a, 0xf0f9eb, 0xe1f3d8, 0xf56c6c, 0xfef0f0, 0xfde2e2},
    0xffffff, 0xffffff, 0xc6e2ff, 0x79bbff, 0x337ecc,
    0xf56c6c, 0xf89898, 0xc45656, 0xd3d5d9, 0xb1b3b8, 0, 0
};
static constexpr tc_palette night{
    {0x191c23, 0xedf0f6, 0xcbd2df, 0xa1acbe, 0x8d97aa,
     0x454d5d, 0x353c49, 0x303641, 0x252a34,
     0x80b2ff, 0xa1c6ff, 0x202d43, 0x3a5278, 0x2b60ae,
     0x91d6a0, 0x22372d, 0x365744, 0xffa4af, 0x3e2a32, 0x613945},
    0x101216, 0x14171d, 0x31496b, 0x2f67b4, 0x204d8e,
    0xa0374b, 0xb14659, 0x782937, 0x4a5364, 0x667185, 0, 1
};

static const tc_palette& palette() {
    const auto* p = static_cast<const tc_palette*>(ImGui::GetIO().UserData);
    return p ? *p : light;
}
static ImU32 color(uint32_t rgb) {
    if (rgb >= TC_PANEL && rgb < TC_PAINT_END) rgb = palette().paint[rgb - TC_PANEL];
    return IM_COL32((rgb >> 16) & 255, (rgb >> 8) & 255, rgb & 255, 255);
}
static ImVec4 rgba(uint32_t rgb) { return ImGui::ColorConvertU32ToFloat4(color(rgb)); }
static float scale() { return ImGui::GetStyle().FontScaleDpi; }
static ImVec2 vec(tc_vec p) { const float s = scale(); return {p.x*s, p.y*s}; }
static tc_vec logical(ImVec2 p) { const float s = scale(); return {p.x/s, p.y/s}; }

static uint32_t mix(uint32_t a, uint32_t b, float t) {
    const auto ch = [&](int shift) { return uint32_t(std::lround(((a >> shift) & 255) * (1 - t) + ((b >> shift) & 255) * t)); };
    return (ch(16) << 16) | (ch(8) << 8) | ch(0);
}

static float relative_luminance(uint32_t rgb) {
    const auto lin = [](float c) { return c <= 0.04045f ? c / 12.92f : std::pow((c + 0.055f) / 1.055f, 2.4f); };
    return .2126f * lin(((rgb >> 16) & 255) / 255.0f) + .7152f * lin(((rgb >> 8) & 255) / 255.0f) + .0722f * lin((rgb & 255) / 255.0f);
}

// Derive the five accent roles from a single user color the way Element Plus
// Theme Chalk does: the accent itself paints lines, checkmarks and focus
// rings; the text role is a readable accent ink; the soft and edge roles tint
// toward the surface (white on light, black on night); the fill role is the
// primary-button face, kept dark enough for its white label. Hover lightens
// the fill and pressed darkens it. Success and danger keep their semantic
// colors so they still read as "done" and "overdue" whatever accent the user
// picked.
static tc_palette build_accent(const tc_palette& base, uint32_t accent) {
    const bool dark = base.dark != 0;
    const uint32_t surface = dark ? 0x000000u : 0xffffffu;
    tc_palette p = base;
    // The primary button carries a white label, so its face is darkened until
    // white text has at least a 4.5:1 contrast (relative luminance <= 0.183).
    // A mid-tone accent is only nudged; a pale one is darkened further.
    uint32_t fill = accent;
    for (float t = 0; t < .8f && relative_luminance(fill) > .183f; t += .05f) {
        fill = mix(accent, 0x000000, t);
    }
    p.paint[TC_ACCENT - TC_PANEL] = accent;
    p.paint[TC_ACCENT_TEXT - TC_PANEL] = dark ? mix(accent, 0xffffff, .35f) : mix(accent, 0x000000, .2f);
    p.paint[TC_ACCENT_SOFT - TC_PANEL] = mix(accent, surface, .9f);
    p.paint[TC_ACCENT_EDGE - TC_PANEL] = mix(accent, surface, .8f);
    p.paint[TC_ACCENT_FILL - TC_PANEL] = fill;
    p.accent_hover = mix(fill, 0xffffff, dark ? .15f : .2f);
    p.accent_pressed = mix(fill, 0x000000, .2f);
    p.accent = accent;
    return p;
}

static void apply_style(const tc_palette& p, bool dark) {
    auto& t = ImGui::GetStyle();
    if (dark) ImGui::StyleColorsDark(&t);
    else ImGui::StyleColorsLight(&t);
    const auto set = [&](ImGuiCol idx, uint32_t rgb) { t.Colors[idx] = rgba(rgb); };
    set(ImGuiCol_Text, TC_TEXT); set(ImGuiCol_TextDisabled, TC_MUTED);
    set(ImGuiCol_WindowBg, p.canvas); set(ImGuiCol_PopupBg, TC_PANEL);
    t.Colors[ImGuiCol_ChildBg] = transparent;
    set(ImGuiCol_Border, TC_BORDER);
    set(ImGuiCol_FrameBg, p.field); set(ImGuiCol_FrameBgHovered, p.field); set(ImGuiCol_FrameBgActive, p.field);
    set(ImGuiCol_Button, TC_PANEL); set(ImGuiCol_ButtonHovered, TC_ACCENT_SOFT); set(ImGuiCol_ButtonActive, p.pressed);
    set(ImGuiCol_Header, TC_ACCENT_SOFT); set(ImGuiCol_HeaderHovered, TC_FILL); set(ImGuiCol_HeaderActive, p.pressed);
    set(ImGuiCol_Separator, TC_DIVIDER);
    t.Colors[ImGuiCol_ScrollbarBg] = transparent;
    set(ImGuiCol_ScrollbarGrab, p.scrollbar); set(ImGuiCol_ScrollbarGrabHovered, p.scrollbar_hover); set(ImGuiCol_ScrollbarGrabActive, TC_MUTED);
    set(ImGuiCol_CheckMark, TC_ACCENT); set(ImGuiCol_TextSelectedBg, p.pressed); set(ImGuiCol_NavCursor, TC_ACCENT);
    set(ImGuiCol_SliderGrab, TC_ACCENT); set(ImGuiCol_SliderGrabActive, TC_ACCENT_TEXT);
    set(ImGuiCol_InputTextCursor, TC_INK);
    t.Colors[ImGuiCol_ModalWindowDimBg] = ImVec4(0, 0, 0, dark ? .65f : .50f);
}

// Each context owns its palette copy, so changing the accent in one window
// cannot leave another window's style showing the previous colors.
void tc_theme(bool dark, uint32_t accent) {
    auto& io = ImGui::GetIO();
    auto* slot = static_cast<tc_palette*>(io.UserData);
    if (slot && slot->accent == accent && (slot->dark != 0) == dark) return;
    if (!slot) {
        slot = new tc_palette;
        io.UserData = slot;
    }
    *slot = accent == 0 ? (dark ? night : light) : build_accent(dark ? night : light, accent);
    slot->accent = accent;
    slot->dark = dark ? 1 : 0;
    apply_style(*slot, dark);
}

// Release the palette when its ImGui context is destroyed.
void tc_theme_release() {
    auto& io = ImGui::GetIO();
    delete static_cast<tc_palette*>(io.UserData);
    io.UserData = nullptr;
}

ImVec4 tc_canvas_color() { return ImGui::GetStyle().Colors[ImGuiCol_WindowBg]; }

void tc_style(float s) {
    auto& t = ImGui::GetStyle();
    // Rebuild from logical dimensions so changing size never compounds scaling.
    t = ImGuiStyle{};
    // Keep the palette, but mark it stale: the reset cleared its ImGui colors,
    // so the next tc_theme call must reapply the style even for the same theme.
    if (auto* p = static_cast<tc_palette*>(ImGui::GetIO().UserData)) p->accent = ~0u;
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
    const ImVec2 p = ImGui::GetIO().MousePos;
    return {p.x, p.y};
}
// Distance within which a second click still counts as a double-click.
float tc_mouse_click_slop() { return ImGui::GetIO().MouseDoubleClickMaxDist; }
// Whether the left button is held, for drags that run outside any item.
int tc_mouse_down() { return ImGui::IsMouseDown(ImGuiMouseButton_Left) ? 1 : 0; }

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
    if (!(flags & 8)) ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0));
    const bool shown = ImGui::BeginChild(id, vec(size), child, window);
    if (!(flags & 8)) ImGui::PopStyleVar();
    return shown;
}
void tc_end_child() { ImGui::EndChild(); }
void tc_set_scroll_x(float offset) { ImGui::SetScrollX(offset * scale()); }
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
    uint32_t face = TC_PANEL, over = TC_ACCENT_SOFT, down = p.pressed, text = TC_TEXT, edge = TC_BORDER;
    if (kind == 1) { face = edge = TC_ACCENT_FILL; over = p.accent_hover; down = p.accent_pressed; text = white; }
    if (kind == 2) { face = edge = p.danger_fill; over = p.danger_hover; down = p.danger_pressed; text = white; }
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

int tc_icon_button(const char* label, int icon) {
    ImGui::PushID(label);
    const bool pressed = tc_button("##icon", 32, 0);
    ImGui::PopID();
    if (!ImGui::IsItemVisible()) return pressed;

    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    const ImVec2 center((lo.x + hi.x) * .5f, (lo.y + hi.y) * .5f);
    const float s = scale(), stroke = 1.5f * s;
    const auto point = [&](float x, float y) { return ImVec2(center.x + x*s, center.y + y*s); };
    const bool hot = ImGui::IsItemHovered();
    const auto ink = ImGui::GetColorU32(rgba(icon == TC_ICON_ADD || hot ? TC_ACCENT_TEXT : TC_TEXT));
    auto* draw = ImGui::GetWindowDrawList();
    if (icon == TC_ICON_ADD) {
        draw->AddLine(point(-6, 0), point(6, 0), ink, stroke);
        draw->AddLine(point(0, -6), point(0, 6), ink, stroke);
    } else if (icon == TC_ICON_INFO) {
        // A stroked lowercase i: a dot above a vertical stem.
        draw->AddCircleFilled(point(0, -5.4f), 1.35f*s, ink);
        draw->AddLine(point(0, -1.6f), point(0, 6), ink, stroke);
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
    if (hot) ImGui::SetMouseCursor(ImGuiMouseCursor_Hand);
    tc_tip(label);
    return pressed;
}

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
    tc_box({at.x,at.y+5}, end, *checked ? TC_ACCENT_FILL : palette().field,
           (*checked || (hit & 4)) ? TC_ACCENT : TC_BORDER, 2);
    if (*checked) {
        tc_rule({at.x+3.5f, at.y+12}, {at.x+6, at.y+15}, white);
        tc_rule({at.x+6, at.y+15}, {at.x+10.5f, at.y+9}, white);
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

char* tc_input(const char* id, const char* value, tc_vec size, int flags, int* submitted) {
    const bool multiline = (flags & 2) != 0, split = multiline && submitted;
    // Flag 8: a multi-line field inside a form, where Enter only adds a line.
    const bool lines = split || ((flags & 8) != 0 && multiline);
    tc_split_input field;
    std::string draft(value);
    ImGuiInputTextFlags mode = ImGuiInputTextFlags_CallbackResize;
    if (flags & 1) mode |= ImGuiInputTextFlags_Password;
    if (flags & 4) mode |= ImGuiInputTextFlags_ReadOnly;
    if (lines) mode |= ImGuiInputTextFlags_CallbackAlways;
    // Split fields report Enter from the callback instead: EnterReturnsTrue
    // would also deactivate the field on Alt+Enter.
    if (submitted && !split) mode |= ImGuiInputTextFlags_EnterReturnsTrue;
    ImGui::SetNextItemWidth(size.x > 0 ? size.x*scale() : -FLT_MIN);
    const bool active = ImGui::GetActiveID() == ImGui::GetID(id);
    if (active) ImGui::PushStyleColor(ImGuiCol_Border, rgba(TC_ACCENT));
    bool activated = false, split_submitted = false;
    int* submit_flag = submitted;
    if (submitted) *submitted = 0;
    if (lines) {
        field.text = value;
        activated = ImGui::InputTextMultiline(id, field.text.data(), field.text.capacity()+1,
            {size.x > 0 ? size.x*scale() : -FLT_MIN, (size.y > 0 ? size.y : 88)*scale()}, mode, split_input, &field);
        draft = field.text;
        if (field.submit) {
            // CallbackAlways replaces EnterReturnsTrue for this field, so the
            // submit is reported here instead of the widget return value.
            split_submitted = true;
            if (!draft.empty() && draft.back() == '\n') draft.pop_back();
        }
    } else {
        activated = multiline
            ? ImGui::InputTextMultiline(id, draft.data(), draft.capacity()+1,
                  {size.x > 0 ? size.x*scale() : -FLT_MIN, (size.y > 0 ? size.y : 88)*scale()}, mode, resize_input, &draft)
            : ImGui::InputText(id, draft.data(), draft.capacity()+1, mode, resize_input, &draft);
    }
    if (active) ImGui::PopStyleColor();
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
int tc_color_picker(const char* id, uint32_t* rgb) {
    const auto c = rgba(*rgb);
    float v[] = {c.x,c.y,c.z};
    ImGui::SetNextItemWidth(200 * scale());
    if (!ImGui::ColorPicker3(id, v, ImGuiColorEditFlags_NoInputs | ImGuiColorEditFlags_NoSidePreview |
                                    ImGuiColorEditFlags_NoLabel | ImGuiColorEditFlags_PickerHueBar)) return 0;
    const auto out = ImGui::ColorConvertFloat4ToU32({v[0],v[1],v[2],1});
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
        (ImGui::GetIO().NavVisible ? 256 : 0);
}

int tc_left_press_count() { return ImGui::GetMouseClickedCount(ImGuiMouseButton_Left); }

// The wheel delta of this frame, signed toward positive scrolling (up/right).
// A window whose content has its own scrollbar consumes the wheel itself; a
// caller that turns the wheel into a date change must not also scroll it.
float tc_wheel() { return ImGui::GetIO().MouseWheel; }
int tc_window_scrolled() {
    const auto& g = *ImGui::GetCurrentContext();
    return g.WheelingWindow != nullptr && g.WheelingWindow->ScrollMax.y > 0 ? 1 : 0;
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
