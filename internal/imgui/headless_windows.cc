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
    auto* h = new headless_context;
    h->context = ImGui::CreateContext();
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
    return h;
}

extern "C" void tc_headless_destroy(void* context) {
    auto* h = static_cast<headless_context*>(context);
    ImGui::DestroyContext(h->context);
    delete h;
}

extern "C" void tc_headless_begin(void* context, float x, float y, int down) {
    ImGui::SetCurrentContext(static_cast<headless_context*>(context)->context);
    auto& io = ImGui::GetIO();
    io.AddMousePosEvent(x, y);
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
