#include "bridge.h"
#include <windows.h>
#include <d3d11.h>
#include <string>
#include "imgui.h"
#include "imgui_internal.h"
#include "backends/imgui_impl_win32.h"
#include "backends/imgui_impl_dx11.h"

extern IMGUI_IMPL_API LRESULT ImGui_ImplWin32_WndProcHandler(HWND, UINT, WPARAM, LPARAM);
void tc_theme(float scale);

struct tc_surface {
    HWND window = nullptr;
    ImGuiContext* context = nullptr;
    ID3D11Device* device = nullptr;
    ID3D11DeviceContext* gpu = nullptr;
    IDXGISwapChain* chain = nullptr;
    ID3D11RenderTargetView* target = nullptr;
    UINT width = 0, height = 0;
    bool platform = false, renderer = false;
};

struct context_guard {
    ImGuiContext* previous = ImGui::GetCurrentContext();
    explicit context_guard(ImGuiContext* current) { ImGui::SetCurrentContext(current); }
    ~context_guard() { ImGui::SetCurrentContext(previous); }
};

template<typename T> static void release(T*& object) {
    if (object) { object->Release(); object = nullptr; }
}

static void close_device(tc_surface* s) {
    if (s->renderer) { ImGui_ImplDX11_Shutdown(); s->renderer = false; }
    if (s->gpu) s->gpu->OMSetRenderTargets(0, nullptr, nullptr);
    release(s->target);
    release(s->chain);
    release(s->gpu);
    release(s->device);
    s->width = s->height = 0;
}

static HRESULT open_device(tc_surface* s) {
    DXGI_SWAP_CHAIN_DESC d{};
    d.BufferDesc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    d.SampleDesc.Count = 1;
    d.BufferUsage = DXGI_USAGE_RENDER_TARGET_OUTPUT;
    d.BufferCount = 2;
    d.OutputWindow = s->window;
    d.Windowed = TRUE;
    d.SwapEffect = DXGI_SWAP_EFFECT_DISCARD;
    HRESULT hr = E_FAIL;
    const D3D_DRIVER_TYPE drivers[] = { D3D_DRIVER_TYPE_HARDWARE, D3D_DRIVER_TYPE_WARP };
    for (const auto driver : drivers) {
        hr = D3D11CreateDeviceAndSwapChain(nullptr, driver, nullptr, 0, nullptr, 0, D3D11_SDK_VERSION,
                                           &d, &s->chain, &s->device, nullptr, &s->gpu);
        if (SUCCEEDED(hr)) break;
        close_device(s);
    }
    if (FAILED(hr)) return hr;
    IDXGIFactory* factory = nullptr;
    if (SUCCEEDED(s->chain->GetParent(IID_PPV_ARGS(&factory)))) {
        // Win32 owns maximize/restore. Don't let DXGI turn Alt+Enter into fullscreen.
        factory->MakeWindowAssociation(s->window, DXGI_MWA_NO_ALT_ENTER);
        release(factory);
    }
    s->renderer = ImGui_ImplDX11_Init(s->device, s->gpu);
    return s->renderer ? S_OK : E_FAIL;
}

static HRESULT fit_device(tc_surface* s, UINT w, UINT h) {
    if (s->target && w == s->width && h == s->height) return S_OK;
    s->gpu->OMSetRenderTargets(0, nullptr, nullptr);
    release(s->target);
    HRESULT hr = s->chain->ResizeBuffers(0, w, h, DXGI_FORMAT_UNKNOWN, 0);
    if (FAILED(hr)) return hr;
    ID3D11Texture2D* image = nullptr;
    hr = s->chain->GetBuffer(0, IID_PPV_ARGS(&image));
    if (FAILED(hr)) return hr;
    hr = s->device->CreateRenderTargetView(image, nullptr, &s->target);
    release(image);
    if (SUCCEEDED(hr)) { s->width = w; s->height = h; }
    return hr;
}

static bool device_lost(HRESULT hr) {
    return hr == DXGI_ERROR_DEVICE_REMOVED || hr == DXGI_ERROR_DEVICE_RESET;
}

static ImFont* system_font(const wchar_t* name, const ImFontConfig* config = nullptr) {
    constexpr auto size = MAX_PATH + 1;
    wchar_t win[size]{};
    const UINT length = GetWindowsDirectoryW(win, size);
    if (!length || length >= size) return nullptr;
    const std::wstring path = std::wstring(win, length) + L"\\Fonts\\" + name;
    const int length_utf8 = WideCharToMultiByte(CP_UTF8, 0, path.c_str(), -1, nullptr, 0, nullptr, nullptr);
    if (!length_utf8 || GetFileAttributesW(path.c_str()) == INVALID_FILE_ATTRIBUTES) return nullptr;
    std::string utf8(length_utf8, '\0');
    WideCharToMultiByte(CP_UTF8, 0, path.c_str(), -1, utf8.data(), length_utf8, nullptr, nullptr);
    // Dear ImGui 1.92 loads glyphs on demand, including for arbitrary task text.
    return ImGui::GetIO().Fonts->AddFontFromFileTTF(utf8.c_str(), 0, config);
}

static void close_surface(tc_surface* s) {
    context_guard guard(s->context);
    close_device(s);
    if (s->platform) ImGui_ImplWin32_Shutdown();
    ImGui::DestroyContext(s->context);
    if (guard.previous == s->context) guard.previous = nullptr;
    delete s;
}

tc_surface* tc_create(uintptr_t window, int dpi, int32_t* error) {
    auto* s = new tc_surface;
    s->window = reinterpret_cast<HWND>(window);
    auto* previous = ImGui::GetCurrentContext();
    IMGUI_CHECKVERSION();
    s->context = ImGui::CreateContext();
    ImGui::SetCurrentContext(s->context);
    auto& io = ImGui::GetIO();
    io.IniFilename = nullptr;
    io.LogFilename = nullptr;
    io.ConfigFlags |= ImGuiConfigFlags_NavEnableKeyboard;
    io.ConfigMemoryCompactTimer = 15.0f;
    io.MouseDoubleClickTime = GetDoubleClickTime() / 1000.0f;
    io.MouseDoubleClickMaxDist = float(GetSystemMetrics(SM_CXDOUBLECLK)) * 0.5f;
    tc_theme(dpi / 96.0f);
    if (!system_font(L"msyh.ttc") && !system_font(L"simsun.ttc") && !system_font(L"Deng.ttf")) {
        // Keep startup diagnostics legible even on a Windows install without CJK fonts.
        ImFontConfig cfg;
        cfg.Flags |= ImFontFlags_NoLoadError;
        io.Fonts->AddFontDefault(&cfg);
    }
    ImFontConfig symbols;
    symbols.MergeMode = true;
    symbols.Flags |= ImFontFlags_NoLoadError;
    system_font(L"seguisym.ttf", &symbols);

    s->platform = ImGui_ImplWin32_Init(s->window);
    *error = s->platform ? open_device(s) : E_FAIL;
    ImGui::SetCurrentContext(previous);
    if (*error < 0) { close_surface(s); return nullptr; }
    return s;
}

void tc_destroy(tc_surface* s) { if (s) close_surface(s); }

intptr_t tc_message(tc_surface* s, uint32_t message, uintptr_t w, uintptr_t l) {
    context_guard guard(s->context);
    return ImGui_ImplWin32_WndProcHandler(s->window, message, w, l);
}

int32_t tc_begin_frame(tc_surface* s) {
    if (!IsWindowVisible(s->window) || IsIconic(s->window)) return 0;
    RECT client{};
    if (!GetClientRect(s->window, &client) || client.right <= 0 || client.bottom <= 0) return 0;
    context_guard guard(s->context);
    HRESULT hr = s->renderer ? fit_device(s, client.right, client.bottom) : open_device(s);
    if (device_lost(hr)) { close_device(s); hr = open_device(s); }
    if (SUCCEEDED(hr)) hr = fit_device(s, client.right, client.bottom);
    if (FAILED(hr)) return hr;
    ImGui_ImplDX11_NewFrame();
    ImGui_ImplWin32_NewFrame();
    ImGui::NewFrame();
    if (ImGui::GetIO().AppFocusLost && ImGui::IsDragDropActive()) {
        // Focus loss clears mouse state; that must not count as a drop.
        ImGui::ClearActiveID();
        ImGui::ClearDragDrop();
    }
    // The Go widgets between begin and end target this context.
    guard.previous = s->context;
    return 1;
}

int32_t tc_end_frame(tc_surface* s) {
    const auto& g = *ImGui::GetCurrentContext();
    // After checking the drop targets, discard a rejected/released payload so
    // it cannot carry over into the next click.
    if (g.DragDropActive && g.DragDropMouseButton >= 0 && !ImGui::IsMouseDown(g.DragDropMouseButton))
        ImGui::ClearDragDrop();
    ImGui::Render();
    const float white[4] = {1, 1, 1, 1};
    s->gpu->OMSetRenderTargets(1, &s->target, nullptr);
    s->gpu->ClearRenderTargetView(s->target, white);
    ImGui_ImplDX11_RenderDrawData(ImGui::GetDrawData());
    HRESULT hr = s->chain->Present(0, 0);
    if (device_lost(hr)) { close_device(s); hr = S_OK; } // Recreate on the next visible frame.
    ImGui::SetCurrentContext(nullptr);
    return FAILED(hr) ? hr : S_OK;
}
