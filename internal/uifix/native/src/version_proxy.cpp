#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <bcrypt.h>
#include <cstdint>
#include <cstdlib>
#include <cstring>
#include <cwchar>
#include <memory>
#include <new>
#include <string>
#include "cache_protocol.h"

static HMODULE selfModule;
static INIT_ONCE versionOnce = INIT_ONCE_STATIC_INIT;
static HMODULE systemVersion;
static const char* exports[] = {
    "GetFileVersionInfoA", "GetFileVersionInfoByHandle", "GetFileVersionInfoExA",
    "GetFileVersionInfoExW", "GetFileVersionInfoSizeA", "GetFileVersionInfoSizeExA",
    "GetFileVersionInfoSizeExW", "GetFileVersionInfoSizeW", "GetFileVersionInfoW",
    "VerFindFileA", "VerFindFileW", "VerInstallFileA", "VerInstallFileW",
    "VerLanguageNameA", "VerLanguageNameW", "VerQueryValueA", "VerQueryValueW"
};
static BOOL CALLBACK loadVersion(PINIT_ONCE, PVOID, PVOID*) {
    wchar_t path[MAX_PATH];
    const UINT size = GetSystemDirectoryW(path, MAX_PATH);
    if (!size || size + 13 >= MAX_PATH) return FALSE;
    wcscat_s(path, L"\\version.dll");
    systemVersion = LoadLibraryExW(path, nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    return systemVersion != nullptr;
}
extern "C" void* ResolveVersionProc(unsigned index) {
    if (index >= _countof(exports) || !InitOnceExecuteOnce(&versionOnce, loadVersion, nullptr, nullptr))
        RaiseFailFastException(nullptr, nullptr, 0);
    auto proc = GetProcAddress(systemVersion, exports[index]);
    if (!proc) RaiseFailFastException(nullptr, nullptr, 0);
    return reinterpret_cast<void*>(proc);
}

#pragma pack(push, 1)
struct Configuration {
    char magic[16];
    uint32_t version, count;
    unsigned char hashes[3][32]; // Engine DJ.exe, Qt6Core.dll, Qt6Network.dll
    uint32_t callers[16];
    unsigned char payloadHash[32];
    uint64_t payloadSize;
    unsigned char checksum[32];
};
#pragma pack(pop)
static_assert(sizeof(Configuration) == 256);

bool HashFileHandleSha256(HANDLE file, uint64_t length, unsigned char* output) {
    constexpr size_t bufferSize = 65536;
    std::unique_ptr<unsigned char[]> buffer(new (std::nothrow) unsigned char[bufferSize]);
    if (!buffer) return false;
    BCRYPT_ALG_HANDLE algorithm = nullptr;
    BCRYPT_HASH_HANDLE digest = nullptr;
    if (BCryptOpenAlgorithmProvider(&algorithm, BCRYPT_SHA256_ALGORITHM, nullptr, 0) < 0) return false;
    bool ok = BCryptCreateHash(algorithm, &digest, nullptr, 0, nullptr, 0, 0) >= 0;
    while (ok && length) {
        DWORD read = 0;
        const DWORD chunk = length < bufferSize ? static_cast<DWORD>(length) : static_cast<DWORD>(bufferSize);
        ok = ReadFile(file, buffer.get(), chunk, &read, nullptr) && read == chunk;
        if (ok) ok = BCryptHashData(digest, buffer.get(), read, 0) >= 0;
        length -= read;
    }
    if (ok) ok = BCryptFinishHash(digest, output, 32, 0) >= 0;
    if (digest) BCryptDestroyHash(digest);
    BCryptCloseAlgorithmProvider(algorithm, 0);
    return ok;
}

static std::wstring queryModulePath(HMODULE module) {
    size_t capacity = 512;
    while (capacity <= 32768) {
        std::wstring path(capacity, L'\0');
        const DWORD copied = GetModuleFileNameW(module, path.data(), static_cast<DWORD>(capacity));
        if (copied == 0) return {};
        if (copied < capacity) {
            path.resize(copied);
            return path;
        }
        capacity *= 2;
    }
    return {};
}

static bool matches(const std::wstring& path, const unsigned char* expected) {
    HANDLE file = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr, OPEN_EXISTING, 0, nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    LARGE_INTEGER size{};
    unsigned char actual[32]{};
    const bool ok = GetFileSizeEx(file, &size) && size.QuadPart >= 0 &&
        HashFileHandleSha256(file, static_cast<uint64_t>(size.QuadPart), actual) && memcmp(actual, expected, 32) == 0;
    CloseHandle(file);
    return ok;
}

static bool readConfiguration(const std::wstring& path, Configuration& config) {
    HANDLE file = CreateFileW(path.c_str(), GENERIC_READ, FILE_SHARE_READ, nullptr, OPEN_EXISTING, FILE_FLAG_OPEN_REPARSE_POINT, nullptr);
    if (file == INVALID_HANDLE_VALUE) return false;
    BY_HANDLE_FILE_INFORMATION info{};
    LARGE_INTEGER size{}, offset{};
    offset.QuadPart = -static_cast<LONGLONG>(sizeof(config));
    DWORD read = 0;
    constexpr LONGLONG maxProxyBytes = 16LL * 1024 * 1024;
    bool ok = GetFileInformationByHandle(file, &info) &&
        (info.dwFileAttributes & (FILE_ATTRIBUTE_REPARSE_POINT | FILE_ATTRIBUTE_DIRECTORY)) == 0 &&
        GetFileSizeEx(file, &size) &&
        size.QuadPart > static_cast<LONGLONG>(sizeof(config)) &&
        size.QuadPart <= maxProxyBytes &&
        SetFilePointerEx(file, offset, nullptr, FILE_END) &&
        ReadFile(file, &config, sizeof(config), &read, nullptr) && read == sizeof(config) &&
        memcmp(config.magic, "EngineToolsPrx01", 16) == 0 && config.version == 1 &&
        config.count > 0 && config.count <= 16 &&
        config.payloadSize == static_cast<uint64_t>(size.QuadPart) - sizeof(config);
    unsigned char actual[32]{};
    offset.QuadPart = 0;
    if (ok) ok = SetFilePointerEx(file, offset, nullptr, FILE_BEGIN) && HashFileHandleSha256(file, config.payloadSize, actual) &&
        memcmp(actual, config.payloadHash, 32) == 0;
    // Hash the trailer bytes directly with CNG; no persisted configuration file.
    if (ok) {
        BCRYPT_ALG_HANDLE algorithm = nullptr;
        ok = BCryptOpenAlgorithmProvider(&algorithm, BCRYPT_SHA256_ALGORITHM, nullptr, 0) >= 0;
        if (ok) {
            ok = BCryptHash(algorithm, nullptr, 0, reinterpret_cast<PUCHAR>(&config), 224, actual, 32) >= 0 &&
                memcmp(actual, config.checksum, 32) == 0;
            BCryptCloseAlgorithmProvider(algorithm, 0);
        }
    }
    CloseHandle(file);
    return ok;
}

static std::wstring queryCurrentUserSidString(HMODULE advapi) {
    using OpenProcessTokenFn = BOOL(WINAPI*)(HANDLE, DWORD, PHANDLE);
    using GetTokenInformationFn = BOOL(WINAPI*)(HANDLE, TOKEN_INFORMATION_CLASS, LPVOID, DWORD, PDWORD);
    using ConvertSidToStringSidWFn = BOOL(WINAPI*)(PSID, LPWSTR*);
    auto openProcessToken = reinterpret_cast<OpenProcessTokenFn>(GetProcAddress(advapi, "OpenProcessToken"));
    auto getTokenInformation = reinterpret_cast<GetTokenInformationFn>(GetProcAddress(advapi, "GetTokenInformation"));
    auto convertSidToStringSidW = reinterpret_cast<ConvertSidToStringSidWFn>(GetProcAddress(advapi, "ConvertSidToStringSidW"));
    if (!openProcessToken || !getTokenInformation || !convertSidToStringSidW) return {};

    HANDLE token = nullptr;
    if (!openProcessToken(GetCurrentProcess(), TOKEN_QUERY, &token) || !token) return {};

    DWORD needed = 0;
    getTokenInformation(token, TokenUser, nullptr, 0, &needed);
    if (needed < sizeof(TOKEN_USER) || needed > 4096) {
        CloseHandle(token);
        return {};
    }
    std::unique_ptr<unsigned char[]> buffer(new (std::nothrow) unsigned char[needed]);
    if (!buffer) {
        CloseHandle(token);
        return {};
    }
    const BOOL ok = getTokenInformation(token, TokenUser, buffer.get(), needed, &needed);
    CloseHandle(token);
    if (!ok) return {};

    const auto* user = reinterpret_cast<const TOKEN_USER*>(buffer.get());
    if (!user->User.Sid) return {};

    LPWSTR rawSid = nullptr;
    if (!convertSidToStringSidW(user->User.Sid, &rawSid) || !rawSid) return {};
    std::wstring sidString(rawSid);
    LocalFree(rawSid);
    return sidString;
}

static HANDLE createTelemetryMapping(const wchar_t* name, DWORD& createErr) {
    using ConvertSddlFn = BOOL(WINAPI*)(LPCWSTR, DWORD, PSECURITY_DESCRIPTOR*, PULONG);
    PSECURITY_DESCRIPTOR sd = nullptr;
    HMODULE advapi = LoadLibraryExW(L"advapi32.dll", nullptr, LOAD_LIBRARY_SEARCH_SYSTEM32);
    if (advapi) {
        auto convert = reinterpret_cast<ConvertSddlFn>(GetProcAddress(advapi, "ConvertStringSecurityDescriptorToSecurityDescriptorW"));
        if (convert) {
            // Creator handle keeps full read/write access; external openers (same-user
            // non-elevated readers even if Engine DJ runs elevated, plus Administrators
            // and SYSTEM) get read-only access while OW suppresses owner WRITE_DAC.
            constexpr DWORD sddlRevision1 = 1;
            std::wstring sddl = L"D:P(A;;GR;;;OW)";
            const std::wstring userSid = queryCurrentUserSidString(advapi);
            if (!userSid.empty()) {
                sddl += L"(A;;GR;;;";
                sddl += userSid;
                sddl += L")";
            }
            sddl += L"(A;;GR;;;BA)(A;;GR;;;SY)";
            if (!convert(sddl.c_str(), sddlRevision1, &sd, nullptr)) {
                sd = nullptr;
            }
        }
    }
    SECURITY_ATTRIBUTES sa{};
    SECURITY_ATTRIBUTES* saPtr = nullptr;
    if (sd) {
        sa.nLength = sizeof(sa);
        sa.lpSecurityDescriptor = sd;
        sa.bInheritHandle = FALSE;
        saPtr = &sa;
    }
    HANDLE mapping = CreateFileMappingW(INVALID_HANDLE_VALUE, saPtr, PAGE_READWRITE, 0, static_cast<DWORD>(CacheMappingBytes), name);
    createErr = GetLastError();
    if (sd) LocalFree(sd);
    if (advapi) FreeLibrary(advapi);
    return mapping;
}

static DWORD WINAPI standaloneMain(void*) {
    const std::wstring exe = queryModulePath(nullptr);
    const std::wstring own = queryModulePath(selfModule);
    if (exe.empty() || own.empty()) return 0;
    const auto split = exe.find_last_of(L"\\/");
    if (split == std::wstring::npos || _wcsicmp(exe.c_str() + split + 1, L"Engine DJ.exe") != 0) return 0;
    const auto directory = exe.substr(0, split + 1);
    if (_wcsicmp(own.c_str(), (directory + L"version.dll").c_str()) != 0) return 0;

    wchar_t name[96];
    swprintf_s(name, L"Local\\EngineToolsCache-%lu", GetCurrentProcessId());
    DWORD createErr = 0;
    HANDLE mapping = createTelemetryMapping(name, createErr);
    if (!mapping) return 0;
    if (createErr == ERROR_ALREADY_EXISTS) { CloseHandle(mapping); return 0; }
    auto shared = static_cast<volatile LONG64*>(MapViewOfFile(mapping, FILE_MAP_ALL_ACCESS, 0, 0, CacheMappingBytes));
    if (!shared) { CloseHandle(mapping); return 0; }
    shared[0] = 0x45435431; shared[1] = CacheProtocol; shared[2] = GetCurrentProcessId();
    auto diagnostics = reinterpret_cast<CacheDiagnostics*>(reinterpret_cast<uintptr_t>(shared) + CacheStatusBytes);
    FILETIME session;
    GetSystemTimeAsFileTime(&session);
    diagnostics->session = (static_cast<uint64_t>(session.dwHighDateTime) << 32) | session.dwLowDateTime;
    SetCacheDiagnostics(diagnostics);
    InterlockedExchange64(shared + 4, 1);
    Configuration config{};
    DWORD error = readConfiguration(own, config) ? 0 : 500;
    const wchar_t* files[] = {L"Engine DJ.exe", L"Qt6Core.dll", L"Qt6Network.dll"};
    for (int i = 0; !error && i < 3; ++i) if (!matches(directory + files[i], config.hashes[i])) error = 501;
    for (int i = 1; !error && i < 3; ++i) {
        const auto module = GetModuleHandleW(files[i]);
        const std::wstring loaded = module ? queryModulePath(module) : std::wstring{};
        if (loaded.empty() || _wcsicmp(loaded.c_str(), (directory + files[i]).c_str()) != 0) error = 501;
    }
    if (!error) {
        // Expose caller metadata in telemetry, but pass trusted callers in-process
        // so RunInstalledCache never reads executable targets back from shared memory.
        shared[15] = config.count;
        for (uint32_t i = 0; i < config.count; ++i) shared[16 + i] = config.callers[i];
        error = RunInstalledCache(shared, config.callers, config.count);
    }
    if (error) { InterlockedExchange64(shared + 5, error); InterlockedExchange64(shared + 4, 4); }
    // Keep diagnostics readable for a later EngineTools instance, including failures.
    Sleep(INFINITE);
    return 0;
}

static bool isEngineDJHostProcess() {
    wchar_t executable[MAX_PATH];
    const DWORD copied = GetModuleFileNameW(nullptr, executable, _countof(executable));
    if (copied == 0) return false;
    if (copied < _countof(executable)) {
        const auto filename = wcsrchr(executable, L'\\');
        return filename && _wcsicmp(filename + 1, L"Engine DJ.exe") == 0;
    }
    const std::wstring full = queryModulePath(nullptr);
    const auto split = full.find_last_of(L"\\/");
    return split != std::wstring::npos && _wcsicmp(full.c_str() + split + 1, L"Engine DJ.exe") == 0;
}

BOOL WINAPI DllMain(HINSTANCE module, DWORD reason, LPVOID) {
    if (reason == DLL_PROCESS_ATTACH) {
        selfModule = module;
        // Loading this DLL for an isolated ABI probe must not create a worker
        // which could still execute after the probe unloads the module.
        if (!isEngineDJHostProcess()) return TRUE;
        // The entry thread cannot execute until process DLL initialization ends.
        // Never wait or call Qt/LoadLibrary/scan/hash while holding the loader lock.
        HANDLE thread = CreateThread(nullptr, 0, standaloneMain, nullptr, 0, nullptr);
        if (thread) CloseHandle(thread);
    }
    return TRUE;
}
