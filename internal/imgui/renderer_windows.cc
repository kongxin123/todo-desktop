#include "bridge.h"
#include <windows.h>
#include <d3d11.h>
#include <climits>
#include <cmath>
#include <cstdlib>
#include <cstring>
#include <string>
#include "imgui.h"
#include "imgui_internal.h"
#include "backends/imgui_impl_win32.h"
#include "backends/imgui_impl_dx11.h"

extern IMGUI_IMPL_API LRESULT ImGui_ImplWin32_WndProcHandler(HWND, UINT, WPARAM, LPARAM);
void tc_style(float scale);
void tc_theme(bool dark);
void tc_widgets_before_frame();
void tc_mark_pointer_canceled();
void tc_clear_pointer_canceled();
ImVec4 tc_canvas_color();

enum { font_segoe_ui = TC_FONT_COUNT, font_segoe_symbol, font_source_count };

struct font_view {
    void* bytes = nullptr;
    int size = 0;
};

struct tc_surface {
    HWND window = nullptr;
    ImGuiContext* context = nullptr;
    ID3D11Device* device = nullptr;
    ID3D11DeviceContext* gpu = nullptr;
    IDXGISwapChain* chain = nullptr;
    ID3D11RenderTargetView* target = nullptr;
    UINT width = 0, height = 0;
    ImFont* fonts[TC_FONT_COUNT]{};
    font_view font_sources[font_source_count]{};
    int font = -1;
    float scale = 0;
    tc_palette palette{};
    bool styled = false, dark = false;
    bool platform = false, renderer = false;
    // Offscreen export frame (see tc_export_begin/tc_export_end).
    bool exporting = false;
    ImVec2 saved_display{};
    ImVec2 saved_framebuffer_scale{};
    float saved_delta = 0;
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
    if (s->gpu) s->gpu->ClearState();
    release(s->target);
    release(s->chain);
    // Finish deferred destruction before a later frame creates a new swap chain.
    if (s->gpu) s->gpu->Flush();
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

static constexpr const wchar_t* font_files[font_source_count] = {
    nullptr, L"msyh.ttc", L"msyhbd.ttc", L"Deng.ttf", L"simsun.ttc", L"segoeui.ttf", L"seguisym.ttf"
};

static std::wstring system_font_path(const wchar_t* name) {
    constexpr auto size = MAX_PATH + 1;
    wchar_t win[size]{};
    const UINT length = GetWindowsDirectoryW(win, size);
    if (!length || length >= size) return {};
    std::wstring path = std::wstring(win, length) + L"\\Fonts\\" + name;
    const DWORD attrs = GetFileAttributesW(path.c_str());
    if (attrs == INVALID_FILE_ATTRIBUTES || (attrs & FILE_ATTRIBUTE_DIRECTORY)) return {};
    return path;
}

int tc_font_available(int font) {
    return font == TC_FONT_SYSTEM || (font > TC_FONT_SYSTEM && font < TC_FONT_COUNT &&
        !system_font_path(font_files[font]).empty());
}

static font_view map_font(const wchar_t* name) {
    const auto path = system_font_path(name);
    if (path.empty()) return {};
    const HANDLE file = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ | FILE_SHARE_DELETE,
                                    nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (file == INVALID_HANDLE_VALUE) return {};
    LARGE_INTEGER size{};
    HANDLE mapping = nullptr;
    if (GetFileSizeEx(file, &size) && size.QuadPart > 100 && size.QuadPart <= INT_MAX)
        mapping = CreateFileMappingW(file, nullptr, PAGE_READONLY, 0, 0, nullptr);
    CloseHandle(file);
    if (!mapping) return {};
    void* bytes = MapViewOfFile(mapping, FILE_MAP_READ, 0, 0, 0);
    CloseHandle(mapping);
    return bytes ? font_view{bytes, static_cast<int>(size.QuadPart)} : font_view{};
}

static ImFont* system_font(tc_surface* s, int source, ImFontConfig cfg) {
    auto& view = s->font_sources[source];
    if (!view.bytes) view = map_font(font_files[source]);
    if (!view.bytes) return nullptr;
    // Keep the source mapped while ImGui can rasterize new glyphs. Windows
    // supplies only pages that are used and can share them with other windows.
    cfg.FontDataOwnedByAtlas = false;
    cfg.FontDataBorrowed = true;
    if (!cfg.Name[0]) ImFormatString(cfg.Name, sizeof(cfg.Name), "%ls", font_files[source]);
    return ImGui::GetIO().Fonts->AddFontFromMemoryTTF(view.bytes, view.size, 0, &cfg);
}

static void add_fallbacks(tc_surface* s, ImFont* font, bool has_segoe = false) {
    ImFontConfig cfg;
    cfg.MergeMode = true;
    cfg.DstFont = font;
    cfg.Flags |= ImFontFlags_NoLoadError;
    // Keep the chosen face where it has a glyph, and fill gaps with the
    // standard Windows UI face (accents, Greek, Cyrillic) and symbol font.
    if (!has_segoe) system_font(s, font_segoe_ui, cfg);
    system_font(s, font_segoe_symbol, cfg);
}

static ImFont* named_font(tc_surface* s, int style) {
    auto*& font = s->fonts[style];
    if (!font) {
        ImFontConfig cfg;
        cfg.Flags |= ImFontFlags_NoLoadError;
        font = system_font(s, style, cfg);
        if (font) add_fallbacks(s, font);
    }
    return font;
}

static ImFont* surface_font(tc_surface* s, int style) {
    if (style > TC_FONT_SYSTEM && style < TC_FONT_COUNT) {
        if (auto* font = named_font(s, style)) return font;
    }
    auto*& fallback = s->fonts[TC_FONT_SYSTEM];
    if (fallback) return fallback;
    // Preserve the original preference order on existing installations.
    constexpr int order[] = {TC_FONT_YAHEI, TC_FONT_SIMSUN, TC_FONT_DENGXIAN};
    for (const auto candidate : order) {
        if (auto* font = named_font(s, candidate)) return fallback = font;
    }
    // Windows without optional Chinese fonts still gets a scalable UI face.
    ImFontConfig cfg;
    cfg.Flags |= ImFontFlags_NoLoadError;
    fallback = system_font(s, font_segoe_ui, cfg);
    const bool has_segoe = fallback != nullptr;
    if (!fallback) fallback = ImGui::GetIO().Fonts->AddFontDefault();
    if (fallback) add_fallbacks(s, fallback, has_segoe);
    return fallback;
}

static void close_surface(tc_surface* s) {
    context_guard guard(s->context);
    close_device(s);
    if (s->platform) ImGui_ImplWin32_Shutdown();
    tc_clear_pointer_canceled();
    ImGui::DestroyContext(s->context);
    if (guard.previous == s->context) guard.previous = nullptr;
    // The font atlas and its glyph loaders must stop using the views first.
    for (const auto& view : s->font_sources)
        if (view.bytes) UnmapViewOfFile(view.bytes);
    delete s;
}

tc_surface* tc_create(uintptr_t window, int eager_renderer, int32_t* error) {
    auto* s = new tc_surface;
    s->window = reinterpret_cast<HWND>(window);
    auto* previous = ImGui::GetCurrentContext();
    IMGUI_CHECKVERSION();
    s->context = ImGui::CreateContext();
    ImGui::SetCurrentContext(s->context);
    auto& io = ImGui::GetIO();
    io.UserData = &s->palette;
    io.IniFilename = nullptr;
    io.LogFilename = nullptr;
    io.ConfigFlags |= ImGuiConfigFlags_NavEnableKeyboard;
    io.ConfigMemoryCompactTimer = 15.0f;
    io.MouseDoubleClickTime = GetDoubleClickTime() / 1000.0f;
    io.MouseDoubleClickMaxDist = float(GetSystemMetrics(SM_CXDOUBLECLK)) * 0.5f;

    s->platform = ImGui_ImplWin32_Init(s->window);
    *error = E_FAIL;
    if (s->platform) *error = eager_renderer ? open_device(s) : S_OK;
    ImGui::SetCurrentContext(previous);
    if (*error < 0) { close_surface(s); return nullptr; }
    return s;
}

void tc_destroy(tc_surface* s) { if (s) close_surface(s); }

void tc_release_renderer(tc_surface* s) {
    context_guard guard(s->context);
    close_device(s);
}

intptr_t tc_message(tc_surface* s, uint32_t message, uintptr_t w, uintptr_t l) {
    context_guard guard(s->context);
    if (message == WM_KILLFOCUS ||
        (message == WM_SHOWWINDOW && w == FALSE) ||
        (message == WM_SIZE && w == SIZE_MINIMIZED)) {
        tc_mark_pointer_canceled();
    }
    return ImGui_ImplWin32_WndProcHandler(s->window, message, w, l);
}

static void apply_appearance(tc_surface* s, bool dark, int font, float scale, const tc_palette& colors) {
    const bool resized = s->scale != scale;
    if (resized) {
        tc_style(scale);
        s->scale = scale;
    }
    if (s->font != font) {
        ImGui::GetIO().FontDefault = surface_font(s, font);
        s->font = font;
    }
    if (resized || !s->styled || s->dark != dark || std::memcmp(&s->palette, &colors, sizeof(colors)) != 0) {
        s->palette = colors;
        s->dark = dark;
        s->styled = true;
        tc_theme(dark);
    }
}

int32_t tc_begin_frame(tc_surface* s, int dark, int font, float scale, const tc_palette* colors) {
    if (!IsWindowVisible(s->window) || IsIconic(s->window)) return 0;
    RECT client{};
    if (!GetClientRect(s->window, &client) || client.right <= 0 || client.bottom <= 0) return 0;
    context_guard guard(s->context);
    HRESULT hr = s->renderer ? S_OK : open_device(s);
    if (SUCCEEDED(hr)) hr = fit_device(s, client.right, client.bottom);
    if (device_lost(hr)) {
        close_device(s);
        hr = open_device(s);
        if (SUCCEEDED(hr)) hr = fit_device(s, client.right, client.bottom);
    }
    if (FAILED(hr)) return hr;
    apply_appearance(s, dark != 0, font, scale, *colors);
    ImGui_ImplDX11_NewFrame();
    ImGui_ImplWin32_NewFrame();
    tc_widgets_before_frame();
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
    const auto bg = tc_canvas_color();
    const float clear[4] = {bg.x, bg.y, bg.z, bg.w};
    s->gpu->OMSetRenderTargets(1, &s->target, nullptr);
    s->gpu->ClearRenderTargetView(s->target, clear);
    ImGui_ImplDX11_RenderDrawData(ImGui::GetDrawData());
    HRESULT hr = s->chain->Present(0, 0);
    if (device_lost(hr)) { close_device(s); hr = S_OK; } // Recreate on the next visible frame.
    ImGui::SetCurrentContext(nullptr);
    return FAILED(hr) ? hr : S_OK;
}

static constexpr int tc_export_max_dimension = D3D11_REQ_TEXTURE2D_U_OR_V_DIMENSION; // 16384

int32_t tc_export_begin(tc_surface* s, int dark, int font, float scale, const tc_palette* colors,
                        int width, int height) {
    if (!s || !s->context || !colors) return E_INVALIDARG;
    if (!(scale > 0.0f) || !std::isfinite(scale)) return E_INVALIDARG;
    if (width <= 0 || height <= 0 || width > tc_export_max_dimension || height > tc_export_max_dimension)
        return E_INVALIDARG;
    context_guard guard(s->context);
    if (s->exporting) return E_FAIL;
    HRESULT hr = s->renderer ? S_OK : open_device(s);
    if (FAILED(hr)) return hr;
    auto& io = ImGui::GetIO();
    s->saved_display = io.DisplaySize;
    s->saved_framebuffer_scale = io.DisplayFramebufferScale;
    s->saved_delta = io.DeltaTime;
    s->exporting = true;
    apply_appearance(s, dark != 0, font, scale, *colors);
    // Nothing in an export frame may be hovered, active or focused: drop any
    // queued input and the live input state, then give the frame a neutral clock.
    // NewFrame's hover pass skips the root window (NoMouseInputs) and focuses no
    // window, so clear the live UI's hover/active/focus state explicitly.
    io.ClearEventsQueue();
    io.ClearInputKeys();
    io.ClearInputMouse();
    io.DisplaySize = ImVec2(float(width), float(height));
    io.DisplayFramebufferScale = ImVec2(1.0f, 1.0f);
    io.DeltaTime = 1.0f / 60.0f;
    ImGui_ImplDX11_NewFrame();
    // No ImGui_ImplWin32_NewFrame: this is an offscreen frame, so it does not
    // read the HWND, which may be hidden or minimized.
    ImGui::NewFrame();
    ImGui::ClearActiveID();
    ImGui::SetHoveredID(0);
    ImGui::GetCurrentContext()->NavWindow = nullptr;
    ImGui::SetNextWindowPos(ImVec2(0, 0));
    ImGui::SetNextWindowSize(io.DisplaySize);
    ImGui::PushStyleVar(ImGuiStyleVar_WindowPadding, ImVec2(0, 0));
    ImGui::PushStyleVar(ImGuiStyleVar_WindowRounding, 0.0f);
    ImGui::Begin("##timeline-export", nullptr,
                 ImGuiWindowFlags_NoDecoration | ImGuiWindowFlags_NoMove | ImGuiWindowFlags_NoSavedSettings |
                     ImGuiWindowFlags_NoScrollbar | ImGuiWindowFlags_NoScrollWithMouse | ImGuiWindowFlags_NoInputs |
                     ImGuiWindowFlags_NoBackground);
    ImGui::PopStyleVar(2);
    // The Go drawing between begin and end targets this context.
    guard.previous = s->context;
    return S_OK;
}

int32_t tc_export_end(tc_surface* s, int width, int height, unsigned char** pixels) {
    if (pixels) *pixels = nullptr;
    if (!s || !s->context || !pixels) return E_INVALIDARG;
    context_guard guard(s->context);
    if (!s->exporting || !s->renderer || !s->device || !s->gpu) return E_FAIL;
    auto& io = ImGui::GetIO();
    const auto& g = *ImGui::GetCurrentContext();

    // Restore the surface to its pre-export state on every exit path.
    const auto restore = [&]() {
        io.DisplaySize = s->saved_display;
        io.DisplayFramebufferScale = s->saved_framebuffer_scale;
        io.DeltaTime = s->saved_delta;
        s->exporting = false;
        ImGui::SetCurrentContext(nullptr);
    };

    if (width <= 0 || height <= 0 || width > tc_export_max_dimension || height > tc_export_max_dimension ||
        float(width) > io.DisplaySize.x || float(height) > io.DisplaySize.y) {
        // Close the frame opened by tc_export_begin so ImGui stays usable.
        ImGui::End();
        ImGui::Render();
        restore();
        return E_INVALIDARG;
    }

    ImGui::End();
    ImGui::Render();
    ImDrawData* dd = ImGui::GetDrawData();
    if (!dd) {
        restore();
        return E_FAIL;
    }

    D3D11_TEXTURE2D_DESC desc{};
    desc.Width = UINT(width);
    desc.Height = UINT(height);
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_R8G8B8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.Usage = D3D11_USAGE_DEFAULT;
    desc.BindFlags = D3D11_BIND_RENDER_TARGET;

    ID3D11Texture2D* offscreen = nullptr;
    ID3D11RenderTargetView* rtv = nullptr;
    ID3D11Texture2D* staging = nullptr;
    HRESULT hr = s->device->CreateTexture2D(&desc, nullptr, &offscreen);
    if (SUCCEEDED(hr)) hr = s->device->CreateRenderTargetView(offscreen, nullptr, &rtv);
    if (SUCCEEDED(hr)) {
        D3D11_TEXTURE2D_DESC stage = desc;
        stage.Usage = D3D11_USAGE_STAGING;
        stage.BindFlags = 0;
        stage.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        hr = s->device->CreateTexture2D(&stage, nullptr, &staging);
    }
    if (SUCCEEDED(hr)) {
        const auto bg = tc_canvas_color();
        const float clear[4] = {bg.x, bg.y, bg.z, bg.w};
        s->gpu->OMSetRenderTargets(1, &rtv, nullptr);
        s->gpu->ClearRenderTargetView(rtv, clear);
        // ImGui_ImplDX11_RenderDrawData sets the viewport to draw_data->DisplaySize
        // (the canvas, >= the output size) and maps the orthographic projection
        // over that same size, so one display pixel is one viewport pixel. The
        // output texture therefore receives the top-left width x height region 1:1
        // and D3D clips scissor rects and the viewport to the render target bounds.
        ImGui_ImplDX11_RenderDrawData(dd);
        s->gpu->OMSetRenderTargets(0, nullptr, nullptr);
        s->gpu->CopyResource(staging, offscreen);

        D3D11_MAPPED_SUBRESOURCE mapped{};
        hr = s->gpu->Map(staging, 0, D3D11_MAP_READ, 0, &mapped);
        if (SUCCEEDED(hr)) {
            const size_t row = size_t(width) * 4;
            unsigned char* copy = static_cast<unsigned char*>(std::malloc(row * size_t(height)));
            if (!copy) {
                hr = E_OUTOFMEMORY;
            } else {
                const auto* src = static_cast<const unsigned char*>(mapped.pData);
                for (int y = 0; y < height; ++y)
                    std::memcpy(copy + row * size_t(y), src + size_t(mapped.RowPitch) * size_t(y), row);
                *pixels = copy;
            }
            s->gpu->Unmap(staging, 0);
        }
    }
    release(rtv);
    release(staging);
    release(offscreen);
    restore();
    return SUCCEEDED(hr) ? S_OK : hr;
}
