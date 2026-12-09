#include "bridge.h"
#include "imgui.h"
#include "imgui_internal.h"
#include <algorithm>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <string>

// Element Plus 2.11.8 Theme Chalk (light), not ImGui's default palette.
constexpr uint32_t white = 0xffffff, primary = 0x409eff, primary3 = 0x79bbff,
    primary7 = 0xc6e2ff, primary9 = 0xecf5ff, primaryDark = 0x337ecc,
    ink = 0x303133, regular = 0x606266, muted = 0x909399,
    border = 0xdcdfe6, divider = 0xebeef5, fill = 0xf5f7fa,
    danger = 0xf56c6c, danger3 = 0xf89898, dangerDark = 0xc45656, none = 0x01000000;

static ImU32 color(uint32_t rgb) { return IM_COL32((rgb >> 16) & 255, (rgb >> 8) & 255, rgb & 255, 255); }
static ImVec4 rgba(uint32_t rgb) { return ImGui::ColorConvertU32ToFloat4(color(rgb)); }
static float scale() { return ImGui::GetStyle().FontScaleDpi; }
static ImVec2 vec(tc_vec p) { const float s = scale(); return {p.x*s, p.y*s}; }
static tc_vec logical(ImVec2 p) { const float s = scale(); return {p.x/s, p.y/s}; }

void tc_theme(float s) {
    ImGui::StyleColorsLight();
    auto& t = ImGui::GetStyle();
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
    const auto set = [&](ImGuiCol idx, uint32_t rgb) { t.Colors[idx] = rgba(rgb); };
    set(ImGuiCol_Text, regular); set(ImGuiCol_TextDisabled, muted);
    set(ImGuiCol_WindowBg, white); set(ImGuiCol_ChildBg, white); set(ImGuiCol_PopupBg, white);
    set(ImGuiCol_Border, border);
    set(ImGuiCol_FrameBg, white); set(ImGuiCol_FrameBgHovered, white); set(ImGuiCol_FrameBgActive, white);
    set(ImGuiCol_Button, white); set(ImGuiCol_ButtonHovered, primary9); set(ImGuiCol_ButtonActive, primary7);
    set(ImGuiCol_Header, primary9); set(ImGuiCol_HeaderHovered, fill); set(ImGuiCol_HeaderActive, primary7);
    set(ImGuiCol_Separator, divider);
    t.Colors[ImGuiCol_ScrollbarBg] = ImVec4(1, 1, 1, 0);
    set(ImGuiCol_ScrollbarGrab, 0xd3d5d9); set(ImGuiCol_ScrollbarGrabHovered, 0xb1b3b8); set(ImGuiCol_ScrollbarGrabActive, muted);
    set(ImGuiCol_CheckMark, primary); set(ImGuiCol_TextSelectedBg, primary7); set(ImGuiCol_NavCursor, primary);
    set(ImGuiCol_SliderGrab, primary); set(ImGuiCol_SliderGrabActive, primaryDark);
    set(ImGuiCol_InputTextCursor, ink);
    t.Colors[ImGuiCol_ModalWindowDimBg] = ImVec4(0, 0, 0, .50f);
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

int tc_modal(const char* id, tc_vec size) {
    if (!ImGui::IsPopupOpen(id)) ImGui::OpenPopup(id);
    const ImVec2 display = ImGui::GetIO().DisplaySize, requested = vec(size);
    ImGui::SetNextWindowPos({display.x*.5f, display.y*.5f}, ImGuiCond_Always, {.5f, .5f});
    ImGui::SetNextWindowSize({std::min(requested.x, display.x - 24*scale()),
                             std::min(requested.y, display.y - 24*scale())}, ImGuiCond_Always);
    return ImGui::BeginPopupModal(id, nullptr, ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove |
        ImGuiWindowFlags_NoSavedSettings);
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
    constexpr uint32_t colors[] = {regular, muted, ink, muted, danger};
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
    uint32_t face = white, over = primary9, down = primary7, text = regular, edge = border;
    if (kind == 1) { face = edge = primary; over = primary3; down = primaryDark; text = white; }
    if (kind == 2) { face = edge = danger; over = danger3; down = dangerDark; text = white; }
    if (kind >= 3) { face = none; edge = none; text = kind == 4 ? regular : primary; }
    ImGui::PushStyleColor(ImGuiCol_Button, face == none ? ImVec4(1, 1, 1, 0) : rgba(face));
    ImGui::PushStyleColor(ImGuiCol_ButtonHovered, rgba(over));
    ImGui::PushStyleColor(ImGuiCol_ButtonActive, rgba(down));
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(text));
    ImGui::PushStyleColor(ImGuiCol_Border, edge == none ? ImVec4(1, 1, 1, 0) : rgba(edge));
    const auto padding = ImGui::GetStyle().FramePadding;
    if (width > 0) ImGui::PushStyleVar(ImGuiStyleVar_FramePadding, ImVec2(6*scale(), padding.y));
    const bool pressed = ImGui::Button(label, {width*scale(), 32*scale()});
    if (width > 0) ImGui::PopStyleVar();
    if (kind == 5) {
        const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
        ImGui::GetWindowDrawList()->AddRectFilled({lo.x, hi.y - 2 * scale()}, hi, color(primary));
    }
    ImGui::PopStyleColor(5);
    return pressed;
}
void tc_disabled(int disabled) { ImGui::BeginDisabled(disabled != 0); }
void tc_end_disabled() { ImGui::EndDisabled(); }

int tc_combo(const char* id, const char* preview, float width) {
    ImGui::SetNextItemWidth(width > 0 ? width*scale() : -FLT_MIN);
    ImGui::PushStyleColor(ImGuiCol_Text, rgba(regular));
    ImGui::PushStyleColor(ImGuiCol_ButtonHovered, rgba(fill));
    const bool open = ImGui::BeginCombo(id, preview);
    ImGui::PopStyleColor(2);
    return open;
}
void tc_end_combo() { ImGui::EndCombo(); }
int tc_option(const char* label, int selected) {
    const auto sz = ImGui::CalcTextSize(label);
    const bool picked = ImGui::Selectable("##option", selected != 0, 0, {sz.x+12*scale(), 26*scale()});
    if (selected) ImGui::SetItemDefaultFocus();
    const auto lo = ImGui::GetItemRectMin(), hi = ImGui::GetItemRectMax();
    tc_text_at(logical({lo.x + 6*scale(), lo.y}), logical({hi.x - 4*scale(), hi.y}), label,
               selected ? primary : regular, 14, 0, 0);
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
    tc_box({at.x,at.y+5}, end, *checked ? primary : white, (*checked || (hit & 4)) ? primary : border, 2);
    if (*checked) {
        tc_rule({at.x+3.5f, at.y+12}, {at.x+6, at.y+15}, white);
        tc_rule({at.x+6, at.y+15}, {at.x+10.5f, at.y+9}, white);
    }
    tc_text_at({at.x+22,at.y}, {at.x+23+text.x,at.y+24}, label, *checked ? primary : regular, 14, 0, 0);
    return (hit & 1) != 0;
}

static int resize_input(ImGuiInputTextCallbackData* d) {
    auto& text = *static_cast<std::string*>(d->UserData);
    text.resize(d->BufTextLen);
    d->Buf = text.data();
    return 0;
}
char* tc_input(const char* id, const char* value, tc_vec size, int flags, int* submitted) {
    std::string draft(value);
    ImGuiInputTextFlags mode = ImGuiInputTextFlags_CallbackResize;
    if (flags & 1) mode |= ImGuiInputTextFlags_Password;
    if (flags & 4) mode |= ImGuiInputTextFlags_ReadOnly;
    if (submitted) mode |= ImGuiInputTextFlags_EnterReturnsTrue;
    ImGui::SetNextItemWidth(size.x > 0 ? size.x*scale() : -FLT_MIN);
    const bool active = ImGui::GetActiveID() == ImGui::GetID(id);
    if (active) ImGui::PushStyleColor(ImGuiCol_Border, rgba(primary));
    const bool activated = (flags & 2)
        ? ImGui::InputTextMultiline(id, draft.data(), draft.capacity()+1,
              {size.x > 0 ? size.x*scale() : -FLT_MIN, (size.y > 0 ? size.y : 88)*scale()}, mode, resize_input, &draft)
        : ImGui::InputText(id, draft.data(), draft.capacity()+1, mode, resize_input, &draft);
    if (active) ImGui::PopStyleColor();
    // With EnterReturnsTrue the return value is submission, not a text edit.
    if (submitted) *submitted = activated;
    if (!activated && !(submitted && ImGui::IsItemEdited())) return nullptr;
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
    return (pressed ? 1 : 0) | (hover && ImGui::IsMouseClicked(ImGuiMouseButton_Left) ? 2 : 0) |
        (hover ? 4 : 0) | (ImGui::IsItemActive() ? 8 : 0) |
        (hover && ImGui::IsMouseClicked(ImGuiMouseButton_Right) ? 16 : 0) |
        (hover && ImGui::IsMouseDoubleClicked(ImGuiMouseButton_Left) ? 32 : 0) |
        (ImGui::IsItemFocused() ? 64 : 0) |
        (pressed && ImGui::IsMouseReleased(ImGuiMouseButton_Left) && !ImGui::GetIO().AppFocusLost ? 128 : 0);
}

int tc_left_press_count() { return ImGui::GetMouseClickedCount(ImGuiMouseButton_Left); }
int tc_click_area(const char* id, tc_vec min, tc_vec max) {
    const ImRect rect(vec(min), vec(max));
    if (rect.GetWidth() <= 0 || rect.GetHeight() <= 0) return 0;
    const auto key = ImGui::GetID(id);
    // Own the mouse gesture without adding content or a keyboard tab stop.
    if (!ImGui::ItemAdd(rect, key, nullptr, ImGuiItemFlags_NoNav) ||
        !ImGui::ButtonBehavior(rect, key, nullptr, nullptr, ImGuiButtonFlags_NoNavFocus)) return 0;
    constexpr auto button = ImGuiMouseButton_Left;
    const auto& io = ImGui::GetIO();
    if (!ImGui::IsMouseReleased(button) || io.AppFocusLost || ImGui::IsMouseDragPastThreshold(button)) return 0;
    // A last move and mouse-up may be processed in the same frame.
    const float dx = io.MousePos.x - io.MouseClickedPos[button].x, dy = io.MousePos.y - io.MouseClickedPos[button].y;
    return dx*dx + dy*dy < io.MouseDragThreshold*io.MouseDragThreshold;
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
    if (inside != none) dl->AddRectFilled(vec(min), vec(max), color(inside), rounding*scale());
    if (edge != none) dl->AddRect(vec(min), vec(max), color(edge), rounding*scale());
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
