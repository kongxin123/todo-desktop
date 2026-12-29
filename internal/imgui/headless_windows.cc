//go:build imguitest

#include "bridge.h"
#include "imgui.h"
#include "imgui_internal.h"

void tc_style(float scale);
void tc_theme(bool dark);
void tc_widgets_before_frame();

struct headless_context {
    ImGuiContext* context;
    tc_palette palette{};
};

extern "C" void* tc_headless_create() {
    auto* previous = ImGui::GetCurrentContext();
    auto* h = new headless_context;
    h->context = ImGui::CreateContext();
    ImGui::SetCurrentContext(h->context);
    auto& io = ImGui::GetIO();
    io.IniFilename = nullptr;
    io.LogFilename = nullptr;
    io.UserData = &h->palette;
    io.DisplaySize = {1000, 700};
    io.DeltaTime = 1.0f / 60;
    io.ConfigInputTrickleEventQueue = false;
    unsigned char* pixels;
    int width, height;
    io.Fonts->GetTexDataAsRGBA32(&pixels, &width, &height);
    tc_style(1);
    tc_theme(false);
    if (previous) ImGui::SetCurrentContext(previous);
    return h;
}

extern "C" void tc_headless_destroy(void* context) {
    auto* h = static_cast<headless_context*>(context);
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(h->context);
    tc_clear_pointer_canceled();
    ImGui::DestroyContext(h->context);
    ImGui::SetCurrentContext(previous == h->context ? nullptr : previous);
    delete h;
}

extern "C" void tc_headless_configure(void* context, tc_vec size, float scale) {
    auto* h = static_cast<headless_context*>(context);
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(h->context);
    IM_ASSERT(!ImGui::GetCurrentContext()->WithinFrameScope);
    ImGui::GetIO().DisplaySize = {size.x, size.y};
    tc_style(scale);
    tc_theme(false);
    ImGui::SetCurrentContext(previous);
}

extern "C" void tc_headless_wheel(void* context, float x, float y) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    ImGui::GetIO().AddMouseWheelEvent(x, y);
    ImGui::SetCurrentContext(previous);
}

extern "C" void tc_headless_shift(void* context, int down) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    ImGui::GetIO().AddKeyEvent(ImGuiMod_Shift, down != 0);
    ImGui::SetCurrentContext(previous);
}

extern "C" void tc_headless_ctrl(void* context, int down) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    ImGui::GetIO().AddKeyEvent(ImGuiMod_Ctrl, down != 0);
    ImGui::SetCurrentContext(previous);
}

extern "C" void tc_headless_begin(void* context, float x, float y, int down) {
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    auto& io = ImGui::GetIO();
    const float scale = ImGui::GetStyle().FontScaleDpi;
    io.AddMousePosEvent(x * scale, y * scale);
    io.AddMouseButtonEvent(ImGuiMouseButton_Left, down != 0);
    tc_widgets_before_frame();
    ImGui::NewFrame();
    tc_root();
}

extern "C" int tc_headless_vertex_count(void* context) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    const auto* data = ImGui::GetDrawData();
    const int count = data ? data->TotalVtxCount : 0;
    ImGui::SetCurrentContext(previous);
    return count;
}

// Test-only inspection of solid fills, in submitted order. Glyphs use font
// atlas UVs and are deliberately excluded; clipping matches the renderer scissor.
extern "C" int tc_headless_solid_paints_at(void* context, tc_vec point, uint32_t* colors, int capacity) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    const auto* data = ImGui::GetDrawData();
    const float scale = ImGui::GetStyle().FontScaleDpi;
    const ImVec2 p(point.x * scale, point.y * scale);
    const ImVec2 white = ImGui::GetIO().Fonts->TexUvWhitePixel;
    int count = 0;
    if (data) for (const auto* list : data->CmdLists) {
        for (const auto& cmd : list->CmdBuffer) {
            if (cmd.UserCallback || p.x < cmd.ClipRect.x || p.y < cmd.ClipRect.y || p.x >= cmd.ClipRect.z || p.y >= cmd.ClipRect.w) continue;
            for (unsigned i = 0; i + 2 < cmd.ElemCount; i += 3) {
                const auto& a = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i]];
                const auto& b = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i + 1]];
                const auto& c = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i + 2]];
                if (a.col != b.col || a.col != c.col || (a.col >> IM_COL32_A_SHIFT) != 255 ||
                    a.uv.x != white.x || a.uv.y != white.y || b.uv.x != white.x || b.uv.y != white.y || c.uv.x != white.x || c.uv.y != white.y) continue;
                const auto cross = [](ImVec2 x, ImVec2 y, ImVec2 z) { return (x.x-z.x)*(y.y-z.y) - (y.x-z.x)*(x.y-z.y); };
                const float d1 = cross(p, a.pos, b.pos), d2 = cross(p, b.pos, c.pos), d3 = cross(p, c.pos, a.pos);
                if (((d1 < 0) || (d2 < 0) || (d3 < 0)) && ((d1 > 0) || (d2 > 0) || (d3 > 0))) continue;
                if (count < capacity) colors[count] = (((a.col >> IM_COL32_R_SHIFT) & 255) << 16) |
                    (((a.col >> IM_COL32_G_SHIFT) & 255) << 8) | ((a.col >> IM_COL32_B_SHIFT) & 255);
                ++count;
            }
        }
    }
    ImGui::SetCurrentContext(previous);
    return count;
}

// Observe submitted glyph quads without depending on a graphics device or font
// rasterization. Fills and baked antialiased lines have zero-area UV triangles.
extern "C" int tc_headless_glyph_bounds(void* context, tc_vec min, tc_vec max, tc_vec* out_min, tc_vec* out_max) {
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    const auto* data = ImGui::GetDrawData();
    const float scale = ImGui::GetStyle().FontScaleDpi;
    const ImVec2 lo(min.x * scale, min.y * scale), hi(max.x * scale, max.y * scale);
    ImVec2 bounds_min = hi, bounds_max = lo;
    bool found = false;
    if (data) for (const auto* list : data->CmdLists) {
        for (const auto& cmd : list->CmdBuffer) {
            if (cmd.UserCallback) continue;
            for (unsigned i = 0; i + 2 < cmd.ElemCount; i += 3) {
                const auto& a = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i]];
                const auto& b = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i + 1]];
                const auto& c = list->VtxBuffer[cmd.VtxOffset + list->IdxBuffer[cmd.IdxOffset + i + 2]];
                const float uv_area = (b.uv.x-a.uv.x)*(c.uv.y-a.uv.y) - (b.uv.y-a.uv.y)*(c.uv.x-a.uv.x);
                if ((a.col >> IM_COL32_A_SHIFT) == 0 || uv_area == 0) continue;
                const ImVec2 clipped_min(
                    ImMax(ImMax(lo.x, cmd.ClipRect.x), ImMin(a.pos.x, ImMin(b.pos.x, c.pos.x))),
                    ImMax(ImMax(lo.y, cmd.ClipRect.y), ImMin(a.pos.y, ImMin(b.pos.y, c.pos.y))));
                const ImVec2 clipped_max(
                    ImMin(ImMin(hi.x, cmd.ClipRect.z), ImMax(a.pos.x, ImMax(b.pos.x, c.pos.x))),
                    ImMin(ImMin(hi.y, cmd.ClipRect.w), ImMax(a.pos.y, ImMax(b.pos.y, c.pos.y))));
                if (clipped_min.x >= clipped_max.x || clipped_min.y >= clipped_max.y) continue;
                bounds_min = ImMin(bounds_min, clipped_min);
                bounds_max = ImMax(bounds_max, clipped_max);
                found = true;
            }
        }
    }
    if (found) {
        *out_min = {bounds_min.x / scale, bounds_min.y / scale};
        *out_max = {bounds_max.x / scale, bounds_max.y / scale};
    }
    ImGui::SetCurrentContext(previous);
    return found;
}

extern "C" void tc_headless_theme(void* context, int dark, const tc_palette* palette) {
    auto* h = static_cast<headless_context*>(context);
    auto* previous = ImGui::GetCurrentContext();
    ImGui::SetCurrentContext(h->context);
    h->palette = *palette;
    tc_theme(dark != 0);
    ImGui::SetCurrentContext(previous);
}

extern "C" void tc_headless_end() {
    tc_end_root();
    const auto& g = *ImGui::GetCurrentContext();
    // Match tc_end_frame: targets get the release frame before rejection clears it.
    if (g.DragDropActive && g.DragDropMouseButton >= 0 && !ImGui::IsMouseDown(g.DragDropMouseButton))
        ImGui::ClearDragDrop();
    ImGui::Render();
}
