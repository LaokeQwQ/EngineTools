# Engine DJ DLL patch

Windows x64 cache deployed only as a self-contained version.dll proxy.
EngineTools installs, uninstalls and monitors it; it does not launch, attach to,
or close Engine DJ. Python, Frida and a separate background executable are not used.

## Installation and monitoring

Close Engine DJ before installing or uninstalling the DLL. Installation adds
version.dll beside Engine DJ.exe and never overwrites a third-party proxy.
The proxy contains a checksummed configuration trailer with the verified
EXE/Qt hashes and query caller RVAs. No configuration sidecar is installed.
Updates and removal require a validated EngineTools-owned proxy.

Engine DJ starts caching automatically when launched normally. EngineTools
can be closed and reopened without affecting the cache. Status, hits,
fallbacks, refreshes and errors are read from a read-only view of
Local\\EngineToolsCache-<Engine DJ PID>. The mapping belongs to Engine DJ,
requires no external heartbeat and disappears when Engine DJ exits.
There is no temporary injection mode, launch.json or persistent engine-cache directory.

The proxy forwards the 17 Windows version.dll exports to the real System32
DLL. DllMain starts a worker only in Engine DJ, without waiting, loading Qt,
hashing or installing hooks under the loader lock. A compatibility probe
loads the same embedded proxy in an isolated process without starting that worker.

## Compatibility

Known EXE/Core/Network hash combinations use reviewed profiles (5.1.0,
5.3.0 and 5.4.0). Unknown combinations use PE import/IAT and `.pdata`
function-range call-site scanning (`FF 15` RIP-relative indirect calls) in Go,
followed at runtime by native x64 instruction-boundary verification from each
`.pdata` function entry using vendored HDE64. Note that HDE64 covers baseline
x64/SSE2/SSE3 opcodes and conservatively rejects AVX/VEX/EVEX/SSE4 prefixes
with error code `15`, safely disabling caching rather than hooking an
unverified call site. Displayed Engine DJ version strings do not select
compatibility.

Engine DJ 5.4.0.37ba517494 (Windows x64) ships Qt Core and Network 6.7.2.0.
The standalone Qt ABI probe passed, and live monitoring confirmed increasing cache hits.

Unknown builds also run an isolated, de-elevated Qt ABI probe (restricted token
without Administrators group membership or elevated privileges, at Medium IL)
before installation. A temporary copy of the embedded version.dll is extracted
into an ACL-protected temp directory, verified under a `FILE_SHARE_READ`-only
handle before `LoadLibraryEx` (`LOAD_LIBRARY_SEARCH_SYSTEM32`), and removed
along with its directory after the probe process exits (including failed
probes). Target `Qt6Core.dll` and `Qt6Network.dll` are likewise locked and
SHA-256 verified before loading (`LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR |
LOAD_LIBRARY_SEARCH_SYSTEM32`). Successful file hashes, caller RVAs, validation
time and detector identity are saved in setting.json. Matching EXE/Qt files and
detector identity reuse the result across restarts without scanning or probing.
Any target file or detector change invalidates the saved result. Failed checks
are never saved, and unrelated settings updates preserve verified profiles.
ABI checks cover object sizes, construction/copy/destruction, list traversal,
and lookup/name/index round trips. Missing capabilities, ambiguous call sites,
unsupported architectures, crashes or timeouts reject installation.

Empty interface names from verified callers return a Qt-constructed invalid
interface directly without enumerating adapters. They are logged separately
and excluded from lookup, hit and fallback counters and the hit-rate display. The ABI
probe checks this result against the target Qt library's original empty lookup.
Only verified interfaceFromName callers use the cache. Other callers, misses
and snapshots older than three seconds use the original Qt function. Snapshot
refresh runs every second. Persistent refresh failure removes the hook;
trampoline memory stays loaded until Engine DJ exits.

An Engine DJ/Qt update invalidates the installed compatibility hashes. The
proxy keeps forwarding version calls, disables caching and reports the mismatch.
Close Engine DJ and reinstall the DLL to update its configuration.

## Logging

EngineTools writes application, frontend and framework messages to
Log/YYYY-MM-DD.log beside its executable, using the system's local date.
Files are appended across restarts and rotate when the date changes.
UI history is capped at 2000 entries; daily files retain the complete collected log.

Proxy protocol 3 adds an in-memory ring of the latest 64 fallback records:
system timestamp, reason, queried interface name/index and caller RVA.
Reasons distinguish an expired snapshot, invalid name parameters, a missing
snapshot entry and a lookup exception. EngineTools drains the ring every two
seconds into the same daily log. Reopening EngineTools reads retained records;
overwritten records are reported with a lost-record count. No file I/O runs
inside the hooked Qt query. Old protocol-2 proxies still expose counters but
need reinstalling before fallback details can be collected.

## Build and verification

Run native\\build.cmd with x64 MSVC. It builds only version.dll and copies it
to assets\\version.bin for Go embedding. It does not build an EngineTools EXE.
Keep native source and this embedded asset synchronized.
The script locates Visual Studio C++ tools with vswhere, or uses an existing
x64 Native Tools Command Prompt environment.

Native directory layout:

- `native/src/`: proxy forwarding, cache hooks, shared protocol and exports.
- `native/minhook/`: vendored MinHook sources.
- `native/build/`: generated DLL and compiler intermediates (ignored by Git).
- `native/build.cmd`: x64 MSVC build entry point.
- `assets/version.bin`: embedded DLL payload used by the Go installer.

Pure-Go profile, proxy packaging/integrity, PE RVA bounds, fallback ring
drain, compatibility caching, and offline upgrade detection paths are covered
by cross-platform unit tests (`go test -race -v ./internal/uifix/...`). Live
Engine DJ hooking, network switching, and hardware reconnection still require
runtime verification on Windows.

MinHook v1.3.4 is vendored at native/minhook; its license is in THIRD_PARTY.txt.
