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

extern "C" void tc_headless_end() {
    tc_end_root();
    const auto& g = *ImGui::GetCurrentContext();
    // Match tc_end_frame: targets get the release frame before rejection clears it.
    if (g.DragDropActive && g.DragDropMouseButton >= 0 && !ImGui::IsMouseDown(g.DragDropMouseButton))
        ImGui::ClearDragDrop();
    ImGui::Render();
}
