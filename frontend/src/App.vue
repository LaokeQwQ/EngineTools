<script setup>
import { ref, onMounted, onUnmounted, computed, watchEffect, watch } from 'vue'
import {
    GetStatus,
    Refresh,
    GetSettings,
    GetLogEntries,
    WriteFrontendLog,
    SaveSettings,
    ClearCompatibilityRecords,
    GetEngineCacheStatus,
    InstallEngineCache,
    UninstallEngineCache,
    FixUnicodeIssues,
    RestoreUnicodeFix,
    RespondToConfirmation,
    HandleUTF8AlreadyEnabled,
    OpenRegionSettings,
    SetLanguage,
    GetMessages,
    GetAvailableLanguages,
    OpenRepository,
    BackupDatabase,
    ListBackups,
    RestoreDatabase,
    OptimizeDatabase,
    RepairDatabase,
    ScanMSIOrphans,
    CleanMSIOrphans,
    OpenInstallDir,
    OpenStemsDir,
    OpenDBDir,
    ListDrives,
    ListPlaylists,
    GetPlaylistTracks,
    SelectDrive,
    ID3PickFile,
    ID3ReadTag,
    ID3WriteTag,
    ID3GetCover,
    ID3SetCover,
    ID3ClearCover,
    ID3ClearAll,
    ID3HasAntiPiracyBackup,
    ID3HasAntiPiracyBackupKey,
    ID3HasAntiPiracyBackupPlaylist,
    ID3AntiPiracyV1,
    ID3AntiPiracyV2,
    ID3AntiPiracyRestore,
    ID3AntiPiracyV1Paths,
    ID3AntiPiracyRestorePaths,
    ID3AntiPiracyV1Playlist,
    ID3AntiPiracyV2Playlist,
    ID3AntiPiracyRestorePlaylist,
    ID3PickDir,
    USBUnlockAvailable,
    USBUnlockScan,
    USBUnlockKill,
    MIDI2Status,
    MIDI2Disable,
    MIDI2Enable,
    CheckForUpdates,
    AnalyzeLogs,
    OpenLogsDir,
    CleanCache,
    GetCacheSize,
    GetLibraryStats,
    GetPlayStats,
    ScanMissingTracks,
    RemoveMissingTracks,
    GetSyncableTracks,
    SyncBPMKeyToTags,
    CompressCovers,
    LogExperimentalEnabled,
} from '../wailsjs/go/main/App.js'
import {
    EventsOn,
    BrowserOpenURL,
    OnFileDrop,
    OnFileDropOff,
    WindowSetAlwaysOnTop,
    WindowMinimise,
    WindowToggleMaximise,
    WindowIsMaximised,
    Quit,
} from '../wailsjs/runtime/runtime.js'

import { NAV_ITEMS, UI_TEXT } from './appearance.js'
import appLogo from '../../build/appicon.png'

const APP_VERSION_LABEL = '1.9.0 Preview'
const LIST_PAGE_SIZE = 200
const SUPPORTED_AUDIO_EXT_RE = /\.(mp3|flac|wav|aiff|aif|m4a|mp4|ogg)$/i

let isUnmounted = false

function errorMessage(err) {
    if (!err) return ''
    return typeof err === 'string' ? err : (err?.message ?? String(err))
}

function isCancelledError(err) {
    return errorMessage(err).trim() === 'cancelled'
}

function fmtMsg(tpl, ...args) {
    if (!tpl) return ''
    let idx = 0
    return String(tpl).replace(/%[ds]/g, () => (idx < args.length ? String(args[idx++]) : ''))
}

function isAllowedUpdateURL(raw) {
    if (typeof raw !== 'string') return false
    const trimmed = raw.trim()
    if (!trimmed || trimmed.includes('\\') || trimmed.toLowerCase().includes('%5c')) return false
    try {
        const parsed = new URL(trimmed)
        if (parsed.protocol !== 'https:' || parsed.username || parsed.password || parsed.port) return false
        const beforeQuery = trimmed.split(/[?#]/)[0]
        if (beforeQuery.split('/').includes('..')) return false
        const host = parsed.hostname.toLowerCase()
        const path = parsed.pathname
        if (host === 'github.com' && path.startsWith('/LaokeQwQ/EngineTools/')) return true
        if (host === 'git.laoker.cc' && path.startsWith('/Laoke/EngineTools/')) return true
        return false
    } catch {
        return false
    }
}

function extractDriveLetter(path) {
    const match = typeof path === 'string' ? path.match(/^([A-Za-z]:)/) : null
    return match ? match[1].toUpperCase() : ''
}

const installPath = ref('')
const engineVersion = ref('')
const windowsVersion = ref('')
const utf8Enabled = ref(false)
const acpValue = ref('')
const manifestConfigured = ref(false)
const isAdmin = ref(false)
const stemsDetected = ref(false)
const dbDetected = ref(false)
const dbPath = ref('')
const processRunning = ref(false)
const runningProcesses = ref([])
const loading = ref(true)
const fixing = ref(false)
const progress = ref(0)
const showProgress = ref(false)
const msgs = ref({})
const languages = ref([])
const currentLang = ref('zh')
const alwaysOnTop = ref(false)

let progressHideTimer = null
function beginProgress() {
    if (progressHideTimer) {
        clearTimeout(progressHideTimer)
        progressHideTimer = null
    }
    progress.value = 0
    showProgress.value = true
}
function finishProgress(delayMs = 1000) {
    if (progressHideTimer) {
        clearTimeout(progressHideTimer)
    }
    progressHideTimer = setTimeout(() => {
        progressHideTimer = null
        if (!isUnmounted) {
            showProgress.value = false
        }
    }, delayMs)
}

function toggleAlwaysOnTop() {
    const enabled = !alwaysOnTop.value
    WindowSetAlwaysOnTop(enabled)
    alwaysOnTop.value = enabled
}
const marqueeTexts = ref([])
const currentMarquee = ref(0)

const activeTab = ref('status')
const uiTheme = ref('orange')
const squareCorners = ref(false)
const consoleExpanded = ref(false)
const windowMaximised = ref(false)

let windowStateSeq = 0
let resizeDebounceTimer = null
async function syncWindowState() {
    const seq = ++windowStateSeq
    try {
        const maximised = await WindowIsMaximised()
        if (seq === windowStateSeq && !isUnmounted) {
            windowMaximised.value = !!maximised
        }
    } catch (_) {
        // Ignore transient window state check failures.
    }
}
function handleWindowResize() {
    if (resizeDebounceTimer) clearTimeout(resizeDebounceTimer)
    resizeDebounceTimer = setTimeout(() => {
        resizeDebounceTimer = null
        if (!isUnmounted) void syncWindowState()
    }, 100)
}
function toggleWindowMaximise() {
    WindowToggleMaximise()
    requestAnimationFrame(() => {
        if (!isUnmounted) void syncWindowState()
    })
}

const uiText = computed(() => UI_TEXT[currentLang.value] || UI_TEXT.en)
const encodingHint = computed(() => ({
    zh: '通过外部 Manifest 修复 Engine DJ 读取中文、韩文、希腊文等特殊字符的问题。还原修复可撤销更改；操作前请先退出 Engine DJ。',
    en: 'Uses external manifests to fix reading Chinese, Korean, Greek and other special characters in Engine DJ. Restore Fix reverses the changes. Close Engine DJ before applying or restoring the fix.',
    ja: '外部 Manifest を使用して Engine DJ の特殊文字の読み込みを修復します。元に戻す操作で変更を取り消せます。操作前に Engine DJ を終了してください。',
    ko: '외부 Manifest로 Engine DJ의 특수 문자 읽기 문제를 수정합니다. 복원으로 변경을 취소할 수 있습니다. 작업 전에 Engine DJ를 종료하세요.',
}[currentLang.value] || 'Fixes special-character reading through external manifests. Close Engine DJ before applying or restoring the fix.'))
const navigation = computed(() => NAV_ITEMS.map(item => ({ ...item, title: uiText.value[item.id], description: uiText.value[item.id + 'Desc'] })))
const currentPage = computed(() => navigation.value.find(item => item.id === activeTab.value) || navigation.value[0])
watchEffect(() => {
    document.documentElement.dataset.theme = uiTheme.value
    document.documentElement.dataset.corners = squareCorners.value ? 'square' : 'rounded'
    document.documentElement.lang = currentLang.value || 'en'
})

// ---- Engine DJ background cache ----
const engineCache = ref({ running: false, active: false, busy: false, phase: 'idle', error: '', stats: {} })
const cacheActionBusy = ref(false)
const cacheInstallCopy = computed(() => ({
    zh: { install: '安装DLL', reinstall: '重新安装DLL', uninstall: '卸载DLL', hint: '安装后无需保持 EngineTools 运行；重新打开可查看缓存状态。安装、卸载前请先退出 Engine DJ。' },
    en: { install: 'Install cache', reinstall: 'Reinstall cache', uninstall: 'Uninstall cache', hint: 'Installed caching runs without EngineTools. Reopen EngineTools to monitor it. Close Engine DJ before installing or uninstalling.' },
    ja: { install: 'キャッシュをインストール', reinstall: '再インストール', uninstall: 'アンインストール', hint: 'インストール後は EngineTools を終了できます。再度開くと状態を確認できます。インストール・削除前に Engine DJ を終了してください。' },
    ko: { install: '캐시 설치', reinstall: '캐시 재설치', uninstall: '캐시 제거', hint: '설치 후 EngineTools를 종료해도 캐시가 실행됩니다. 다시 열어 상태를 확인할 수 있습니다. 설치 및 제거 전 Engine DJ를 종료하세요.' },
}[currentLang.value] || { install: 'Install cache', reinstall: 'Reinstall cache', uninstall: 'Uninstall cache', hint: 'Installed caching runs without EngineTools. Close Engine DJ before installing or uninstalling.' }))

let cachePoll = null
let cachePolling = false
let cachePollSeq = 0
const cacheCopy = computed(() => ({
    zh: { title: '界面卡顿修复', process: '运行状态', stopped: '未启动', cache: '缓存命中', inactive: '未启用', starting: '正在启动…', stopping: '正在退出…', degraded: '未启用 · 出错', misses: '回退', refreshes: '刷新', errors: '错误' },
    en: { title: 'Engine DJ background cache', process: 'Process', stopped: 'Not running', cache: 'Cache hits', inactive: 'Inactive', starting: 'Starting…', stopping: 'Stopping…', degraded: 'Inactive · Error', misses: 'fallbacks', refreshes: 'refreshes', errors: 'errors' },
    ja: { title: 'Engine DJ バックグラウンドキャッシュ', process: '実行状態', stopped: '未起動', cache: 'キャッシュヒット', inactive: '無効', starting: '起動中…', stopping: '終了中…', degraded: '無効 · エラー', misses: 'フォールバック', refreshes: '更新', errors: 'エラー' },
    ko: { title: 'Engine DJ 백그라운드 캐시', process: '실행 상태', stopped: '실행 안 됨', cache: '캐시 적중', inactive: '비활성', starting: '시작 중…', stopping: '종료 중…', degraded: '비활성 · 오류', misses: '대체 조회', refreshes: '새로고침', errors: '오류' },
}[currentLang.value] || {
    title: 'Engine DJ background cache', process: 'Process', stopped: 'Not running', cache: 'Cache hits', inactive: 'Inactive', starting: 'Starting…', stopping: 'Stopping…', degraded: 'Inactive · Error', misses: 'fallbacks', refreshes: 'refreshes', errors: 'errors',
}))
const cacheProcessLabel = computed(() => !engineCache.value.running ? cacheCopy.value.stopped : ({ zh: '已启动', en: 'Running', ja: '起動中', ko: '실행 중' }[currentLang.value] || 'Running'))
const cacheStatusLabel = computed(() => {
    if (engineCache.value.phase === 'starting') return cacheCopy.value.starting
    if (engineCache.value.phase === 'stopping') return cacheCopy.value.stopping
    if (engineCache.value.active) {
        const { hits = 0, lookups = 0 } = engineCache.value.stats || {}
        return `${hits} / ${lookups} (${lookups ? (hits / lookups * 100).toFixed(1) : '0.0'}%)`
    }
    return engineCache.value.error ? cacheCopy.value.degraded : cacheCopy.value.inactive
})
const cacheStatsLabel = computed(() => `${cacheCopy.value.misses} ${engineCache.value.stats?.misses || 0} · ${cacheCopy.value.refreshes} ${engineCache.value.stats?.refreshes || 0} · ${cacheCopy.value.errors} ${engineCache.value.stats?.errors || 0}`)

async function refreshEngineCache(force = false) {
    if (cachePolling && !force) return
    const seq = ++cachePollSeq
    cachePolling = true
    try {
        const state = await GetEngineCacheStatus()
        if (seq === cachePollSeq && !isUnmounted) {
            engineCache.value = state
        }
    } catch (error) {
        if (seq === cachePollSeq && !isUnmounted) {
            engineCache.value.error = errorMessage(error)
        }
    } finally {
        if (seq === cachePollSeq) {
            cachePolling = false
        }
    }
}

// Database state
const backups = ref([])
const backupNote = ref('')
const selectedBackup = ref('')
const dbBusy = ref(false)
const drives = ref([])
const drivesLoading = ref(false)
const drivesRefreshing = ref(false)
const selectedDrive = ref('')

// MSI tools state
const msiOrphans = ref([])
const msiSelected = ref([])
const msiScanned = ref(false)
const msiBusy = ref(false)

// ID3 Editor state
const id3File = ref('')
const editingTrack = ref(null) // TrackInfo from playlist click
const id3Title = ref('')
const id3Artist = ref('')
const id3Album = ref('')
const id3Year = ref('')
const id3Genre = ref('')
const id3Cover = ref('')
const id3Busy = ref(false)
const id3DragOver = ref(false)

// USB Unlock state
const usbDrive = ref('')
const usbBlockers = ref([])
const usbBusy = ref(false)

// MIDI 2.0 state
const midi2Status = ref('') // 'enabled' | 'disabled' | 'unavailable'
const midi2Busy = ref(false)

// Update checker state
const updateAvailable = ref(false)
const updateInfo = ref(null)
const checkingUpdate = ref(false)

// Log analysis state
const logStats = ref(null)
const logBusy = ref(false)

// Cache cleanup state
const cacheBusy = ref(false)
const cacheSize = ref(0)

// Library stats state
const libraryStats = ref(null)
const libraryStatsBusy = ref(false)

// Play stats state
const playStats = ref(null)
const playStatsBusy = ref(false)
const playStatsTab = ref('most') // 'most' | 'recent' | 'never'

// Missing tracks state
const missingTracks = ref([])
const missingSelected = ref(new Set())
const missingTracksLibrary = ref('')
const missingBusy = ref(false)
const missingScanned = ref(false)
const missingVisibleCount = ref(LIST_PAGE_SIZE)
const visibleMissingTracks = computed(() => missingTracks.value.slice(0, missingVisibleCount.value))

// BPM/Key sync state
const syncBusy = ref(false)
const syncResult = ref(null)
const syncPreviewTracks = ref([])
const syncPreviewLoaded = ref(false)
const syncPreviewLibrary = ref('')

// Cover compression state
const coverCompressBusy = ref(false)
const coverCompressResult = ref(null)
const coverCompressPlaylistId = ref(-1) // -1 = entire library

// Anti-piracy mode state (controlled by experimental toggle)
const apDir = ref('')
const apFile = ref('')
const apPlaylistId = ref(-1)
const apScope = ref('folder') // 'file' | 'folder' | 'playlist'
const apBusy = ref(false)
const apHasBackup = ref(false)

// Domain-level busy coordination (aligned with Go backend domain mutexes)
const dbDomainBusy = computed(() =>
    dbBusy.value ||
    missingBusy.value ||
    libraryStatsBusy.value ||
    playStatsBusy.value ||
    syncBusy.value ||
    coverCompressBusy.value
)

const audioDomainBusy = computed(() =>
    id3Busy.value ||
    coverCompressBusy.value ||
    syncBusy.value ||
    apBusy.value
)

const installDomainBusy = computed(() =>
    fixing.value ||
    cacheActionBusy.value ||
    cacheBusy.value ||
    msiBusy.value
)

const usbDomainBusy = computed(() => usbBusy.value)

async function handleEngineCacheInstall(remove = false) {
    if (installDomainBusy.value) return
    cacheActionBusy.value = true
    const reinstall = engineCache.value.installed
    try {
        await (remove ? UninstallEngineCache() : InstallEngineCache())
        const labels = {
            zh: ['DLL 安装完成', 'DLL 重新安装完成', 'DLL 卸载完成'],
            en: ['DLL installed', 'DLL reinstalled', 'DLL uninstalled'],
            ja: ['DLL をインストールしました', 'DLL を再インストールしました', 'DLL を削除しました'],
            ko: ['DLL 설치 완료', 'DLL 재설치 완료', 'DLL 제거 완료'],
        }[currentLang.value] || ['DLL installed', 'DLL reinstalled', 'DLL uninstalled']
        const details = {
            zh: ['随 Engine DJ 自动运行，无需保持 EngineTools 开启。', '已移除界面卡顿修复 DLL。'],
            en: ['Runs with Engine DJ without keeping EngineTools open.', 'The UI fix DLL has been removed.'],
            ja: ['Engine DJ とともに動作し、EngineTools の常駐は不要です。', '画面修復 DLL を削除しました。'],
            ko: ['EngineTools를 열어 두지 않아도 Engine DJ와 함께 실행됩니다.', 'UI 수정 DLL이 제거되었습니다.'],
        }[currentLang.value] || ['Runs with Engine DJ without keeping EngineTools open.', 'The UI fix DLL has been removed.']
        showToast(labels[remove ? 2 : reinstall ? 1 : 0], 'success', details[remove ? 1 : 0])
    } catch (error) {
        if (!isCancelledError(error)) {
            const msg = errorMessage(error)
            addLog(msg)
            showErrorToast(msg)
        }
    } finally {
        await refreshEngineCache(true)
        cacheActionBusy.value = false
    }
}

// Experimental features state
const experimentalEnabled = ref(false)
const experimentalConfirmBusy = ref(false)
let settingsReady = false
let suppressSettingsSave = false
const compatibilityRecords = ref([])
const compatibilityBusy = ref(false)
const compatibilityText = computed(() => ({
    zh: { title: '兼容性检测记录', description: '保存未知 Engine DJ 版本的检测结果，文件未变化时复用。清除后下次安装将重新检测，不影响已安装的 DLL。', empty: '暂无兼容性检测记录', clear: '清除此条', clearAll: '清空全部', checked: '检测时间', callers: '调用位置', validator: '检测组件', details: '查看详情', refresh: '刷新', cleared: '检测记录已清除' },
    en: { title: 'Compatibility checks', description: 'Saved checks for unknown Engine DJ builds are reused when files are unchanged. Clearing requires a new check on the next installation and does not affect the installed DLL.', empty: 'No saved compatibility checks', clear: 'Clear record', clearAll: 'Clear all', checked: 'Checked at', callers: 'Call sites', validator: 'Detector', details: 'View details', refresh: 'Refresh', cleared: 'Compatibility records cleared' },
    ja: { title: '互換性チェック履歴', description: '未検証の Engine DJ のチェック結果を保存し、ファイルが同じ場合に再利用します。削除すると次回インストール時に再チェックします。インストール済み DLL には影響しません。', empty: '保存された履歴はありません', clear: 'この履歴を削除', clearAll: 'すべて削除', checked: 'チェック日時', callers: '呼び出し位置', validator: '検証コンポーネント', details: '詳細を表示', refresh: '更新', cleared: '履歴を削除しました' },
    ko: { title: '호환성 검사 기록', description: '알 수 없는 Engine DJ 버전의 검사 결과를 저장하고 파일이 같으면 재사용합니다. 삭제하면 다음 설치 시 다시 검사하며 설치된 DLL에는 영향을 주지 않습니다.', empty: '저장된 검사 기록이 없습니다', clear: '기록 삭제', clearAll: '전체 삭제', checked: '검사 시간', callers: '호출 위치', validator: '검사 구성 요소', details: '상세 보기', refresh: '새로고침', cleared: '검사 기록이 삭제되었습니다' },
}[currentLang.value] || {
    title: 'Compatibility checks', description: 'Saved checks are reused when files are unchanged. Clearing does not affect the installed DLL.', empty: 'No saved compatibility checks', clear: 'Clear record', clearAll: 'Clear all', checked: 'Checked at', callers: 'Call sites', validator: 'Detector', details: 'View details', refresh: 'Refresh', cleared: 'Compatibility records cleared',
}))
function updateCompatibilityRecords(settings) {
    compatibilityRecords.value = Object.entries(settings?.engineDJCompatibility || {})
        .map(([key, value]) => ({ ...value, key }))
        .sort((a, b) => (b.checkedAt || '').localeCompare(a.checkedAt || ''))
}
function formatCheckTime(value) {
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString(currentLang.value)
}
async function refreshCompatibilityRecords() {
    if (compatibilityBusy.value) return
    compatibilityBusy.value = true
    try {
        updateCompatibilityRecords(await GetSettings())
    } catch (error) {
        const msg = errorMessage(error)
        addLog(msg)
        showErrorToast(msg)
    } finally {
        compatibilityBusy.value = false
    }
}
async function clearCompatibilityRecords(key = '') {
    if (compatibilityBusy.value) return
    compatibilityBusy.value = true
    try {
        await ClearCompatibilityRecords(key)
        updateCompatibilityRecords(await GetSettings())
        showToast(compatibilityText.value.cleared)
    } catch (error) {
        const msg = errorMessage(error)
        addLog(msg)
        showErrorToast(msg)
    } finally {
        compatibilityBusy.value = false
    }
}

let settingsSaveQueue = Promise.resolve()
function settingsSnapshot() {
    return {
        language: currentLang.value,
        theme: uiTheme.value,
        squareCorners: squareCorners.value,
        alwaysOnTop: alwaysOnTop.value,
        experimentalEnabled: experimentalEnabled.value,
    }
}
watch([currentLang, uiTheme, squareCorners, alwaysOnTop, experimentalEnabled], () => {
    if (!settingsReady || suppressSettingsSave) return
    const snapshot = settingsSnapshot()
    settingsSaveQueue = settingsSaveQueue.then(() => SaveSettings(snapshot)).catch(error => {
        const msg = errorMessage(error)
        addLog('Save setting.json failed: ' + msg)
        showErrorToast('setting.json: ' + msg)
    })
}, { flush: 'sync' })

async function loadSettings() {
    try {
        const settings = await GetSettings()
        if (isUnmounted) return
        updateCompatibilityRecords(settings)
        suppressSettingsSave = true
        try {
            currentLang.value = settings.language || 'zh'
            uiTheme.value = settings.theme || 'orange'
            squareCorners.value = !!settings.squareCorners
            alwaysOnTop.value = !!settings.alwaysOnTop
            experimentalEnabled.value = !!settings.experimentalEnabled
        } finally {
            suppressSettingsSave = false
        }
    } finally {
        settingsReady = true
    }
}

const showExperimentalConfirm = ref(false)
const experimentalCountdown = ref(0)
let experimentalTimer = null

// Konami Code easter egg
const konamiUrls = [
    'https://www.bilibili.com/video/BV1dg4y1Z7B1',
    'https://www.bilibili.com/video/BV1GJ411x7h7',
    'https://www.bilibili.com/video/BV17KQcBfE69',
    'https://www.bilibili.com/video/BV1XXVh65EgE',
    'https://www.bilibili.com/video/BV1t9wszgE61',
    'https://www.bilibili.com/video/BV1SqxHzoEuf',
    'https://www.bilibili.com/video/BV1j4411W7F7',
]
const konamiCode = ['ArrowUp', 'ArrowUp', 'ArrowDown', 'ArrowDown', 'ArrowLeft', 'ArrowLeft', 'ArrowRight', 'ArrowRight', 'b', 'a']
const konamiProgress = ref([])

// Playlist viewer state
const playlists = ref([])
const playlistsLibrary = ref('')
const selectedPlaylist = ref(null)
const playlistTracks = ref([])
const playlistsLoading = ref(false)
const playlistTracksLoading = ref(false)
const playlistLoading = computed(() => playlistsLoading.value || playlistTracksLoading.value)
const playlistVisibleCount = ref(LIST_PAGE_SIZE)
const visiblePlaylistTracks = computed(() => playlistTracks.value.slice(0, playlistVisibleCount.value))

// Toast notification
const toasts = ref([])
const toastTimers = new Map()
let nextToastId = 0
const toastIcons = {
    success: 'm8 12 3 3 5-6',
    error: 'm9 9 6 6m0-6-6 6',
    warning: 'M12 7v6m0 4h.01',
    info: 'M12 11v6m0-10h.01',
}
const toastLabels = computed(() => ({
    zh: { done: '操作已完成', error: '操作失败', warning: '请留意操作说明', info: '提示' },
    en: { done: 'Operation completed', error: 'Operation failed', warning: 'Please review the details', info: 'Information' },
    ja: { done: '操作が完了しました', error: '操作に失敗しました', warning: '説明をご確認ください', info: 'お知らせ' },
    ko: { done: '작업이 완료되었습니다', error: '작업 실패', warning: '안내를 확인하세요', info: '알림' },
}[currentLang.value] || { done: 'Operation completed', error: 'Operation failed', warning: 'Please review the details', info: 'Information' }))

function showToast(message, type = 'success', description = '') {
    const lines = String(message ?? '').split(/\r?\n/).map(line => line.trim()).filter(Boolean)
    if (!lines.length) return
    const title = type === 'error' && lines.length === 1 ? toastLabels.value.error : lines.shift()
    const detail = description || lines.join('\n') || toastLabels.value[type === 'success' ? 'done' : type] || toastLabels.value.info
    const id = ++nextToastId
    toasts.value.push({ id, type, title, description: detail })
    return id
}

function startToastTimer(element) {
    const id = Number(element.dataset.toastId)
    if (!toasts.value.some(toast => toast.id === id)) return
    toastTimers.set(id, setTimeout(() => closeToast(id), 3000))
}

function closeToast(id) {
    clearTimeout(toastTimers.get(id))
    toastTimers.delete(id)
    toasts.value = toasts.value.filter(toast => toast.id !== id)
}

function showErrorToast(msg) {
    showToast(msg, 'error')
}

// Confirmation dialog queue
const confirmationQueue = ref([])
const confirmation = computed(() => confirmationQueue.value[0])
const confirmationBusy = ref(false)
const confirmationLabels = computed(() => ({
    zh: ['确认', '取消'], en: ['Confirm', 'Cancel'], ja: ['確認', 'キャンセル'], ko: ['확인', '취소'],
}[currentLang.value] || ['Confirm', 'Cancel']))

watch(confirmation, current => {
    if (current) {
        requestAnimationFrame(() => {
            if (!isUnmounted) document.getElementById('confirmation-cancel')?.focus()
        })
    }
})

function confirmAction(message, title = '') {
    return new Promise(resolve => {
        confirmationQueue.value.push({
            title: title || confirmationLabels.value[0],
            message,
            resolve,
        })
    })
}

async function answerConfirmation(accepted) {
    const current = confirmation.value
    if (!current || confirmationBusy.value) return
    confirmationBusy.value = true
    try {
        if (current.resolve) {
            current.resolve(accepted)
        } else {
            await RespondToConfirmation(current.id, accepted)
        }
    } catch (error) {
        const msg = errorMessage(error)
        addLog('Confirmation response error: ' + msg)
        showErrorToast(msg)
    } finally {
        if (confirmationQueue.value[0] === current) {
            confirmationQueue.value.shift()
        }
        confirmationBusy.value = false
    }
}

const cacheSizeText = computed(() => {
    if (cacheSize.value <= 0) return ''
    const mb = (cacheSize.value / 1024 / 1024).toFixed(1)
    return (msgs.value.cacheSizeLabel || 'Cache Size') + ': ' + mb + ' MB'
})

const id3FileName = computed(() => {
    if (!id3File.value) return ''
    return id3File.value.split(/[/\\]/).pop()
})

const pathDisplay = computed(() => {
    return installPath.value || msgs.value?.installPathNotFound || '—'
})

const versionDisplay = computed(() => {
    return engineVersion.value || msgs.value?.notInstalled || '—'
})

const utf8StatusText = computed(() => {
    const status = utf8Enabled.value ? (msgs.value?.utf8Enabled || '') : (msgs.value?.utf8Disabled || '')
    if (!status) return ''
    const acp = acpValue.value ? ` (ACP=${acpValue.value})` : ''
    return `${status}${acp}`
})

const manifestStatusText = computed(() => {
    return manifestConfigured.value ? (msgs.value?.manifestExists || '') : (msgs.value?.manifestNotExists || '')
})

const adminStatusText = computed(() => {
    return isAdmin.value ? (msgs.value?.adminYes || '') : (msgs.value?.adminNo || '')
})

const stemsStatusText = computed(() => {
    return stemsDetected.value ? (msgs.value?.stemsDetected || '') : (msgs.value?.stemsNotFound || '')
})

const dbPathDisplay = computed(() => {
    return dbPath.value || msgs.value?.dbLibraryNotFound || '—'
})

// ---- Activity Log ----
let nextLogId = 0
let logScrollRaf = null
const logs = ref([])
const logContainer = ref(null)

function scheduleLogScroll() {
    if (logScrollRaf !== null || !consoleExpanded.value || isUnmounted) return
    logScrollRaf = requestAnimationFrame(() => {
        logScrollRaf = null
        if (logContainer.value) {
            logContainer.value.scrollTop = logContainer.value.scrollHeight
        }
    })
}

watch(consoleExpanded, expanded => {
    if (expanded) scheduleLogScroll()
})

function appendLog(entry) {
    const text = String(entry ?? '')
    logs.value.push({ id: ++nextLogId, text })
    if (logs.value.length > 2000) logs.value.splice(0, logs.value.length - 2000)
    scheduleLogScroll()
}

function addLog(message) {
    Promise.resolve().then(() => WriteFrontendLog(String(message))).catch(error => appendLog('Log write failed: ' + errorMessage(error)))
}
function logWindowError(event) { addLog('Unhandled frontend error: ' + (event.error?.stack || event.message)) }
function logUnhandledRejection(event) { addLog('Unhandled promise rejection: ' + (event.reason?.stack || String(event.reason))) }

async function loadMessages() {
    const [loadedMsgs, loadedLangs] = await Promise.all([GetMessages(), GetAvailableLanguages()])
    if (isUnmounted) return
    msgs.value = loadedMsgs || {}
    languages.value = Array.isArray(loadedLangs) ? loadedLangs : []
    updateMarqueeTexts()
}

function updateMarqueeTexts() {
    const m = msgs.value
    if (!m) return
    marqueeTexts.value = [
        `v${APP_VERSION_LABEL}`,
        m.marqueeFree || 'This program is free. If you paid, request a refund.',
        m.marqueeStar || 'If you like this project, please give it a Star on GitHub.',
    ]
    if (currentMarquee.value >= marqueeTexts.value.length) {
        currentMarquee.value = 0
    }
}

// ---- Status & Library Switch Coordination ----
let playlistsLoadSeq = 0
let playlistTracksSeq = 0
let drivesLoadSeq = 0
let backupsLoadSeq = 0
let usbCheckSeq = 0
let deviceRefreshTimer = null

function resetLibraryScopedState() {
    playlistsLoadSeq++
    playlistTracksSeq++
    playlistsLoading.value = false
    playlistTracksLoading.value = false
    playlistsLibrary.value = ''
    playlists.value = []
    selectedPlaylist.value = null
    playlistTracks.value = []
    playlistVisibleCount.value = LIST_PAGE_SIZE
    libraryStats.value = null
    playStats.value = null
    missingTracks.value = []
    missingSelected.value = new Set()
    missingVisibleCount.value = LIST_PAGE_SIZE
    missingScanned.value = false
    missingTracksLibrary.value = ''
    syncPreviewTracks.value = []
    syncPreviewLoaded.value = false
    syncPreviewLibrary.value = ''
    syncResult.value = null
    coverCompressResult.value = null
    apPlaylistId.value = -1
    coverCompressPlaylistId.value = -1
    apHasBackup.value = false
}

async function applyStatus(status) {
    if (!status || isUnmounted) return
    installPath.value = status.installPath || ''
    engineVersion.value = status.engineVersion || ''
    windowsVersion.value = status.windowsVersion || ''
    utf8Enabled.value = !!status.utf8Enabled
    acpValue.value = status.acpValue || ''
    manifestConfigured.value = !!status.manifestConfigured
    isAdmin.value = !!status.isAdmin
    stemsDetected.value = !!status.stemsDetected
    dbDetected.value = !!status.dbDetected
    processRunning.value = !!status.processRunning
    runningProcesses.value = Array.isArray(status.runningProcesses) ? status.runningProcesses : []

    const previousLibrary = dbPath.value
    const nextLibrary = status.dbPath || ''
    dbPath.value = nextLibrary
    if (nextLibrary) {
        selectedDrive.value = extractDriveLetter(nextLibrary)
    } else if (!status.dbDetected) {
        selectedDrive.value = ''
    }
    if (nextLibrary !== previousLibrary) {
        resetLibraryScopedState()
        if (nextLibrary) {
            await loadPlaylists()
        }
    }
}

function scheduleDeviceRefresh() {
    if (isUnmounted) return
    if (deviceRefreshTimer) clearTimeout(deviceRefreshTimer)
    deviceRefreshTimer = setTimeout(() => {
        deviceRefreshTimer = null
        if (isUnmounted) return
        void loadDrives()
        void checkUSBDrive()
    }, 300)
}

async function handleStatusUpdateEvent(status) {
    if (isUnmounted) return
    if (status && typeof status === 'object') {
        await applyStatus(status)
    } else {
        await detectStatus()
    }
    scheduleDeviceRefresh()
}

async function detectStatus() {
    loading.value = true
    try {
        const status = await GetStatus()
        await applyStatus(status)
    } catch (e) {
        addLog('Error: ' + errorMessage(e))
    } finally {
        loading.value = false
    }
}

async function handleFix() {
    if (installDomainBusy.value) return
    if (utf8Enabled.value) {
        try {
            showToast(await HandleUTF8AlreadyEnabled(), 'warning')
        } catch (error) {
            const msg = errorMessage(error)
            addLog(msg)
            showErrorToast(msg)
        }
        return
    }

    fixing.value = true
    beginProgress()
    try {
        await FixUnicodeIssues()
        showToast([msgs.value.fixComplete || 'Fix Complete', msgs.value.fixCompleteTip].filter(Boolean).join('\n'))
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg || msgs.value.fixFailed || 'Fix Failed')
        }
    } finally {
        fixing.value = false
        finishProgress()
    }
}

async function handleRestore() {
    if (installDomainBusy.value) return
    fixing.value = true
    beginProgress()
    try {
        await RestoreUnicodeFix()
        showToast([msgs.value.restoreComplete || 'Restore Complete', msgs.value.restoreCompleteTip].filter(Boolean).join('\n'))
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg || msgs.value.fixFailed || 'Restore Failed')
        }
    } finally {
        fixing.value = false
        finishProgress()
    }
}

async function handleOpenRegionSettings() {
    try {
        await OpenRegionSettings()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

async function openInstallDir() {
    try {
        await OpenInstallDir()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

async function openStemsDir() {
    try {
        await OpenStemsDir()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

async function openDBDir() {
    try {
        await OpenDBDir()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

// ---- Database tab ----

async function refreshBackups() {
    const seq = ++backupsLoadSeq
    try {
        const list = await ListBackups()
        if (seq !== backupsLoadSeq || isUnmounted) return
        backups.value = Array.isArray(list) ? list : []
        if (selectedBackup.value && !backups.value.some(b => b.filename === selectedBackup.value)) {
            selectedBackup.value = ''
        }
    } catch (e) {
        if (seq !== backupsLoadSeq || isUnmounted) return
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        backups.value = []
        selectedBackup.value = ''
    }
}

async function handleBackup() {
    if (dbDomainBusy.value) return
    dbBusy.value = true
    try {
        await BackupDatabase(backupNote.value || '')
        backupNote.value = ''
        await refreshBackups()
        showToast(msgs.value.dbBackupComplete || 'Backup Complete')
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg || msgs.value.dbBackupError || 'Backup Failed')
        }
    } finally {
        dbBusy.value = false
    }
}

async function handleRestoreDB() {
    if (dbDomainBusy.value || !selectedBackup.value) return
    dbBusy.value = true
    try {
        await RestoreDatabase(selectedBackup.value)
        showToast(msgs.value.dbRestoreComplete || 'Database Restore Complete')
        resetLibraryScopedState()
        if (dbPath.value) {
            await loadPlaylists()
        }
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg || msgs.value.fixFailed || 'Restore Failed')
        }
    } finally {
        dbBusy.value = false
    }
}

async function handleOptimize() {
    if (dbDomainBusy.value) return
    dbBusy.value = true
    try {
        await OptimizeDatabase()
        showToast(msgs.value.dbOptimizeComplete || 'Optimize Complete')
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        dbBusy.value = false
    }
}

async function handleRepair() {
    if (dbDomainBusy.value) return
    dbBusy.value = true
    try {
        await RepairDatabase()
        showToast(msgs.value.dbRepairComplete || 'Repair Complete')
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        dbBusy.value = false
    }
}

// ---- Library Stats ----

async function handleLibraryStats() {
    if (dbDomainBusy.value) return
    const library = dbPath.value
    libraryStatsBusy.value = true
    try {
        const stats = await GetLibraryStats()
        if (dbPath.value === library && !isUnmounted) {
            libraryStats.value = stats
        }
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        libraryStatsBusy.value = false
    }
}

function formatDuration(seconds) {
    if (!seconds) return '0h 0m'
    const h = Math.floor(seconds / 3600)
    const m = Math.floor((seconds % 3600) / 60)
    return `${h}h ${m}m`
}

function formatBytes(bytes) {
    if (!bytes) return '0 MB'
    const gb = bytes / (1024 * 1024 * 1024)
    if (gb >= 1) return gb.toFixed(1) + ' GB'
    return (bytes / (1024 * 1024)).toFixed(0) + ' MB'
}

function handleListScroll(event, totalLength, visibleRef) {
    const el = event?.target
    if (!el || visibleRef.value >= totalLength) return
    if (el.scrollTop + el.clientHeight >= el.scrollHeight - 120) {
        visibleRef.value = Math.min(totalLength, visibleRef.value + LIST_PAGE_SIZE)
    }
}
function handlePlaylistScroll(event) {
    handleListScroll(event, playlistTracks.value.length, playlistVisibleCount)
}
function handleMissingScroll(event) {
    handleListScroll(event, missingTracks.value.length, missingVisibleCount)
}

// ---- Play Stats ----

async function handlePlayStats() {
    if (dbDomainBusy.value) return
    const library = dbPath.value
    playStatsBusy.value = true
    try {
        const stats = await GetPlayStats()
        if (dbPath.value === library && !isUnmounted) {
            playStats.value = stats
        }
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        playStatsBusy.value = false
    }
}

// ---- Missing Tracks ----

async function scanMissingInternal(library) {
    missingSelected.value = new Set()
    missingVisibleCount.value = LIST_PAGE_SIZE
    const tracks = await ScanMissingTracks(library)
    if (dbPath.value !== library || isUnmounted) return
    missingTracksLibrary.value = library
    missingTracks.value = Array.isArray(tracks) ? tracks : []
    missingScanned.value = true
}

async function handleScanMissing() {
    if (dbDomainBusy.value) return
    const library = dbPath.value
    missingBusy.value = true
    try {
        await scanMissingInternal(library)
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        missingBusy.value = false
    }
}

function toggleMissingTrack(id) {
    if (dbDomainBusy.value) return
    const next = new Set(missingSelected.value)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    missingSelected.value = next
}

function toggleAllMissing() {
    if (dbDomainBusy.value) return
    if (missingSelected.value.size === missingTracks.value.length) {
        missingSelected.value = new Set()
    } else {
        missingSelected.value = new Set(missingTracks.value.map(t => t.id))
    }
}

async function handleRemoveMissing() {
    if (dbDomainBusy.value) return
    const library = missingTracksLibrary.value
    if (!library || library !== dbPath.value) return
    const ids = Array.from(missingSelected.value)
    if (ids.length === 0) return

    missingBusy.value = true
    try {
        const ok = await confirmAction(
            fmtMsg(
                msgs.value.missingRemoveConfirmMessage || 'Remove %d missing track record(s) from the database? This action cannot be undone.',
                ids.length
            ),
            msgs.value.missingRemoveConfirmTitle || msgs.value.missingTracksRemove || confirmationLabels.value[0]
        )
        if (!ok || dbPath.value !== library || isUnmounted) return
        const removed = await RemoveMissingTracks(ids, library)
        showToast(fmtMsg(msgs.value.missingRemovedToast || 'Removed %d missing track record(s)', removed))
        await scanMissingInternal(library)
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        missingBusy.value = false
    }
}

// ---- BPM/Key Sync ----

async function handleLoadSyncPreview() {
    if (dbDomainBusy.value || audioDomainBusy.value) return
    const library = dbPath.value
    syncBusy.value = true
    syncPreviewLoaded.value = false
    try {
        const tracks = await GetSyncableTracks(library)
        if (dbPath.value !== library || isUnmounted) return
        syncPreviewLibrary.value = library
        syncPreviewTracks.value = Array.isArray(tracks) ? tracks : []
        syncPreviewLoaded.value = true
        if (syncPreviewTracks.value.length === 0) {
            showToast(msgs.value.syncNoTracksToast || 'No analyzed tracks available to sync', 'info')
        }
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        syncBusy.value = false
    }
}

async function handleSyncBPMKey() {
    if (dbDomainBusy.value || audioDomainBusy.value) return
    if (!syncPreviewLoaded.value || syncPreviewLibrary.value !== dbPath.value) return
    if (syncPreviewTracks.value.length === 0) {
        showToast(msgs.value.syncNoTracksToast || 'No analyzed tracks available to sync', 'info')
        return
    }
    const library = syncPreviewLibrary.value
    syncBusy.value = true
    let progressStarted = false
    try {
        const ok = await confirmAction(
            fmtMsg(
                msgs.value.syncConfirmMessage || 'Write BPM and key tags back to %d audio file(s). Continue?',
                syncPreviewTracks.value.length
            ),
            msgs.value.syncConfirmTitle || msgs.value.bpmKeySyncTitle || confirmationLabels.value[0]
        )
        if (!ok || dbPath.value !== library || isUnmounted) return
        syncResult.value = null
        beginProgress()
        progressStarted = true
        const result = await SyncBPMKeyToTags(library)
        if (result?.error) throw new Error(result.error)
        if (result?.cancelled || isUnmounted) return
        syncResult.value = result
        if (result.success > 0) {
            showToast(fmtMsg(msgs.value.syncCompletedToast || 'Write-back complete: %d succeeded', result.success))
        }
        if (result.failed > 0) {
            showErrorToast(fmtMsg(msgs.value.syncPartialFailedToast || '%d file(s) failed to write', result.failed))
        }
        if (result.success === 0 && result.failed === 0) {
            showToast(msgs.value.syncNoTracksToast || 'No analyzed tracks available to sync', 'info')
        }
    } catch (e) {
        syncResult.value = null
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        syncBusy.value = false
        if (progressStarted) finishProgress()
    }
}

// ---- Cover Art Compression ----

async function handleCompressCovers() {
    if (dbDomainBusy.value || audioDomainBusy.value || !dbDetected.value) return
    const library = dbPath.value
    const playlistId = coverCompressPlaylistId.value
    if (playlistId >= 0 && playlistsLibrary.value !== library) return
    const selectedPl = playlistId >= 0 ? playlists.value.find(p => p.id === playlistId) : null
    const scope = playlistId < 0
        ? (msgs.value.coverCompressAllLibrary || 'Entire Library')
        : (selectedPl?.title || `${msgs.value.tabPlaylist || 'Playlists'} #${playlistId}`)

    coverCompressBusy.value = true
    let progressStarted = false
    try {
        const ok = await confirmAction(
            fmtMsg(
                msgs.value.coverCompressConfirmMessage || 'Compress all cover art larger than 1 MB in %s to under 1 MB. This modifies audio file tags.\n\nContinue?',
                scope
            ),
            msgs.value.coverCompressConfirmTitle || msgs.value.coverCompressTitle || confirmationLabels.value[0]
        )
        if (!ok || dbPath.value !== library || isUnmounted) return
        coverCompressResult.value = null
        beginProgress()
        progressStarted = true
        const r = await CompressCovers(playlistId, 1024, library)
        if (r?.error) throw new Error(r.error)
        if (r?.cancelled || isUnmounted) return
        coverCompressResult.value = r
        const compressed = Number(r.compressed || 0)
        const failed = Number(r.failed || 0)
        if (compressed > 0 && failed > 0) {
            showToast(
                fmtMsg(msgs.value.coverCompressPartialFailedToast || 'Compressed %d track(s), but %d failed', compressed, failed),
                'warning'
            )
        } else if (compressed === 0 && failed > 0) {
            showErrorToast(fmtMsg(msgs.value.coverCompressFailedToast || 'Cover compression failed: %d error(s)', failed))
        } else if (compressed > 0) {
            const savedBytes = Number(r.savedBytes || 0)
            const saved = savedBytes >= 1048576
                ? (savedBytes / 1048576).toFixed(1) + ' MB'
                : Math.round(savedBytes / 1024) + ' KB'
            showToast(fmtMsg(msgs.value.coverCompressCompletedToast || 'Compressed %d track(s), saved %s', compressed, saved))
        } else {
            showToast(msgs.value.coverCompressAllSmallToast || 'All covers are already under 1 MB')
        }
    } catch (e) {
        coverCompressResult.value = null
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        coverCompressBusy.value = false
        if (progressStarted) finishProgress()
    }
}

async function handleAnalyzeLogs() {
    if (logBusy.value) return
    logBusy.value = true
    try {
        logStats.value = await AnalyzeLogs()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
        logStats.value = null
    } finally {
        logBusy.value = false
    }
}

async function handleOpenLogsDir() {
    try {
        await OpenLogsDir()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

async function handleClearCache() {
    if (installDomainBusy.value) return
    cacheBusy.value = true
    try {
        await CleanCache()
        try {
            cacheSize.value = await GetCacheSize()
        } catch (_) {
            cacheSize.value = 0
        }
        showToast(msgs.value.cacheCleanComplete || 'Cache cleared')
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        cacheBusy.value = false
    }
}

// ---- Experimental Features ----

function handleExperimentalToggle() {
    if (experimentalConfirmBusy.value) return
    if (experimentalEnabled.value) {
        experimentalEnabled.value = false
        return
    }
    showExperimentalConfirm.value = true
    experimentalCountdown.value = 5
    clearInterval(experimentalTimer)
    experimentalTimer = setInterval(() => {
        experimentalCountdown.value--
        if (experimentalCountdown.value <= 0) {
            clearInterval(experimentalTimer)
            experimentalTimer = null
        }
    }, 1000)
}

function cancelExperimental() {
    if (experimentalConfirmBusy.value) return
    showExperimentalConfirm.value = false
    clearInterval(experimentalTimer)
    experimentalTimer = null
    experimentalCountdown.value = 0
}

async function confirmExperimental() {
    if (experimentalCountdown.value > 0 || experimentalConfirmBusy.value) return
    experimentalConfirmBusy.value = true
    try {
        await LogExperimentalEnabled()
        experimentalEnabled.value = true
        showExperimentalConfirm.value = false
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error logging experimental enable: ' + msg)
        showErrorToast(msg)
    } finally {
        experimentalConfirmBusy.value = false
    }
}

// ---- Global Keyboard (Escape for confirmation + Konami Code) ----

function handleKeydown(e) {
    if (e.key === 'Escape' && confirmation.value) {
        e.preventDefault()
        void answerConfirmation(false)
        return
    }
    if (confirmation.value) return
    const tag = e.target?.tagName
    if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || e.target?.isContentEditable) return

    const expected = konamiCode[konamiProgress.value.length]
    if (e.key === expected) {
        konamiProgress.value = [...konamiProgress.value, e.key]
        if (konamiProgress.value.length === konamiCode.length) {
            konamiProgress.value = []
            const url = konamiUrls[Math.floor(Math.random() * konamiUrls.length)]
            BrowserOpenURL(url)
        }
    } else {
        konamiProgress.value = e.key === konamiCode[0] ? [e.key] : []
    }
}

// ---- Anti-Piracy ----

async function handlePickApDir() {
    if (audioDomainBusy.value) return
    try {
        const dir = await ID3PickDir()
        if (dir && !isUnmounted) apDir.value = dir
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

async function handlePickApFile() {
    if (audioDomainBusy.value) return
    try {
        const path = await ID3PickFile()
        if (path && !isUnmounted) apFile.value = path
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    }
}

function apBackupKey() {
    if (apScope.value === 'folder') return apDir.value
    if (apScope.value === 'file') return apFile.value ? apFile.value + '_ap' : 'single'
    return 'playlist_' + apPlaylistId.value
}

function apIsReady() {
    if (apScope.value === 'folder') return !!apDir.value
    if (apScope.value === 'file') return !!apFile.value
    return apPlaylistId.value >= 0
}

let apBackupSeq = 0
async function refreshApBackupStatus() {
    const seq = ++apBackupSeq
    if (!apIsReady()) {
        apHasBackup.value = false
        return
    }
    const scope = apScope.value
    const dir = apDir.value
    const fileKey = apBackupKey()
    const plId = apPlaylistId.value
    const lib = dbPath.value
    if (scope === 'playlist' && (!lib || playlistsLibrary.value !== lib)) {
        apHasBackup.value = false
        return
    }
    try {
        let exists = false
        if (scope === 'folder') {
            exists = await ID3HasAntiPiracyBackup(dir)
        } else if (scope === 'file') {
            exists = await ID3HasAntiPiracyBackupKey(fileKey)
        } else {
            exists = await ID3HasAntiPiracyBackupPlaylist(plId, lib)
        }
        if (seq === apBackupSeq && !isUnmounted) {
            apHasBackup.value = !!exists
        }
    } catch (e) {
        if (seq === apBackupSeq && !isUnmounted) {
            apHasBackup.value = false
        }
        addLog('Anti-piracy backup status check failed: ' + errorMessage(e))
    }
}

watch([apScope, apDir, apFile, apPlaylistId, dbPath, playlistsLibrary], () => {
    void refreshApBackupStatus()
})

async function handleAntiPiracyV1() {
    if (audioDomainBusy.value || !apIsReady()) return
    const library = dbPath.value
    const scope = apScope.value
    if (scope === 'playlist' && playlistsLibrary.value !== library) return
    if (apHasBackup.value) {
        showErrorToast(msgs.value.antiPiracyBackupExistsError || 'An active backup already exists for this target. Restore it before running again')
        return
    }
    const directory = apDir.value
    const file = apFile.value
    const playlistId = apPlaylistId.value
    const backupKey = apBackupKey()

    apBusy.value = true
    try {
        const ok = await confirmAction(
            msgs.value.antiPiracyV1ConfirmMessage || 'Back up and clear basic identifying tags for selected audio files. Continue?',
            msgs.value.antiPiracyV1ConfirmTitle || msgs.value.antiPiracyV1Button || confirmationLabels.value[0]
        )
        if (!ok || isUnmounted || (scope === 'playlist' && dbPath.value !== library)) return
        let count = 0
        if (scope === 'folder') {
            count = await ID3AntiPiracyV1(directory)
        } else if (scope === 'file') {
            count = await ID3AntiPiracyV1Paths([file], backupKey)
        } else {
            count = await ID3AntiPiracyV1Playlist(playlistId, library)
        }
        showToast(fmtMsg(msgs.value.antiPiracyV1DoneToast || 'v1 complete: cleared basic tags on %d file(s)', count))
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        apBusy.value = false
        await refreshApBackupStatus()
    }
}

async function handleAntiPiracyV2() {
    if (audioDomainBusy.value || !apIsReady()) return
    const library = dbPath.value
    const scope = apScope.value
    if (scope === 'file') {
        showErrorToast(msgs.value.antiPiracyNeedTwoTracksToast || 'v2 shuffle requires at least 2 supported audio files')
        return
    }
    if (scope === 'playlist' && playlistsLibrary.value !== library) return
    if (apHasBackup.value) {
        showErrorToast(msgs.value.antiPiracyBackupExistsError || 'An active backup already exists for this target. Restore it before running again')
        return
    }
    const directory = apDir.value
    const playlistId = apPlaylistId.value

    apBusy.value = true
    try {
        const ok = await confirmAction(
            msgs.value.antiPiracyV2ConfirmMessage || 'Back up and shuffle basic identifying tags across selected audio files. Continue?',
            msgs.value.antiPiracyV2ConfirmTitle || msgs.value.antiPiracyV2Button || confirmationLabels.value[0]
        )
        if (!ok || isUnmounted || (scope === 'playlist' && dbPath.value !== library)) return
        let count = 0
        if (scope === 'folder') {
            count = await ID3AntiPiracyV2(directory)
        } else {
            count = await ID3AntiPiracyV2Playlist(playlistId, library)
        }
        showToast(fmtMsg(msgs.value.antiPiracyV2DoneToast || 'v2 complete: shuffled basic tags on %d file(s)', count))
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        apBusy.value = false
        await refreshApBackupStatus()
    }
}

async function handleAntiPiracyRestore() {
    if (audioDomainBusy.value || !apIsReady()) return
    const library = dbPath.value
    const scope = apScope.value
    if (scope === 'playlist' && playlistsLibrary.value !== library) return
    const directory = apDir.value
    const backupKey = apBackupKey()
    const playlistId = apPlaylistId.value

    apBusy.value = true
    try {
        const ok = await confirmAction(
            msgs.value.antiPiracyRestoreConfirmMessage || 'Restore the original tags for the selected scope from backup?',
            msgs.value.antiPiracyRestoreConfirmTitle || msgs.value.antiPiracyRestoreButton || confirmationLabels.value[0]
        )
        if (!ok || isUnmounted || (scope === 'playlist' && dbPath.value !== library)) return
        let count = 0
        if (scope === 'folder') {
            count = await ID3AntiPiracyRestore(directory)
        } else if (scope === 'file') {
            count = await ID3AntiPiracyRestorePaths(backupKey)
        } else {
            count = await ID3AntiPiracyRestorePlaylist(playlistId, library)
        }
        showToast(fmtMsg(msgs.value.antiPiracyRestoreDoneToast || 'Restore complete: restored tags on %d file(s)', count))
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        apBusy.value = false
        await refreshApBackupStatus()
    }
}

// ---- Playlists & Drives ----

async function loadPlaylists() {
    const library = dbPath.value
    if (!library) {
        playlistsLoadSeq++
        playlistsLoading.value = false
        playlistsLibrary.value = ''
        playlists.value = []
        return
    }
    const seq = ++playlistsLoadSeq
    playlistsLoading.value = true
    try {
        const items = await ListPlaylists(library)
        if (seq !== playlistsLoadSeq || dbPath.value !== library || isUnmounted) return
        if (playlistsLibrary.value !== library) {
            apPlaylistId.value = -1
            coverCompressPlaylistId.value = -1
        }
        playlistsLibrary.value = library
        playlists.value = Array.isArray(items) ? items : []
    } catch (e) {
        if (seq !== playlistsLoadSeq || isUnmounted) return
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
        playlists.value = []
    } finally {
        if (seq === playlistsLoadSeq) {
            playlistsLoading.value = false
        }
    }
}

async function handleSelectPlaylist(pl) {
    if (!pl) return
    const library = dbPath.value
    const seq = ++playlistTracksSeq
    selectedPlaylist.value = pl
    playlistVisibleCount.value = LIST_PAGE_SIZE
    playlistTracksLoading.value = true
    try {
        const tracks = await GetPlaylistTracks(pl.id)
        if (seq !== playlistTracksSeq || dbPath.value !== library || selectedPlaylist.value?.id !== pl.id || isUnmounted) return
        playlistTracks.value = Array.isArray(tracks) ? tracks : []
    } catch (e) {
        if (seq !== playlistTracksSeq || isUnmounted) return
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
        playlistTracks.value = []
    } finally {
        if (seq === playlistTracksSeq) {
            playlistTracksLoading.value = false
        }
    }
}

function formatTime(seconds) {
    if (!seconds) return '--:--'
    const m = Math.floor(seconds / 60)
    const s = Math.floor(seconds % 60)
    return m + ':' + (s < 10 ? '0' : '') + s
}

async function loadDrives() {
    const seq = ++drivesLoadSeq
    drivesLoading.value = true
    try {
        const list = await ListDrives()
        if (seq === drivesLoadSeq && !isUnmounted) {
            drives.value = Array.isArray(list) ? list : []
        }
    } catch (e) {
        if (seq === drivesLoadSeq && !isUnmounted) {
            addLog('Error: ' + errorMessage(e))
            drives.value = []
        }
    } finally {
        if (seq === drivesLoadSeq) {
            drivesLoading.value = false
        }
    }
}

async function handleRefreshDrives() {
    if (dbDomainBusy.value || drivesLoading.value || drivesRefreshing.value) return
    drivesRefreshing.value = true
    try {
        try {
            const status = await Refresh()
            await applyStatus(status)
        } catch (e) {
            addLog('Refresh error: ' + errorMessage(e))
        }
        await Promise.all([loadDrives(), refreshBackups()])
    } finally {
        drivesRefreshing.value = false
    }
}

async function handleClickDrive(driveInfo) {
    if (dbDomainBusy.value || !driveInfo?.letter) return
    const prevDrive = selectedDrive.value
    selectedDrive.value = driveInfo.letter
    dbBusy.value = true
    try {
        const status = await SelectDrive(driveInfo.letter)
        await applyStatus(status)
    } catch (e) {
        selectedDrive.value = prevDrive
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        dbBusy.value = false
    }
}

// ---- Devices tab (MSI cleanup) ----

async function scanMSIInternal() {
    msiSelected.value = []
    const orphans = await ScanMSIOrphans()
    if (isUnmounted) return
    msiOrphans.value = Array.isArray(orphans) ? orphans : []
    msiScanned.value = true
}

async function handleScanMSI() {
    if (installDomainBusy.value) return
    msiBusy.value = true
    try {
        await scanMSIInternal()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
        msiOrphans.value = []
    } finally {
        msiBusy.value = false
    }
}

function toggleMSI(code) {
    if (installDomainBusy.value) return
    const idx = msiSelected.value.indexOf(code)
    if (idx === -1) {
        msiSelected.value.push(code)
    } else {
        msiSelected.value.splice(idx, 1)
    }
}

async function handleCleanMSI() {
    if (installDomainBusy.value || msiSelected.value.length === 0) return
    const codes = [...msiSelected.value]
    msiBusy.value = true
    try {
        await CleanMSIOrphans(codes)
        showToast(msgs.value.msiCleanComplete || 'Cleanup Complete')
        await scanMSIInternal()
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg || msgs.value.msiCleanError || 'Cleanup Failed')
        }
    } finally {
        msiBusy.value = false
    }
}

// ---- ID3 Editor ----

let id3LoadSeq = 0

function clearID3Selection() {
    if (audioDomainBusy.value) return
    id3LoadSeq++
    editingTrack.value = null
    id3File.value = ''
    id3Title.value = ''
    id3Artist.value = ''
    id3Album.value = ''
    id3Year.value = ''
    id3Genre.value = ''
    id3Cover.value = ''
}

async function handleEditTrackFromPlaylist(track) {
    if (!track?.path || audioDomainBusy.value) return
    const loadPromise = loadID3(track.path, track)
    void switchTab('audio')
    await loadPromise
}

async function handleID3Pick() {
    if (audioDomainBusy.value) return
    try {
        const path = await ID3PickFile()
        if (!path || isUnmounted || audioDomainBusy.value) return
        await loadID3(path, null)
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    }
}

function handleID3DragOver() {
    if (!audioDomainBusy.value) {
        id3DragOver.value = true
    }
}

async function handleID3DropPaths(paths) {
    id3DragOver.value = false
    if (isUnmounted || activeTab.value !== 'audio' || audioDomainBusy.value) return
    if (!Array.isArray(paths) || paths.length === 0) return
    const match = paths.find(p => typeof p === 'string' && SUPPORTED_AUDIO_EXT_RE.test(p.trim()))
    if (!match) {
        showErrorToast(msgs.value.id3UnsupportedDropToast || 'Unsupported file format. Drop a supported audio file (MP3 / FLAC / WAV / AIFF / M4A / OGG)')
        return
    }
    await loadID3(match, null)
}

async function loadID3(path, track = null) {
    if (!path) return
    const seq = ++id3LoadSeq
    id3Busy.value = true
    try {
        const info = await ID3ReadTag(path)
        if (seq !== id3LoadSeq || isUnmounted) return
        editingTrack.value = track
        id3File.value = path
        id3Title.value = info?.title || ''
        id3Artist.value = info?.artist || ''
        id3Album.value = info?.album || ''
        id3Year.value = info?.year || ''
        id3Genre.value = info?.genre || ''
        id3Cover.value = ''
        let cover = ''
        try {
            cover = (await ID3GetCover(path)) || ''
        } catch (coverErr) {
            addLog('ID3 cover read error: ' + errorMessage(coverErr))
        }
        if (seq !== id3LoadSeq || id3File.value !== path || isUnmounted) return
        id3Cover.value = cover
    } catch (e) {
        if (seq !== id3LoadSeq || isUnmounted) return
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        if (seq === id3LoadSeq) {
            id3Busy.value = false
        }
    }
}

async function handleID3Save() {
    if (audioDomainBusy.value || !id3File.value) return
    const targetPath = id3File.value
    id3Busy.value = true
    try {
        await ID3WriteTag(targetPath, id3Title.value, id3Artist.value, id3Album.value, id3Year.value, id3Genre.value)
        if (id3File.value === targetPath && !isUnmounted) {
            showToast(msgs.value.id3SaveSuccessToast || 'Tags saved')
        }
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        id3Busy.value = false
    }
}

async function handleID3SetCover() {
    if (audioDomainBusy.value || !id3File.value) return
    const targetPath = id3File.value
    id3Busy.value = true
    try {
        await ID3SetCover(targetPath, '')
        if (id3File.value === targetPath && !isUnmounted) {
            try {
                const updatedCover = (await ID3GetCover(targetPath)) || ''
                if (id3File.value === targetPath && !isUnmounted) {
                    id3Cover.value = updatedCover
                }
            } catch (coverErr) {
                addLog('ID3 cover reload error: ' + errorMessage(coverErr))
            }
            showToast(msgs.value.id3CoverSetToast || 'Cover updated')
        }
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        id3Busy.value = false
    }
}

async function handleID3ClearCover() {
    if (audioDomainBusy.value || !id3File.value) return
    const targetPath = id3File.value
    id3Busy.value = true
    try {
        await ID3ClearCover(targetPath)
        if (id3File.value === targetPath && !isUnmounted) {
            id3Cover.value = ''
            showToast(msgs.value.id3CoverClearedToast || 'Cover removed')
        }
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        id3Busy.value = false
    }
}

async function handleID3ClearAll() {
    if (audioDomainBusy.value || !id3File.value) return
    const targetPath = id3File.value
    id3Busy.value = true
    try {
        const ok = await confirmAction(
            msgs.value.id3ClearAllConfirmMessage || 'Clear all metadata tags and embedded cover art from this file? This cannot be undone.',
            msgs.value.id3ClearAllConfirmTitle || msgs.value.id3ClearAllButton || confirmationLabels.value[0]
        )
        if (!ok || id3File.value !== targetPath || isUnmounted) return
        await ID3ClearAll(targetPath)
        if (id3File.value === targetPath && !isUnmounted) {
            id3Title.value = ''
            id3Artist.value = ''
            id3Album.value = ''
            id3Year.value = ''
            id3Genre.value = ''
            id3Cover.value = ''
            showToast(msgs.value.id3AllClearedToast || 'All tags cleared')
        }
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        id3Busy.value = false
    }
}

// ---- USB Unlock ----

async function checkUSBDrive() {
    const seq = ++usbCheckSeq
    try {
        const drive = await USBUnlockAvailable()
        if (seq !== usbCheckSeq || isUnmounted) return
        const nextDrive = drive || ''
        if (nextDrive !== usbDrive.value) {
            usbBlockers.value = []
        }
        usbDrive.value = nextDrive
    } catch (_) {
        if (seq !== usbCheckSeq || isUnmounted) return
        usbDrive.value = ''
        usbBlockers.value = []
    }
}

async function handleUSBScan() {
    if (usbDomainBusy.value || !usbDrive.value) return
    const drive = usbDrive.value
    usbBusy.value = true
    try {
        const blockers = await USBUnlockScan(drive)
        if (isUnmounted) return
        usbBlockers.value = Array.isArray(blockers) ? blockers : []
        if (usbBlockers.value.length === 0) {
            showToast(msgs.value.usbNoBlockersToast || 'No blocking processes found', 'info')
        }
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
        usbBlockers.value = []
    } finally {
        usbBusy.value = false
    }
}

async function handleUSBUnlock() {
    if (usbDomainBusy.value || !usbDrive.value) return
    const drive = usbDrive.value
    usbBusy.value = true
    try {
        const ok = await confirmAction(
            fmtMsg(
                msgs.value.usbUnlockConfirmMessage || 'Terminate non-Engine DJ processes locking drive %s? Unsaved data in those programs may be lost.',
                drive
            ),
            msgs.value.usbUnlockConfirmTitle || msgs.value.usbUnlockTitle || confirmationLabels.value[0]
        )
        if (!ok || isUnmounted) return
        const killed = await USBUnlockKill(drive)
        usbBlockers.value = []
        if (killed > 0) {
            showToast(fmtMsg(msgs.value.usbUnlockSuccessToast || 'Terminated %d blocking process(es)', killed))
        } else {
            showToast(msgs.value.usbNoBlockersToast || 'No blocking processes found', 'info')
        }
        await checkUSBDrive()
    } catch (e) {
        if (!isCancelledError(e)) {
            const msg = errorMessage(e)
            addLog('Error: ' + msg)
            showErrorToast(msg)
        }
    } finally {
        usbBusy.value = false
    }
}

// ---- MIDI 2.0 ----

async function checkMIDI2Status() {
    try {
        const status = await MIDI2Status()
        if (!isUnmounted) midi2Status.value = status || 'unavailable'
    } catch (_) {
        if (!isUnmounted) midi2Status.value = 'unavailable'
    }
}

async function handleMIDI2Disable() {
    if (midi2Busy.value) return
    midi2Busy.value = true
    try {
        await MIDI2Disable()
        showToast(msgs.value.midi2DisabledToast || 'MIDI 2.0 disabled (restart Windows for full effect)')
        await checkMIDI2Status()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        midi2Busy.value = false
    }
}

async function handleMIDI2Enable() {
    if (midi2Busy.value) return
    midi2Busy.value = true
    try {
        await MIDI2Enable()
        showToast(msgs.value.midi2EnabledToast || 'MIDI 2.0 re-enabled (restart Windows for full effect)')
        await checkMIDI2Status()
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Error: ' + msg)
        showErrorToast(msg)
    } finally {
        midi2Busy.value = false
    }
}

async function switchTab(tab) {
    activeTab.value = tab
    if (tab === 'diagnostics') {
        void refreshCompatibilityRecords()
        try {
            const size = await GetCacheSize()
            if (!isUnmounted) cacheSize.value = size
        } catch (_) {}
    }
    if (tab === 'database') {
        await Promise.all([
            loadDrives(),
            refreshBackups(),
            dbPath.value && playlistsLibrary.value !== dbPath.value ? loadPlaylists() : Promise.resolve(),
        ])
    }
    if (tab === 'devices') {
        await Promise.all([checkUSBDrive(), checkMIDI2Status()])
    }
    if (tab === 'audio') {
        if (dbPath.value && (playlists.value.length === 0 || playlistsLibrary.value !== dbPath.value)) {
            await loadPlaylists()
        }
        await refreshApBackupStatus()
    }
}

async function openGitHub() {
    try {
        await OpenRepository()
    } catch (e) {
        addLog('Error: ' + errorMessage(e))
    }
}

let langSeq = 0
let langQueue = Promise.resolve()
function changeLanguage(lang) {
    if (!lang) return Promise.resolve()
    const seq = ++langSeq
    const run = async () => {
        if (seq !== langSeq || isUnmounted) return
        try {
            await SetLanguage(lang)
            if (seq !== langSeq || isUnmounted) return
            suppressSettingsSave = true
            try {
                currentLang.value = lang
            } finally {
                suppressSettingsSave = false
            }
            await loadMessages()
        } catch (e) {
            if (seq !== langSeq || isUnmounted) return
            const msg = errorMessage(e)
            addLog('SetLanguage failed: ' + msg)
            showErrorToast(msg)
        }
    }
    langQueue = langQueue.then(run, run)
    return langQueue
}

async function checkForUpdates(manual = false) {
    if (checkingUpdate.value) return
    checkingUpdate.value = true
    try {
        const result = await CheckForUpdates(APP_VERSION_LABEL)
        if (isUnmounted) return
        if (result?.error) {
            addLog('Update check failed: ' + result.error)
            if (manual) showErrorToast(result.error)
        } else if (result?.hasUpdate) {
            if (!isAllowedUpdateURL(result.url)) {
                const msg = 'Blocked untrusted release URL: ' + String(result.url || '')
                addLog(msg)
                if (manual) showErrorToast(msg)
                return
            }
            updateAvailable.value = true
            updateInfo.value = result
            addLog('New version available: ' + result.version)
        } else {
            updateAvailable.value = false
            updateInfo.value = result || null
            addLog('You are using the latest version')
            if (manual) {
                showToast(msgs.value.updateUpToDateToast || 'You are using the latest version', 'info')
            }
        }
    } catch (e) {
        const msg = errorMessage(e)
        addLog('Update check error: ' + msg)
        if (manual) showErrorToast(msg)
    } finally {
        checkingUpdate.value = false
    }
}

function openUpdatePage() {
    const url = updateInfo.value?.url
    if (!isAllowedUpdateURL(url)) {
        addLog('Blocked untrusted update URL: ' + String(url || ''))
        return
    }
    BrowserOpenURL(url)
}

let marqueeInterval = null
let updateCheckTimer = null
const eventUnsubscribers = []

onMounted(async () => {
    isUnmounted = false

    // Register Wails event subscriptions and global listeners synchronously before any await
    // so backend confirmation/status/log events and file drops are never missed or leaked.
    eventUnsubscribers.push(EventsOn('log', appendLog))
    eventUnsubscribers.push(EventsOn('confirmation', request => {
        if (!isUnmounted && request) {
            confirmationQueue.value.push(request)
        }
    }))
    eventUnsubscribers.push(EventsOn('progress', value => {
        if (!isUnmounted) {
            progress.value = Math.max(0, Math.min(100, Number(value || 0) * 100))
        }
    }))
    eventUnsubscribers.push(EventsOn('statusUpdate', status => {
        void handleStatusUpdateEvent(status)
    }))

    try {
        OnFileDrop((_x, _y, paths) => {
            void handleID3DropPaths(paths)
        }, true)
    } catch (error) {
        addLog('OnFileDrop registration failed: ' + errorMessage(error))
    }

    window.addEventListener('error', logWindowError)
    window.addEventListener('unhandledrejection', logUnhandledRejection)
    window.addEventListener('resize', handleWindowResize)
    window.addEventListener('keydown', handleKeydown)

    try {
        const initial = await GetLogEntries()
        if (!isUnmounted && Array.isArray(initial)) {
            const existing = new Set(logs.value.map(entry => entry.text))
            const merged = [
                ...initial.filter(line => !existing.has(line)).map(text => ({ id: ++nextLogId, text })),
                ...logs.value,
            ].slice(-2000)
            logs.value = merged
        }
    } catch (error) {
        addLog(errorMessage(error))
    }
    if (isUnmounted) return

    try {
        await loadSettings()
    } catch (error) {
        const msg = errorMessage(error)
        addLog('Load setting.json failed: ' + msg)
        showErrorToast(msg)
    }
    if (isUnmounted) return

    await syncWindowState()
    if (isUnmounted) return

    await refreshEngineCache(true)
    if (isUnmounted) return

    cachePoll = setInterval(() => {
        void refreshEngineCache(false)
    }, 2000)

    try {
        WindowSetAlwaysOnTop(alwaysOnTop.value)
    } catch (_) {}

    try {
        await loadMessages()
    } catch (error) {
        addLog('Load messages failed: ' + errorMessage(error))
    }
    if (isUnmounted) return

    await detectStatus()
    if (isUnmounted) return

    try {
        const size = await GetCacheSize()
        if (!isUnmounted) cacheSize.value = size
    } catch (_) {}
    if (isUnmounted) return

    marqueeInterval = setInterval(() => {
        if (marqueeTexts.value.length > 1) {
            currentMarquee.value = (currentMarquee.value + 1) % marqueeTexts.value.length
        }
    }, 5000)

    updateCheckTimer = setTimeout(() => {
        updateCheckTimer = null
        if (!isUnmounted) void checkForUpdates(false)
    }, 1000)
})

onUnmounted(() => {
    isUnmounted = true

    for (const off of eventUnsubscribers) {
        try {
            if (typeof off === 'function') off()
        } catch (_) {}
    }
    eventUnsubscribers.length = 0

    try {
        OnFileDropOff()
    } catch (_) {}

    for (const timer of toastTimers.values()) clearTimeout(timer)
    toastTimers.clear()

    if (cachePoll) {
        clearInterval(cachePoll)
        cachePoll = null
    }
    if (marqueeInterval) {
        clearInterval(marqueeInterval)
        marqueeInterval = null
    }
    if (experimentalTimer) {
        clearInterval(experimentalTimer)
        experimentalTimer = null
    }
    if (updateCheckTimer) {
        clearTimeout(updateCheckTimer)
        updateCheckTimer = null
    }
    if (progressHideTimer) {
        clearTimeout(progressHideTimer)
        progressHideTimer = null
    }
    if (resizeDebounceTimer) {
        clearTimeout(resizeDebounceTimer)
        resizeDebounceTimer = null
    }
    if (deviceRefreshTimer) {
        clearTimeout(deviceRefreshTimer)
        deviceRefreshTimer = null
    }
    if (logScrollRaf !== null) {
        cancelAnimationFrame(logScrollRaf)
        logScrollRaf = null
    }

    for (const request of confirmationQueue.value) {
        if (request.resolve) request.resolve(false)
        else RespondToConfirmation(request.id, false).catch(() => {})
    }
    confirmationQueue.value = []

    window.removeEventListener('error', logWindowError)
    window.removeEventListener('unhandledrejection', logUnhandledRejection)
    window.removeEventListener('resize', handleWindowResize)
    window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
    <div class="notification-stack">
        <Transition name="toast">
            <section v-if="confirmation" class="confirmation-bubble" role="alertdialog" aria-labelledby="confirmation-title" aria-describedby="confirmation-message" @keydown.esc.prevent="answerConfirmation(false)">
                <svg class="notification-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v6m0 4h.01"/></svg>
                <div class="toast-copy">
                    <strong id="confirmation-title" class="toast-title">{{ confirmation.title }}</strong>
                    <p id="confirmation-message" class="toast-description">{{ confirmation.message }}</p>
                    <div class="confirmation-actions">
                        <button id="confirmation-cancel" type="button" class="btn btn-secondary no-drag" :disabled="confirmationBusy" @click="answerConfirmation(false)">{{ msgs.cancelButton || confirmationLabels[1] }}</button>
                        <button type="button" class="btn btn-primary no-drag" :disabled="confirmationBusy" @click="answerConfirmation(true)">{{ confirmationLabels[0] }}</button>
                    </div>
                </div>
                <button type="button" class="toast-close no-drag" :disabled="confirmationBusy" :aria-label="uiText.closeWindow" @click="answerConfirmation(false)">×</button>
            </section>
        </Transition>
        <TransitionGroup name="toast" tag="div" class="toast-list" @after-enter="startToastTimer">
            <div v-for="toast in toasts" :key="toast.id" :data-toast-id="toast.id" class="toast" :class="'toast-' + toast.type" :role="toast.type === 'error' ? 'alert' : 'status'">
                <svg class="notification-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path :d="toastIcons[toast.type] || toastIcons.info"/></svg>
                <div class="toast-copy"><strong class="toast-title">{{ toast.title }}</strong><p class="toast-description">{{ toast.description }}</p></div>
                <button type="button" class="toast-close no-drag" :aria-label="uiText.closeWindow" @click="closeToast(toast.id)">×</button>
            </div>
        </TransitionGroup>
    </div>

    <div class="app-shell">
    <div class="header wails-drag">
        <div class="header-left">
            <img class="app-logo" :src="appLogo" alt="" draggable="false" />
            <span class="app-title">{{ msgs.appTitle || 'Engine Tools' }}</span>
            <span class="marquee-text" :key="currentMarquee">{{ marqueeTexts[currentMarquee] }}</span>
        </div>
        <div class="header-right">
            <button v-if="updateAvailable" type="button" class="update-badge no-drag" @click="openUpdatePage" :title="msgs.updateTooltip || 'New version available'" :aria-label="msgs.updateTooltip || msgs.updateBadge || 'Update'">
                {{ msgs.updateBadge || 'Update' }}
            </button>
            <span v-else-if="checkingUpdate" class="update-badge no-drag checking">
                {{ msgs.updateChecking || 'Checking...' }}
            </span>
            <button type="button" class="github-link no-drag" @click="openGitHub" aria-label="GitHub" title="GitHub">
                <svg class="github-icon" viewBox="0 0 16 16" fill="currentColor" width="16" height="16" aria-hidden="true"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z"/></svg>
            </button>
            <button type="button" class="author-handle no-drag" @click="openGitHub" aria-label="GitHub @LaokeQwQ">@LaokeQwQ</button>
            <button type="button" class="update-check-btn no-drag" :disabled="checkingUpdate" @click="checkForUpdates(true)" :title="msgs.updateCheckButton || 'Check for Updates'" :aria-label="msgs.updateCheckButton || 'Check for Updates'">
                <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                    <polyline points="23 4 23 10 17 10"></polyline>
                    <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"></path>
                </svg>
            </button>
            <div class="window-controls no-drag">
                <button type="button" class="window-control" :aria-label="uiText.minimise" :title="uiText.minimise" @click="WindowMinimise">
                    <svg viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" aria-hidden="true"><path d="M1 6.5h10" /></svg>
                </button>
                <button type="button" class="window-control" :aria-label="windowMaximised ? uiText.restoreWindow : uiText.maximise" :title="windowMaximised ? uiText.restoreWindow : uiText.maximise" @click="toggleWindowMaximise">
                    <svg v-if="windowMaximised" viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" aria-hidden="true"><path d="M3.5 3.5v-2h7v7h-2" /><rect x="1.5" y="3.5" width="7" height="7" /></svg>
                    <svg v-else viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" aria-hidden="true"><rect x="1.5" y="1.5" width="9" height="9" /></svg>
                </button>
                <button type="button" class="window-control window-close" :aria-label="uiText.closeWindow" :title="uiText.closeWindow" @click="Quit">
                    <svg viewBox="0 0 12 12" width="12" height="12" fill="none" stroke="currentColor" aria-hidden="true"><path d="m1.5 1.5 9 9m0-9-9 9" /></svg>
                </button>
            </div>
        </div>
    </div>

    <aside class="sidebar no-drag">
        <nav :aria-label="uiText.workspace">
            <div v-for="group in ['workspace', 'maintenance', 'preferences']" :key="group" class="nav-group">
                <div class="nav-group-title">{{ uiText[group] }}</div>
                <button v-for="item in navigation.filter(entry => entry.group === group)" :key="item.id"
                    type="button" class="nav-item" :class="{ active: activeTab === item.id }"
                    :aria-current="activeTab === item.id ? 'page' : undefined" @click="switchTab(item.id)">
                    <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path :d="item.icon" /></svg>
                    <span>{{ item.title }}</span>
                </button>
            </div>
        </nav>
        <div class="sidebar-version">v{{ APP_VERSION_LABEL }}</div>
    </aside>
    <main class="workspace" id="workspace">
        <div class="page-heading" :key="activeTab">
            <div>
                <div class="page-eyebrow">{{ uiText[currentPage.group] }}</div>
                <h1>{{ currentPage.title }}</h1>
                <p>{{ currentPage.description }}</p>
            </div>
        </div>
    <!-- STATUS TAB -->
    <div class="content overview-content" v-show="activeTab === 'status'">
        <div class="info-card">
            <div class="info-row" v-if="windowsVersion">
                <span class="info-label">{{ msgs.windowsVersionLabel || 'Windows' }}</span>
                <span class="info-value" :title="windowsVersion">{{ windowsVersion }}</span>
            </div>
            <div class="info-row">
                <span class="info-label">{{ msgs.installPathLabel || 'Path' }}</span>
                <span class="info-value-group">
                    <span class="info-value" :class="{ muted: !installPath }" :title="installPath">{{ pathDisplay }}</span>
                    <button
                        v-if="installPath"
                        type="button"
                        class="folder-btn no-drag"
                        :title="msgs.installPathLabel || 'Install Path'"
                        :aria-label="msgs.installPathLabel || 'Install Path'"
                        @click="openInstallDir"
                    >
                        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
                    </button>
                </span>
            </div>
            <div class="info-row">
                <span class="info-label">{{ msgs.engineVersionLabel || 'Version' }}</span>
                <span class="info-value" :class="{ muted: !engineVersion }" :title="versionDisplay">{{ versionDisplay }}</span>
            </div>
        </div>

        <section class="overview-panel compatibility-panel">
            <div class="panel-heading cache-panel-heading">
                <span>{{ uiText.compatibility }}</span>
                <span class="cache-help">
                    <button type="button" class="cache-help-button no-drag" :aria-label="encodingHint" aria-describedby="encoding-help-tooltip">?</button>
                    <span id="encoding-help-tooltip" class="cache-help-tooltip" role="tooltip">{{ encodingHint }}</span>
                </span>
            </div>
        <div class="status-grid">
            <div class="status-card" :class="isAdmin ? 'status-success' : 'status-error'">
                <div class="status-text">
                    <div class="status-title">{{ msgs.adminStatusLabel || 'Admin Privileges' }}</div>
                    <div class="status-detail">{{ adminStatusText }}</div>
                </div>
            </div>

            <div class="status-card" :class="utf8Enabled ? 'status-warning' : 'status-success'">
                <div class="status-text">
                    <div class="status-title">{{ msgs.utf8StatusLabel || 'System UTF-8 Support' }}</div>
                    <div class="status-detail">{{ utf8StatusText }}</div>
                </div>
            </div>

            <div class="status-card" :class="manifestConfigured ? 'status-success' : 'status-error'">
                <div class="status-text">
                    <div class="status-title">{{ msgs.manifestStatusLabel || 'External Manifest' }}</div>
                    <div class="status-detail">{{ manifestStatusText }}</div>
                </div>
            </div>

            <div class="status-card status-card-row" :class="stemsDetected ? 'status-success' : 'status-warning'">
                <div class="status-text">
                    <div class="status-title">{{ msgs.stemsStatusLabel || 'STEM Processor' }}</div>
                    <div class="status-detail">{{ stemsStatusText }}</div>
                </div>
                <button
                    v-if="stemsDetected"
                    type="button"
                    class="folder-btn no-drag"
                    :title="msgs.stemsStatusLabel || 'STEM Processor'"
                    :aria-label="msgs.stemsStatusLabel || 'STEM Processor'"
                    @click="openStemsDir"
                >
                    <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
                </button>
            </div>
        </div>

        <div class="actions status-actions">
            <button
                type="button"
                class="btn btn-primary no-drag"
                @click="handleFix"
                :disabled="installDomainBusy || !installPath"
            >
                <span v-if="fixing" class="loading-spinner"></span>
                <span class="fix-button-label">{{ fixing ? (msgs.progressFixing || 'Fixing...') : (msgs.fixButton || 'Fix Unicode Character Encoding Issues').replace(/\s*([（(])/, '\n$1') }}</span>
            </button>

            <button
                v-if="manifestConfigured"
                type="button"
                class="btn btn-restore-all no-drag"
                @click="handleRestore"
                :disabled="installDomainBusy || !installPath"
            >
                {{ msgs.restoreButton || 'Restore Fix' }}
            </button>

            <button
                v-if="utf8Enabled"
                type="button"
                class="btn btn-secondary no-drag"
                @click="handleOpenRegionSettings"
            >
                {{ msgs.openRegionSettings || 'Open Region Settings' }}
            </button>
        </div>
        </section>
        <section class="engine-cache-section overview-panel" :aria-label="cacheCopy.title">
            <div class="library-section-title cache-panel-heading">
                <span>{{ cacheCopy.title }}</span>
                <span class="cache-help">
                    <button type="button" class="cache-help-button no-drag" :aria-label="cacheInstallCopy.hint" aria-describedby="cache-help-tooltip">?</button>
                    <span id="cache-help-tooltip" class="cache-help-tooltip" role="tooltip">{{ cacheInstallCopy.hint }}</span>
                </span>
            </div>
            <div class="status-grid">
                <div class="status-card" :class="engineCache.running ? 'status-success' : 'status-warning'">
                    <div class="status-text">
                        <div class="status-title">{{ cacheCopy.process }}</div>
                        <div class="status-detail">{{ cacheProcessLabel }}</div>
                    </div>
                </div>
                <div class="status-card cache-hit-card" :class="engineCache.active ? 'status-success' : engineCache.error ? 'status-error' : 'status-warning'">
                    <div class="status-text" aria-live="polite">
                        <div class="cache-hit-heading">
                            <div class="status-title">{{ cacheCopy.cache }}</div>
                            <span v-if="engineCache.active" class="cache-hit-stats" :title="cacheStatsLabel">{{ cacheStatsLabel }}</span>
                        </div>
                        <div class="status-detail">{{ cacheStatusLabel }}</div>
                    </div>
                </div>
                <div class="status-card cache-install-status" :class="engineCache.installed ? 'status-success' : engineCache.installStatus === 'conflict' ? 'status-error' : 'status-warning'">
                    <div class="status-text">
                        <div class="status-title">{{ ({ zh: '安装状态', en: 'Installation', ja: 'インストール状態', ko: '설치 상태' }[currentLang] || 'Installation') }}</div>
                        <div class="status-detail">{{ ({ zh: { installed: '已安装', missing: '未安装', outdated: '需要更新', conflict: 'DLL 冲突' }, en: { installed: 'Installed', missing: 'Not installed', outdated: 'Update required', conflict: 'DLL conflict' }, ja: { installed: 'インストール済み', missing: '未インストール', outdated: '更新が必要', conflict: 'DLL の競合' }, ko: { installed: '설치됨', missing: '설치 안 됨', outdated: '업데이트 필요', conflict: 'DLL 충돌' } }[currentLang] || { installed: 'Installed', missing: 'Not installed', outdated: 'Update required', conflict: 'DLL conflict' })[engineCache.installStatus || 'missing'] }}</div>
                    </div>
                </div>
                <div class="status-card cache-proxy-version" :class="engineCache.installed ? 'status-success' : 'status-warning'">
                    <div class="status-text">
                        <div class="status-title">version.dll {{ ({ zh: '版本', en: 'version', ja: 'バージョン', ko: '버전' }[currentLang] || 'version') }}</div>
                        <div class="status-detail">{{ engineCache.proxyVersion || '—' }}</div>
                    </div>
                </div>
            </div>
            <div class="actions status-actions">
                <button type="button" class="btn btn-primary no-drag" @click="handleEngineCacheInstall(false)"
                    :disabled="installDomainBusy || engineCache.busy || engineCache.running || engineCache.installStatus === 'conflict' || !installPath">
                    {{ engineCache.installed ? cacheInstallCopy.reinstall : cacheInstallCopy.install }}
                </button>
                <button type="button" class="btn btn-restore-all no-drag" @click="handleEngineCacheInstall(true)"
                    :disabled="installDomainBusy || engineCache.busy || engineCache.running || !engineCache.installed">
                    {{ cacheInstallCopy.uninstall }}
                </button>
            </div>
            <div v-if="engineCache.installError" class="engine-cache-error" role="alert">{{ engineCache.installError }}</div>
            <div v-if="engineCache.error" class="engine-cache-error" role="alert">{{ engineCache.error }}</div>
        </section>
    </div>

    <!-- DATABASE TAB -->
    <div class="content library-content" v-show="activeTab === 'database'">
        <div class="library-section">
            <div class="section-header-row">
                <div class="library-section-title">{{ msgs.dbSelectDriveLabel || 'Select Drive' }}</div>
                <button type="button" class="btn btn-secondary btn-inline no-drag" :disabled="dbDomainBusy || drivesLoading || drivesRefreshing" @click="handleRefreshDrives">
                    {{ msgs.refreshButton || 'Refresh' }}
                </button>
            </div>
            <div class="drive-grid no-drag">
                <button
                    v-for="d in drives"
                    :key="d.letter"
                    type="button"
                    class="drive-chip"
                    :class="{ active: selectedDrive === d.letter }"
                    :aria-pressed="selectedDrive === d.letter"
                    :disabled="dbDomainBusy"
                    @click="handleClickDrive(d)"
                >
                    <span class="drive-letter">{{ d.letter }}</span>
                    <span class="drive-count">{{ fmtMsg(msgs.driveTracksCount || '%d tracks', d.trackCount) }}</span>
                </button>
            </div>
        </div>

        <div class="info-card" v-if="dbDetected">
            <div class="info-row">
                <span class="info-label">{{ msgs.dbLibraryPathLabel || 'Database Path' }}</span>
                <span class="info-value-group">
                    <span class="info-value">{{ dbPathDisplay }}</span>
                    <button
                        type="button"
                        class="folder-btn no-drag"
                        :title="msgs.dbLibraryPathLabel || 'Database Path'"
                        :aria-label="msgs.dbLibraryPathLabel || 'Database Path'"
                        @click="openDBDir"
                    >
                        <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>
                    </button>
                </span>
            </div>
        </div>
        <div v-else-if="selectedDrive && !dbDetected" class="status-card status-error">
            <div class="status-text">
                <div class="status-detail">{{ msgs.dbLibraryNotFound || 'Engine Library not found' }}</div>
            </div>
        </div>

        <template v-if="dbDetected">
            <div class="library-section">
                <div class="library-section-title">{{ msgs.dbBackupButton || 'Backup' }}</div>
                <input
                    class="text-input no-drag"
                    type="text"
                    v-model="backupNote"
                    :placeholder="msgs.dbBackupNotePlaceholder || 'Optional: enter a note'"
                    :disabled="dbDomainBusy"
                />
                <button type="button" class="btn btn-primary no-drag" @click="handleBackup" :disabled="dbDomainBusy">
                    <span v-if="dbBusy" class="loading-spinner"></span>
                    {{ dbBusy ? (msgs.dbBackingUp || 'Backing up...') : (msgs.dbBackupButton || 'Backup') }}
                </button>
            </div>

            <div class="library-section">
                <div class="library-section-title">{{ msgs.dbRestoreButton || 'Restore' }}</div>
                <select class="text-input no-drag" v-model="selectedBackup" :disabled="dbDomainBusy || backups.length === 0">
                    <option value="" disabled>{{ msgs.dbRestoreSelectDate || 'Select date to restore' }}</option>
                    <option v-for="b in backups" :key="b.filename" :value="b.filename">
                        {{ b.date }}{{ b.note ? ' — ' + b.note : '' }}
                    </option>
                </select>
                <div v-if="backups.length === 0" class="library-stats">{{ msgs.dbNoBackups || 'No Backups' }}</div>
                <button
                    type="button"
                    class="btn btn-restore-all no-drag"
                    @click="handleRestoreDB"
                    :disabled="dbDomainBusy || !selectedBackup"
                >
                    {{ dbBusy ? (msgs.dbRestoring || 'Restoring...') : (msgs.dbRestoreButton || 'Restore') }}
                </button>
            </div>

            <div class="library-section">
                <div class="library-section-title">{{ msgs.dbOptimizeButton || 'Optimize' }}</div>
                <button type="button" class="btn btn-secondary no-drag" @click="handleOptimize" :disabled="dbDomainBusy">
                    <span v-if="dbBusy" class="loading-spinner"></span>
                    {{ dbBusy ? (msgs.dbOptimizing || 'Optimizing...') : (msgs.dbOptimizeButton || 'Optimize') }}
                </button>
            </div>

            <div class="library-section">
                <div class="library-section-title">{{ msgs.dbRepairButton || 'Repair' }}</div>
                <button type="button" class="btn btn-secondary no-drag" @click="handleRepair" :disabled="dbDomainBusy">
                    <span v-if="dbBusy" class="loading-spinner"></span>
                    {{ dbBusy ? (msgs.dbRepairing || 'Repairing...') : (msgs.dbRepairButton || 'Repair') }}
                </button>
            </div>

            <!-- Playlist Viewer -->
            <div class="library-section" style="margin-top: 12px;">
                <div class="library-section-title">{{ msgs.tabPlaylist || 'Playlists' }}</div>
                <div v-if="playlists.length === 0 && !playlistLoading" class="library-stats">{{ msgs.dbNoneFound || 'Not Found' }}</div>
                <div v-if="playlistLoading && !selectedPlaylist" class="library-stats">{{ msgs.loadingLabel || 'Loading...' }}</div>
                <div v-if="playlists.length > 0" class="playlist-chips">
                    <button
                        v-for="pl in playlists"
                        :key="pl.id"
                        type="button"
                        class="playlist-chip no-drag"
                        :class="{ active: selectedPlaylist && selectedPlaylist.id === pl.id }"
                        :aria-pressed="Boolean(selectedPlaylist && selectedPlaylist.id === pl.id)"
                        :disabled="dbDomainBusy"
                        @click="handleSelectPlaylist(pl)"
                    >
                        {{ pl.title }} <span class="playlist-chip-count">{{ pl.count }}</span>
                    </button>
                </div>
            </div>

            <div v-if="selectedPlaylist && playlistTracks.length > 0" class="library-section" style="margin-top: 4px;">
                <div class="playlist-track-list" @scroll.passive="handlePlaylistScroll">
                    <button
                        v-for="(t, i) in visiblePlaylistTracks"
                        :key="`${t.id}-${i}`"
                        type="button"
                        class="playlist-track-row playlist-track-btn no-drag"
                        :class="{ 'track-editing': editingTrack && editingTrack.id === t.id }"
                        :disabled="!t.path || audioDomainBusy"
                        @click="t.path && handleEditTrackFromPlaylist(t)"
                    >
                        <span class="playlist-track-num">{{ i + 1 }}</span>
                        <div class="playlist-track-info">
                            <div class="playlist-track-title">{{ t.title || t.filename }}</div>
                            <div class="playlist-track-artist">{{ t.artist }}</div>
                        </div>
                        <span class="playlist-track-bpm" v-if="t.bpm">{{ Math.round(t.bpm) }}</span>
                        <span class="playlist-track-bpm" v-if="t.camelot" style="color:var(--accent);font-size:10px;">{{ t.camelot }}</span>
                        <span class="playlist-track-time">{{ formatTime(t.length) }}</span>
                    </button>
                    <button
                        v-if="playlistTracks.length > visiblePlaylistTracks.length"
                        type="button"
                        class="btn btn-secondary list-load-more-btn no-drag"
                        @click="playlistVisibleCount += LIST_PAGE_SIZE"
                    >
                        {{ uiText.loadMore }} ({{ playlistTracks.length - visiblePlaylistTracks.length }})
                    </button>
                </div>
            </div>
        </template>

        <!-- Library Stats -->
        <div class="library-section" style="margin-top:12px;" v-if="dbDetected">
            <div class="library-section-title">{{ msgs.libraryStatsTitle || 'Library Stats' }}</div>
            <button type="button" class="btn btn-secondary no-drag" @click="handleLibraryStats" :disabled="dbDomainBusy">
                <span v-if="libraryStatsBusy" class="loading-spinner"></span>
                {{ libraryStatsBusy ? (msgs.libraryStatsBusy || 'Analyzing...') : (msgs.libraryStatsButton || 'Show Stats') }}
            </button>
            <template v-if="libraryStats">
                <div class="info-card" style="margin-top:8px;">
                    <div class="info-row"><span class="info-label">{{ msgs.totalTracksLabel || 'Total Tracks' }}</span><span class="info-value">{{ libraryStats.totalTracks }}</span></div>
                    <div class="info-row"><span class="info-label">{{ msgs.totalDurationLabel || 'Total Duration' }}</span><span class="info-value">{{ formatDuration(libraryStats.totalDuration) }}</span></div>
                    <div class="info-row"><span class="info-label">{{ msgs.librarySizeLabel || 'Library Size' }}</span><span class="info-value">{{ formatBytes(libraryStats.totalFileBytes) }}</span></div>
                    <div class="info-row"><span class="info-label">{{ msgs.analyzedLabel || 'Analyzed' }}</span><span class="info-value">{{ libraryStats.analyzedTracks }}<span class="muted" style="font-size:11px;"> / {{ libraryStats.totalTracks }}</span></span></div>
                    <div class="info-row" v-if="libraryStats.missingTracks > 0">
                        <span class="info-label" style="color:var(--error)">{{ msgs.missingTracksTitle || 'Missing Tracks' }}</span>
                        <span class="info-value" style="color:var(--error)">{{ libraryStats.missingTracks }}</span>
                    </div>
                    <div class="info-row"><span class="info-label">{{ msgs.playHistoryNeverPlayed || 'Never Played' }}</span><span class="info-value">{{ libraryStats.neverPlayed }}</span></div>
                </div>
                <div v-if="libraryStats.topGenres && libraryStats.topGenres.length > 0" class="info-card" style="margin-top:6px;">
                    <div class="info-row" v-for="g in libraryStats.topGenres.slice(0,5)" :key="g.key">
                        <span class="info-label">{{ g.key }}</span><span class="info-value muted">{{ g.count }}</span>
                    </div>
                </div>
                <div v-if="libraryStats.fileTypes && libraryStats.fileTypes.length > 0" class="info-card" style="margin-top:6px;">
                    <div class="info-row" v-for="f in libraryStats.fileTypes" :key="f.key">
                        <span class="info-label">{{ f.key }}</span><span class="info-value muted">{{ f.count }}</span>
                    </div>
                </div>
            </template>
        </div>

        <!-- Missing Tracks -->
        <div class="library-section" style="margin-top:12px;" v-if="dbDetected">
            <div class="library-section-title" style="color:var(--error)">{{ msgs.missingTracksTitle || 'Missing Tracks' }}</div>
            <div class="library-stats">{{ msgs.missingTracksDesc || 'Scan for tracks whose file path is no longer valid' }}</div>
            <button type="button" class="btn btn-primary no-drag" @click="handleScanMissing" :disabled="dbDomainBusy">
                <span v-if="missingBusy" class="loading-spinner"></span>
                {{ missingBusy ? (msgs.missingTracksScanning || 'Scanning...') : (msgs.missingTracksScan || 'Scan Missing Files') }}
            </button>
            <template v-if="missingScanned">
                <div v-if="missingTracks.length === 0" class="status-card status-success" style="margin-top:8px;">
                    <div class="status-text"><div class="status-detail">{{ msgs.missingTracksNone || 'All files accessible ✓' }}</div></div>
                </div>
                <template v-else>
                    <div class="library-section-title" style="margin-top:8px;color:var(--error)">{{ missingTracks.length }} {{ msgs.missingTracksTitle || 'Missing Tracks' }}</div>
                    <div class="drive-select-row" style="margin-bottom:6px;">
                        <button type="button" class="btn btn-secondary no-drag" style="flex:1;font-size:11px;" @click="toggleAllMissing" :disabled="dbDomainBusy">
                            {{ missingSelected.size === missingTracks.length ? (msgs.missingTracksDeselectAll || 'Deselect All') : (msgs.missingTracksSelectAll || 'Select All') }}
                        </button>
                        <button type="button" class="btn btn-restore-all no-drag" style="flex:1;font-size:11px;" @click="handleRemoveMissing" :disabled="dbDomainBusy || missingSelected.size === 0">
                            {{ msgs.missingTracksRemove || 'Remove from Database' }} {{ missingSelected.size > 0 ? '(' + missingSelected.size + ')' : '' }}
                        </button>
                    </div>
                    <div class="playlist-track-list" style="max-height:200px;overflow-y:auto;" @scroll.passive="handleMissingScroll">
                        <label
                            v-for="(t, i) in visibleMissingTracks"
                            :key="`${t.id}-${i}`"
                            class="playlist-track-row missing-track-row no-drag"
                            :class="{ selected: missingSelected.has(t.id) }"
                        >
                            <input type="checkbox" :checked="missingSelected.has(t.id)" :disabled="dbDomainBusy" @change="toggleMissingTrack(t.id)" />
                            <div class="playlist-track-info">
                                <div class="playlist-track-title" style="color:var(--error)">{{ t.title || t.filename }}</div>
                                <div class="playlist-track-artist">{{ t.artist }}</div>
                            </div>
                        </label>
                        <button
                            v-if="missingTracks.length > visibleMissingTracks.length"
                            type="button"
                            class="btn btn-secondary list-load-more-btn no-drag"
                            @click="missingVisibleCount += LIST_PAGE_SIZE"
                        >
                            {{ uiText.loadMore }} ({{ missingTracks.length - visibleMissingTracks.length }})
                        </button>
                    </div>
                </template>
            </template>
        </div>

        <!-- Play Stats -->
        <div class="library-section" style="margin-top:12px;" v-if="dbDetected">
            <div class="library-section-title">{{ msgs.playHistoryTitle || 'Play History' }}</div>
            <button type="button" class="btn btn-secondary no-drag" @click="handlePlayStats" :disabled="dbDomainBusy">
                <span v-if="playStatsBusy" class="loading-spinner"></span>
                {{ playStatsBusy ? (msgs.playHistoryLoading || 'Loading...') : (msgs.playHistoryLoad || 'Load Stats') }}
            </button>
            <template v-if="playStats">
                <div class="playlist-chips" style="margin-top:8px;">
                    <button type="button" class="playlist-chip no-drag" :class="{ active: playStatsTab === 'most' }" :aria-pressed="playStatsTab === 'most'" @click="playStatsTab = 'most'">{{ msgs.playHistoryMostPlayed || 'Most Played' }}</button>
                    <button type="button" class="playlist-chip no-drag" :class="{ active: playStatsTab === 'recent' }" :aria-pressed="playStatsTab === 'recent'" @click="playStatsTab = 'recent'">{{ msgs.playHistoryRecent || 'Recently Played' }}</button>
                    <button type="button" class="playlist-chip no-drag" :class="{ active: playStatsTab === 'never' }" :aria-pressed="playStatsTab === 'never'" @click="playStatsTab = 'never'">{{ msgs.playHistoryNeverPlayed || 'Never Played' }}</button>
                </div>

                <!-- Played tracks (sorted by recency — Engine DJ has no per-track play count) -->
                <div v-if="playStatsTab === 'most'" class="playlist-track-list" style="max-height:220px;overflow-y:auto;margin-top:4px;">
                    <div v-if="!playStats.mostPlayed || playStats.mostPlayed.length === 0" class="library-stats">{{ msgs.dbNoneFound || 'Not Found' }}</div>
                    <div v-for="(t, i) in playStats.mostPlayed" :key="`${t.id}-${i}`" class="playlist-track-row">
                        <div class="playlist-track-info">
                            <div class="playlist-track-title">{{ t.title || '—' }}</div>
                            <div class="playlist-track-artist">{{ t.artist }}</div>
                        </div>
                        <span class="playlist-track-time" style="font-size:10px;">{{ (t.lastPlayed || '').slice(0,10) }}</span>
                    </div>
                </div>

                <!-- Recently Played: list -->
                <div v-if="playStatsTab === 'recent'" class="playlist-track-list" style="max-height:220px;overflow-y:auto;margin-top:4px;">
                    <div v-if="!playStats.recentPlayed || playStats.recentPlayed.length === 0" class="library-stats">{{ msgs.dbNoneFound || 'Not Found' }}</div>
                    <div v-for="(t, i) in playStats.recentPlayed" :key="`${t.id}-${i}`" class="playlist-track-row">
                        <div class="playlist-track-info">
                            <div class="playlist-track-title">{{ t.title }}</div>
                            <div class="playlist-track-artist">{{ t.artist }}</div>
                        </div>
                        <span class="playlist-track-time" style="font-size:10px;">{{ (t.lastPlayed || '').slice(0,10) }}</span>
                    </div>
                </div>

                <!-- Never Played: list -->
                <div v-if="playStatsTab === 'never'" class="playlist-track-list" style="max-height:220px;overflow-y:auto;margin-top:4px;">
                    <div v-if="!playStats.neverPlayed || playStats.neverPlayed.length === 0" class="library-stats">{{ msgs.dbNoneFound || 'Not Found' }}</div>
                    <div v-for="(t, i) in playStats.neverPlayed" :key="`${t.id}-${i}`" class="playlist-track-row">
                        <div class="playlist-track-info">
                            <div class="playlist-track-title">{{ t.title }}</div>
                            <div class="playlist-track-artist">{{ t.artist }}</div>
                        </div>
                        <span class="playlist-track-bpm" style="color:var(--text-secondary)">{{ t.bpm > 0 ? Math.round(t.bpm) : '' }}</span>
                    </div>
                </div>
            </template>
        </div>
    </div>

    <!-- AUDIO -->
    <div class="content tools-content" v-show="activeTab === 'audio'">
        <section class="tool-panel panel-wide">
        <!-- ID3 Editor -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.id3EditorTitle || 'ID3 Tag Editor' }}</div>

            <!-- Drop zone / file picker (uses Wails native OnFileDrop + --wails-drop-target: drop) -->
            <button
                type="button"
                class="id3-drop-zone no-drag"
                :class="{ 'drop-active': id3DragOver }"
                :disabled="audioDomainBusy"
                @click="handleID3Pick"
                @dragover.prevent="handleID3DragOver"
                @dragleave="id3DragOver = false"
                @drop.prevent="id3DragOver = false"
            >
                <span v-if="id3File" class="id3-drop-filename">{{ id3FileName }}</span>
                <span v-else class="id3-drop-hint">{{ msgs.id3DropZoneHint || 'Drop audio file here, or click to select' }}</span>
            </button>

            <!-- Hint if loaded from playlist -->
            <div v-if="editingTrack" class="library-stats" style="margin-top:4px;font-size:11px;">
                {{ editingTrack.artist ? editingTrack.artist + ' — ' : '' }}{{ editingTrack.title || editingTrack.filename }}
                <button
                    type="button"
                    class="id3-clear-btn no-drag"
                    :disabled="audioDomainBusy"
                    :aria-label="msgs.cancelButton || 'Cancel'"
                    @click="clearID3Selection"
                >✕</button>
            </div>
        </div>

        <template v-if="id3File">
            <div class="info-card">
                <div class="id3-cover-row">
                    <img
                        v-if="id3Cover"
                        :src="id3Cover"
                        :alt="id3Title ? `${id3Title} cover art` : (id3FileName || 'Album cover art')"
                        class="id3-cover-img"
                    />
                    <div v-else class="id3-cover-placeholder">{{ msgs.noCoverLabel || 'No Cover' }}</div>
                    <div class="id3-cover-actions">
                        <button type="button" class="btn btn-secondary no-drag id3-cover-btn" @click="handleID3SetCover" :disabled="audioDomainBusy">{{ msgs.changeCoverLabel || 'Change' }}</button>
                        <button type="button" class="btn btn-secondary no-drag id3-cover-btn" @click="handleID3ClearCover" :disabled="audioDomainBusy || !id3Cover">{{ msgs.removeCoverLabel || 'Remove' }}</button>
                    </div>
                </div>
            </div>
            <div class="library-section">
                <input class="text-input no-drag" v-model="id3Title" :placeholder="msgs.id3TitlePlaceholder || 'Title'" :disabled="audioDomainBusy" />
                <input class="text-input no-drag" v-model="id3Artist" :placeholder="msgs.id3ArtistPlaceholder || 'Artist'" :disabled="audioDomainBusy" />
                <input class="text-input no-drag" v-model="id3Album" :placeholder="msgs.id3AlbumPlaceholder || 'Album'" :disabled="audioDomainBusy" />
                <div class="drive-select-row">
                    <input class="text-input no-drag" v-model="id3Year" :placeholder="msgs.id3YearPlaceholder || 'Year'" :disabled="audioDomainBusy" style="flex:1" />
                    <input class="text-input no-drag" v-model="id3Genre" :placeholder="msgs.id3GenrePlaceholder || 'Genre'" :disabled="audioDomainBusy" style="flex:1" />
                </div>
                <div class="drive-select-row">
                    <button type="button" class="btn btn-primary no-drag" style="flex:1" @click="handleID3Save" :disabled="audioDomainBusy">{{ msgs.id3SaveButton || 'Save' }}</button>
                    <button type="button" class="btn btn-restore-all no-drag" style="flex:1" @click="handleID3ClearAll" :disabled="audioDomainBusy">{{ msgs.id3ClearAllButton || 'Clear All' }}</button>
                </div>
            </div>
        </template>
        </section>
        <section class="tool-panel" v-if="experimentalEnabled">
        <!-- BPM / Key Write-back (experimental) -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.bpmKeySyncTitle || 'BPM / Key Write-back' }}</div>
            <div class="library-stats">{{ msgs.bpmKeySyncDesc || "Write Engine DJ's analyzed BPM and key back to audio file tags (TBPM / TKEY)" }}</div>
            <button type="button" class="btn btn-secondary no-drag" @click="handleLoadSyncPreview" :disabled="dbDomainBusy || audioDomainBusy || !dbDetected">
                {{ syncPreviewLoaded ? syncPreviewTracks.length + ' ' + (msgs.bpmKeySyncReady || 'tracks ready') : (msgs.syncPreviewButton || msgs.bpmKeySyncLoad || 'Preview Tracks') }}
            </button>
            <template v-if="syncPreviewLoaded">
                <div class="info-card" style="margin-top:6px;" v-if="syncPreviewTracks.length > 0">
                    <div class="info-row" v-for="t in syncPreviewTracks.slice(0,5)" :key="t.id">
                        <span class="info-label" style="max-width:60%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">{{ t.artist ? t.artist + ' – ' + t.title : t.title }}</span>
                        <span class="info-value" style="color:var(--text-secondary);font-size:11px;">{{ t.bpm > 0 ? Math.round(t.bpm) + ' BPM' : '' }}{{ t.camelot ? ' · ' + t.camelot : '' }}</span>
                    </div>
                    <div v-if="syncPreviewTracks.length > 5" class="info-row">
                        <span class="info-label muted">… {{ msgs.andMoreLabel || 'and' }} {{ syncPreviewTracks.length - 5 }} {{ msgs.tracksUnit || 'more' }}</span>
                    </div>
                </div>
                <button v-if="syncPreviewTracks.length > 0"
                    type="button"
                    class="btn btn-primary no-drag" style="margin-top:6px;"
                    @click="handleSyncBPMKey" :disabled="dbDomainBusy || audioDomainBusy">
                    <span v-if="syncBusy" class="loading-spinner"></span>
                    {{ syncBusy ? (msgs.bpmKeySyncWriting || 'Writing...') : (msgs.bpmKeySyncWrite || 'Write Tags') + ' (' + syncPreviewTracks.length + ')' }}
                </button>
            </template>
            <template v-if="syncResult">
                <div class="status-card" :class="syncResult.failed > 0 ? 'status-warning' : 'status-success'" style="margin-top:8px;">
                    <div class="status-text">
                        <div class="status-detail">✓ {{ syncResult.success }} {{ msgs.bpmKeySyncWrite || 'Write Tags' }}{{ syncResult.failed > 0 ? '   ✗ ' + syncResult.failed + ' ' + (msgs.failedLabel || 'failed') : '' }}</div>
                    </div>
                </div>
            </template>
        </div>
        </section>
        <section class="tool-panel">
        <!-- Cover Art Compression -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.coverCompressTitle || 'Cover Compression' }}</div>

            <!-- Tips -->
            <div class="library-stats" style="border-left:3px solid var(--warning);padding-left:10px;margin-bottom:10px;">
                {{ msgs.coverCompressTip || 'Compressing covers to ≤1 MB improves Engine OS USB load performance.' }}
            </div>

            <!-- Scope selector -->
            <select class="text-input no-drag" v-model="coverCompressPlaylistId"
                :disabled="dbDomainBusy || audioDomainBusy || !dbDetected" style="margin-bottom:8px;">
                <option :value="-1">{{ msgs.coverCompressAllLibrary || 'Entire Library' }}</option>
                <option v-for="pl in playlists" :key="pl.id" :value="pl.id">
                    {{ pl.title }} ({{ pl.count }})
                </option>
            </select>

            <button type="button" class="btn btn-primary no-drag" @click="handleCompressCovers" :disabled="dbDomainBusy || audioDomainBusy || !dbDetected">
                <span v-if="coverCompressBusy" class="loading-spinner"></span>
                {{ coverCompressBusy ? (msgs.coverCompressCompressing || 'Compressing...') : (msgs.coverCompressButton || 'Compress Covers to ≤1 MB') }}
            </button>

            <!-- Result -->
            <template v-if="coverCompressResult">
                <div class="status-card"
                    :class="coverCompressResult.failed > 0 ? 'status-warning' : 'status-success'"
                    style="margin-top:8px;">
                    <div class="status-text">
                        <div class="status-detail">
                            ✓ {{ coverCompressResult.compressed }} {{ msgs.coverCompressedLabel || 'compressed' }}
                            <span v-if="coverCompressResult.savedBytes > 0" style="margin-left:6px;color:var(--accent)">
                                ({{ msgs.savedLabel || 'saved' }} {{ coverCompressResult.savedBytes >= 1048576
                                    ? (coverCompressResult.savedBytes/1048576).toFixed(1)+' MB'
                                    : Math.round(coverCompressResult.savedBytes/1024)+' KB' }})
                            </span>
                            · {{ coverCompressResult.skipped }} {{ msgs.skippedLabel || 'skipped' }}
                            <span v-if="coverCompressResult.failed > 0" style="color:var(--error);margin-left:4px;">
                                · ✗ {{ coverCompressResult.failed }} {{ msgs.failedLabel || 'failed' }}
                            </span>
                        </div>
                    </div>
                </div>
            </template>
        </div>
        </section>
        <section class="tool-panel panel-wide" v-if="experimentalEnabled">
        <!-- Anti-piracy (visible only when experimental features enabled) -->
        <div class="library-section" style="margin-top: 12px; border: 1px dashed var(--warning); border-radius: var(--radius-sm); padding: 12px;">
            <div class="section-header-row">
                <div class="library-section-title" style="color: var(--warning);">{{ msgs.antiPiracyTitle || 'Track Protection Mode' }}</div>
                <span v-if="apIsReady()" class="ap-backup-badge" :class="{ 'has-backup': apHasBackup }">
                    {{ apHasBackup ? (msgs.antiPiracyBackupExistsBadge || 'Backup Available') : (msgs.antiPiracyNoBackupBadge || 'No Backup') }}
                </span>
            </div>
            <div class="library-stats" style="margin-bottom:8px;">{{ msgs.antiPiracyDescription || 'Batch clear or shuffle basic metadata tags for selected audio files' }}</div>

            <!-- Scope selector -->
            <div class="playlist-chips" style="margin-bottom:8px;">
                <button type="button" class="playlist-chip no-drag" :class="{ active: apScope === 'file' }" :aria-pressed="apScope === 'file'" :disabled="audioDomainBusy" @click="apScope = 'file'">{{ msgs.antiPiracyScopeFile || 'Single File' }}</button>
                <button type="button" class="playlist-chip no-drag" :class="{ active: apScope === 'folder' }" :aria-pressed="apScope === 'folder'" :disabled="audioDomainBusy" @click="apScope = 'folder'">{{ msgs.antiPiracyScopeFolder || 'Folder' }}</button>
                <button type="button" class="playlist-chip no-drag" :class="{ active: apScope === 'playlist' }" :aria-pressed="apScope === 'playlist'" :disabled="audioDomainBusy" @click="apScope = 'playlist'">{{ msgs.antiPiracyScopePlaylist || 'Playlist' }}</button>
            </div>

            <!-- File picker -->
            <button v-if="apScope === 'file'" type="button" class="btn btn-secondary no-drag" @click="handlePickApFile" :disabled="audioDomainBusy">
                {{ apFile ? apFile.split(/[/\\]/).pop() : (msgs.antiPiracyPickFileButton || 'Select Audio File') }}
            </button>

            <!-- Folder picker -->
            <button v-if="apScope === 'folder'" type="button" class="btn btn-secondary no-drag" @click="handlePickApDir" :disabled="audioDomainBusy">
                {{ apDir || (msgs.antiPiracyPickFolderButton || 'Select Music Folder') }}
            </button>

            <!-- Playlist selector -->
            <select v-if="apScope === 'playlist'" class="text-input no-drag"
                v-model="apPlaylistId" :disabled="audioDomainBusy" style="margin-bottom:4px;">
                <option :value="-1" disabled>{{ msgs.antiPiracySelectPlaylistPlaceholder || 'Select Playlist' }}</option>
                <option v-for="pl in playlists" :key="pl.id" :value="pl.id">
                    {{ pl.title }} ({{ pl.count }})
                </option>
            </select>

            <!-- Action buttons -->
            <template v-if="apIsReady()">
                <div class="drive-select-row" style="margin-top: 8px;">
                    <button type="button" class="btn btn-restore-all no-drag" style="flex:1" @click="handleAntiPiracyV1" :disabled="audioDomainBusy">
                        <span v-if="apBusy" class="loading-spinner"></span>
                        {{ msgs.antiPiracyV1Button || 'v1 Clear Tags' }}
                    </button>
                    <button
                        type="button"
                        class="btn btn-restore-all no-drag"
                        style="flex:1"
                        @click="handleAntiPiracyV2"
                        :disabled="audioDomainBusy || apScope === 'file'"
                        :title="apScope === 'file' ? (msgs.antiPiracyNeedTwoTracksToast || '') : undefined"
                    >
                        <span v-if="apBusy" class="loading-spinner"></span>
                        {{ msgs.antiPiracyV2Button || 'v2 Shuffle Tags' }}
                    </button>
                </div>
                <button type="button" class="btn btn-secondary no-drag" style="margin-top: 6px;width:100%;" @click="handleAntiPiracyRestore" :disabled="audioDomainBusy">
                    {{ msgs.antiPiracyRestoreButton || 'Restore Backup' }}
                </button>
            </template>
        </div>
        </section>
    </div>

    <!-- DEVICES -->
    <div class="content tools-content" v-show="activeTab === 'devices'">
        <section class="tool-panel">
        <!-- USB Unlock -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="section-header-row">
                <div class="library-section-title">{{ msgs.usbUnlockTitle || 'USB Unlock' }}</div>
                <button type="button" class="btn btn-secondary btn-inline no-drag" :disabled="usbDomainBusy" @click="checkUSBDrive">
                    {{ msgs.refreshButton || 'Refresh' }}
                </button>
            </div>
            <div class="library-stats">
                {{ msgs.usbUnlockDescription || 'Scan and terminate non-Engine DJ processes locking a removable USB drive with Engine Library' }}
            </div>
            <button
                type="button"
                class="btn btn-primary no-drag"
                @click="handleUSBUnlock"
                :disabled="usbDomainBusy || !usbDrive"
            >
                <span v-if="usbBusy" class="loading-spinner"></span>
                {{ usbDrive ? ((msgs.usbUnlockButton || 'Unlock') + ' ' + usbDrive) : (msgs.usbNoDevice || 'No USB with Engine Library detected') }}
            </button>
            <button
                v-if="usbDrive"
                type="button"
                class="btn btn-secondary no-drag"
                @click="handleUSBScan"
                :disabled="usbDomainBusy"
            >
                {{ msgs.usbScanButton || 'Scan blocking processes' }}
            </button>
            <div v-if="usbBlockers.length > 0" class="info-card" style="margin-top: 6px;">
                <div v-for="p in usbBlockers" :key="p.pid" class="info-row">
                    <span class="info-label">{{ p.name }}</span>
                    <span class="info-value">PID {{ p.pid }}</span>
                </div>
            </div>
        </div>
        </section>
        <section class="tool-panel">
        <!-- MIDI 2.0 Toggle -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.midi2Title || 'MIDI 2.0 Control' }}</div>
            <div class="library-stats">
                {{ msgs.midi2Description || 'Disable Windows 11 MIDI 2.0 features while preserving MIDI 1.0 service' }}
            </div>
            <div v-if="midi2Status === 'enabled'" class="status-card status-warning" style="margin-bottom: 8px;">
                <div class="status-text">
                    <div class="status-detail">{{ msgs.midi2Enabled || 'MIDI 2.0 is currently enabled' }}</div>
                </div>
            </div>
            <div v-if="midi2Status === 'disabled'" class="status-card status-success" style="margin-bottom: 8px;">
                <div class="status-text">
                    <div class="status-detail">{{ msgs.midi2Disabled || 'MIDI 2.0 is currently disabled' }}</div>
                </div>
            </div>
            <div v-if="midi2Status === 'unavailable'" class="status-card status-error" style="margin-bottom: 8px;">
                <div class="status-text">
                    <div class="status-detail">{{ msgs.midi2Unavailable || 'MIDI 2.0 services not found on this system' }}</div>
                </div>
            </div>
            <div class="drive-select-row">
                <button
                    v-if="midi2Status === 'enabled'"
                    type="button"
                    class="btn btn-primary no-drag"
                    style="flex:1"
                    @click="handleMIDI2Disable"
                    :disabled="midi2Busy"
                >
                    <span v-if="midi2Busy" class="loading-spinner"></span>
                    {{ midi2Busy ? (msgs.midi2Disabling || 'Disabling...') : (msgs.midi2DisableButton || 'Disable MIDI 2.0') }}
                </button>
                <button
                    v-if="midi2Status === 'disabled'"
                    type="button"
                    class="btn btn-secondary no-drag"
                    style="flex:1"
                    @click="handleMIDI2Enable"
                    :disabled="midi2Busy"
                >
                    <span v-if="midi2Busy" class="loading-spinner"></span>
                    {{ midi2Busy ? (msgs.midi2Enabling || 'Enabling...') : (msgs.midi2EnableButton || 'Enable MIDI 2.0') }}
                </button>
                <button
                    v-if="midi2Status === 'unavailable'"
                    type="button"
                    class="btn btn-secondary no-drag"
                    style="flex:1"
                    disabled
                >
                    {{ msgs.midi2NotAvailableButton || 'Not Available' }}
                </button>
            </div>
        </div>
        </section>
        <section class="tool-panel panel-wide">
        <!-- MSI Cleanup -->
        <div class="library-section">
            <div class="library-section-title">{{ msgs.msiCleanupTitle || 'MSI Cleanup' }}</div>
            <div class="library-stats">
                {{ msgs.msiCleanupDescription || 'Scan and remove orphaned MSI installation residuals' }}
            </div>
            <button type="button" class="btn btn-primary no-drag" @click="handleScanMSI" :disabled="installDomainBusy">
                <span v-if="msiBusy" class="loading-spinner"></span>
                {{ msiBusy ? (msgs.msiScanning || 'Scanning...') : (msgs.msiCleanupButton || 'MSI Cleanup') }}
            </button>
        </div>

        <div v-if="msiScanned && msiOrphans.length === 0" class="status-card status-success">
            <div class="status-text">
                <div class="status-detail">{{ msgs.msiNoOrphans || 'No MSI orphans found' }}</div>
            </div>
        </div>

        <div v-if="msiOrphans.length > 0" class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ fmtMsg(msgs.msiFoundOrphans || '%d orphans found', msiOrphans.length) }}</div>
            <label
                v-for="o in msiOrphans"
                :key="o.productCode"
                class="msi-item no-drag"
            >
                <input
                    type="checkbox"
                    :checked="msiSelected.includes(o.productCode)"
                    @change="toggleMSI(o.productCode)"
                    :disabled="installDomainBusy"
                />
                <span class="msi-name">{{ o.displayName || o.productCode }}</span>
            </label>
            <button
                type="button"
                class="btn btn-restore-all no-drag"
                @click="handleCleanMSI"
                :disabled="installDomainBusy || msiSelected.length === 0"
            >
                {{ msiBusy ? (msgs.msiCleaning || 'Cleaning...') : (msgs.msiCleanupButton || 'MSI Cleanup') }}
            </button>
        </div>
        </section>
    </div>

    <!-- DIAGNOSTICS -->
    <div class="content tools-content" v-show="activeTab === 'diagnostics'">
        <section class="tool-panel panel-wide">
        <!-- Log Analysis -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.logAnalysisTitle || 'Log Analysis' }}</div>
            <div class="library-stats">
                {{ msgs.logAnalysisDescription || 'Analyze Engine DJ log files for errors and warnings' }}
            </div>
            <div class="drive-select-row">
                <button type="button" class="btn btn-primary no-drag" style="flex:1" @click="handleAnalyzeLogs" :disabled="logBusy">
                    <span v-if="logBusy" class="loading-spinner"></span>
                    {{ logBusy ? (msgs.logAnalyzing || 'Analyzing...') : (msgs.logAnalyzeButton || 'Analyze Logs') }}
                </button>
                <button type="button" class="btn btn-secondary no-drag" style="flex:1" @click="handleOpenLogsDir">
                    {{ msgs.logOpenDir || 'Open Logs Folder' }}
                </button>
            </div>
        </div>

        <template v-if="logStats">
            <div class="info-card">
                <div class="info-row">
                    <span class="info-label">{{ msgs.logTotalFiles || 'Log Files' }}</span>
                    <span class="info-value">{{ logStats.totalFiles }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.logTotalLines || 'Total Lines' }}</span>
                    <span class="info-value">{{ logStats.totalLines }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.logLatestFile || 'Latest Log' }}</span>
                    <span class="info-value">{{ logStats.latestLog }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.logInfoCount || 'Info' }}</span>
                    <span class="info-value" style="color: var(--text-secondary)">{{ logStats.infoCount }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.logWarningCount || 'Warnings' }}</span>
                    <span class="info-value" style="color: var(--warning)">{{ logStats.warningCount }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.logErrorCount || 'Errors' }}</span>
                    <span class="info-value" style="color: var(--error)">{{ logStats.errorCount }}</span>
                </div>
            </div>

            <div v-if="logStats.topErrors && logStats.topErrors.length > 0" class="library-section" style="margin-top: 8px;">
                <div class="library-section-title" style="color: var(--error)">{{ msgs.logTopErrors || 'Top Errors' }}</div>
                <div class="log-message-list">
                    <div v-for="(e, i) in logStats.topErrors" :key="'err' + i" class="log-message-item">
                        <span class="log-message-text">{{ e.message }}</span>
                        <span class="log-message-count">×{{ e.count }}</span>
                    </div>
                </div>
            </div>

            <div v-if="logStats.topWarnings && logStats.topWarnings.length > 0" class="library-section" style="margin-top: 8px;">
                <div class="library-section-title" style="color: var(--warning)">{{ msgs.logTopWarnings || 'Top Warnings' }}</div>
                <div class="log-message-list">
                    <div v-for="(w, i) in logStats.topWarnings" :key="'warn' + i" class="log-message-item">
                        <span class="log-message-text">{{ w.message }}</span>
                        <span class="log-message-count">×{{ w.count }}</span>
                    </div>
                </div>
            </div>
        </template>
        </section>
        <section class="tool-panel panel-wide">
        <!-- Cache Cleanup -->
        <div class="library-section" style="margin-top: 12px;">
            <div class="library-section-title">{{ msgs.cacheCleanTitle || 'Cache Cleanup' }}</div>
            <div class="library-stats">
                {{ msgs.cacheCleanDescription || 'Clear Engine DJ UI cache to fix display glitches' }}
            </div>
            <div v-if="cacheSizeText" class="library-stats" style="color: var(--warning)">{{ cacheSizeText }}</div>
            <button type="button" class="btn btn-primary no-drag" @click="handleClearCache" :disabled="installDomainBusy">
                <span v-if="cacheBusy" class="loading-spinner"></span>
                {{ cacheBusy ? (msgs.cacheCleaning || 'Clearing...') : (msgs.cacheCleanButton || 'Clear Cache') }}
            </button>
        </div>
        </section>
        <section class="tool-panel panel-wide compatibility-records">
            <div class="compatibility-records-heading">
                <div class="panel-heading">{{ compatibilityText.title }} <span class="compatibility-count">{{ compatibilityRecords.length }}</span></div>
                <div class="compatibility-record-actions">
                    <button type="button" class="btn btn-secondary no-drag" :disabled="compatibilityBusy" @click="refreshCompatibilityRecords">{{ compatibilityText.refresh }}</button>
                    <button type="button" class="btn btn-restore-all no-drag" :disabled="compatibilityBusy || !compatibilityRecords.length" @click="clearCompatibilityRecords()">{{ compatibilityText.clearAll }}</button>
                </div>
            </div>
            <p class="setting-description">{{ compatibilityText.description }}</p>
            <p v-if="!compatibilityRecords.length" class="compatibility-empty">{{ compatibilityText.empty }}</p>
            <div v-for="record in compatibilityRecords" :key="record.key" class="compatibility-record">
                <div class="compatibility-records-heading">
                    <div>
                        <div class="setting-label">Engine DJ · {{ (record.hashes?.['Engine DJ.exe'] || record.key).slice(0, 12) }}</div>
                        <div class="setting-description">{{ compatibilityText.checked }}: {{ formatCheckTime(record.checkedAt) }} · {{ compatibilityText.callers }}: {{ record.callers?.length || 0 }}</div>
                    </div>
                    <button type="button" class="btn btn-restore-all no-drag" :disabled="compatibilityBusy" @click="clearCompatibilityRecords(record.key)">{{ compatibilityText.clear }}</button>
                </div>
                <details class="compatibility-details">
                    <summary>{{ compatibilityText.details }}</summary>
                    <dl>
                        <template v-for="file in ['Engine DJ.exe', 'Qt6Core.dll', 'Qt6Network.dll']" :key="file">
                            <dt>{{ file }} · SHA-256</dt><dd><code>{{ record.hashes?.[file] || '—' }}</code></dd>
                        </template>
                        <dt>{{ compatibilityText.validator }}</dt><dd><code>{{ record.validator }}</code></dd>
                        <dt>{{ compatibilityText.callers }} · RVA</dt><dd><code>{{ (record.callers || []).map(value => '0x' + value.toString(16)).join(', ') }}</code></dd>
                    </dl>
                </details>
            </div>
        </section>
    </div>

    <!-- SETTINGS TAB -->
    <div class="content settings-content" v-show="activeTab === 'settings'">
        <section class="appearance-section">
            <div class="panel-heading">{{ uiText.appearance }}</div>
            <p class="setting-description">{{ uiText.appearanceDesc }}</p>
            <div class="theme-choices">
                <button v-for="theme in ['orange', 'dark', 'light']" :key="theme" type="button"
                    class="theme-option no-drag" :class="{ selected: uiTheme === theme }"
                    :aria-pressed="uiTheme === theme" @click="uiTheme = theme">
                    <span class="theme-preview" :class="'preview-' + theme" aria-hidden="true">
                        <span class="preview-sidebar"></span>
                        <span class="preview-main"><span></span><span></span><i></i></span>
                    </span>
                    <span class="theme-option-label">{{ uiText[theme] }}<span v-if="uiTheme === theme" aria-hidden="true">✓</span></span>
                </button>
            </div>
            <div class="setting-row">
                <div><div class="setting-label">{{ uiText.square }}</div><p class="setting-description">{{ uiText.squareDesc }}</p></div>
                <button type="button" class="setting-switch no-drag" role="switch" :aria-label="uiText.square"
                    :aria-checked="squareCorners" :class="{ on: squareCorners }" @click="squareCorners = !squareCorners"><span></span></button>
            </div>
            <p class="setting-footnote">{{ uiText.session }}</p>
        </section>
        <!-- Language -->
        <div class="library-section">
            <div class="library-section-title">{{ msgs.settingsLanguageLabel || 'Display Language' }}</div>
            <div class="drive-grid no-drag" style="flex-wrap:wrap;">
                <button v-for="lang in languages" :key="lang.code"
                    type="button"
                    class="drive-chip"
                    :class="{ active: currentLang === lang.code }"
                    :aria-pressed="currentLang === lang.code"
                    @click="changeLanguage(lang.code)">
                    <span class="drive-letter" style="font-size:12px;">{{ lang.native }}</span>
                </button>
            </div>
        </div>

        <!-- Window -->
        <div class="library-section" style="margin-top:12px;">
            <button type="button" class="always-on-top-setting no-drag" role="switch"
                :aria-checked="alwaysOnTop" @click="toggleAlwaysOnTop">
                <span class="toggle-switch" :class="{ on: alwaysOnTop }" aria-hidden="true">
                    <span class="toggle-knob"></span>
                </span>
                <span>{{ msgs.settingsAlwaysOnTop || 'Always on top' }}</span>
            </button>
        </div>
        <!-- Experimental Features -->
        <div class="library-section" style="margin-top:12px;">
            <div class="library-section-title">{{ msgs.settingsExperimentalLabel || 'Enable Experimental Features' }}</div>
            <div class="library-stats" style="margin-bottom:8px;">{{ msgs.settingsExperimentalDesc || 'Unlock hidden developer features. Handle with care.' }}</div>

            <!-- Toggle -->
            <button type="button" class="always-on-top-setting no-drag" role="switch"
                :aria-checked="experimentalEnabled" :disabled="experimentalConfirmBusy" @click="handleExperimentalToggle">
                <span class="toggle-switch" :class="{ on: experimentalEnabled }" aria-hidden="true">
                    <span class="toggle-knob"></span>
                </span>
                <span>{{ experimentalEnabled ? (msgs.settingsExperimentalEnabled || 'Enabled') : (msgs.settingsExperimentalDisabled || 'Disabled') }}</span>
            </button>

            <!-- Countdown confirm -->
            <div v-if="showExperimentalConfirm" class="info-card" style="margin-top:10px;border:1px solid var(--warning);">
                <div style="font-size:12px;color:var(--text-secondary);margin-bottom:8px;">
                    {{ msgs.settingsExperimentalConfirmMsg || '' }}
                </div>
                <div class="drive-select-row">
                    <button type="button" class="btn btn-restore-all no-drag" style="flex:1;"
                        :disabled="experimentalCountdown > 0 || experimentalConfirmBusy"
                        @click="confirmExperimental">
                        {{ experimentalCountdown > 0
                            ? (experimentalCountdown + 's...')
                            : (msgs.settingsExperimentalConfirmBtn || 'I understand the risks, enable') }}
                    </button>
                    <button type="button" class="btn btn-secondary no-drag" style="flex:1;"
                        :disabled="experimentalConfirmBusy"
                        @click="cancelExperimental">
                        {{ msgs.cancelButton || 'Cancel' }}
                    </button>
                </div>
            </div>
        </div>

        <!-- About -->
        <div class="library-section" style="margin-top:12px;">
            <div class="library-section-title">{{ msgs.settingsAboutTitle || 'About' }}</div>
            <div class="info-card">
                <div class="info-row">
                    <span class="info-label">Engine Tools</span>
                    <span class="info-value">v{{ APP_VERSION_LABEL }}</span>
                </div>
                <div class="info-row">
                    <span class="info-label">{{ msgs.settingsContributors || 'Contributors' }}</span>
                    <button type="button" class="author-link-btn no-drag" @click="openGitHub" aria-label="GitHub @LaokeQwQ">@LaokeQwQ</button>
                </div>
                <div class="info-row">
                    <span class="info-label muted" style="font-size:11px;">{{ msgs.settingsAboutDesc || 'Unofficial personal tool' }}</span>
                </div>
            </div>
        </div>
    </div>

    <div class="progress-wrapper">
        <div class="progress-bar" :class="{ active: showProgress }">
            <div class="progress-fill" :style="{ width: progress + '%' }"></div>
        </div>
    </div>

    </main>
    <section class="log-section" :class="{ collapsed: !consoleExpanded }">
        <button class="log-header no-drag" type="button" :aria-expanded="consoleExpanded" :aria-label="consoleExpanded ? uiText.collapse : uiText.expand" @click="consoleExpanded = !consoleExpanded">
            <span>{{ uiText.console }} <span class="log-count">{{ logs.length }}</span></span>
            <svg viewBox="0 0 20 20" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" :class="{ rotated: consoleExpanded }" aria-hidden="true"><path d="m5 8 5 5 5-5" /></svg>
        </button>
        <div class="log-body" v-if="consoleExpanded" ref="logContainer">
            <div v-if="!logs.length" class="log-empty">{{ uiText.emptyLog }}</div>
            <div v-for="entry in logs" :key="entry.id" class="log-entry">{{ entry.text }}</div>
        </div>
    </section>
    </div>
</template>

<style>
/* ID3 drop zone */
.id3-drop-zone {
  width: 100%;
  border: 1px dashed var(--control-border, var(--border));
  border-radius: var(--radius-sm, 6px);
  padding: 14px 12px;
  text-align: center;
  background: transparent;
  font-family: inherit;
  cursor: pointer;
  transition: border-color var(--motion-duration), background var(--motion-duration);
  font-size: 12px;
  color: var(--text-secondary);
  --wails-drop-target: drop;
}
.id3-drop-zone:hover:not(:disabled),
.id3-drop-zone.drop-active,
.id3-drop-zone.wails-drop-target-active {
  border-color: var(--accent);
  background: rgba(var(--accent-rgb, 99,179,237), 0.07);
  color: var(--accent);
}
.id3-drop-zone:disabled {
  opacity: 0.5;
  cursor: not-allowed;
  --wails-drop-target: none;
}
.id3-drop-filename {
  color: var(--text);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  display: block;
  max-width: 100%;
}
.id3-drop-hint {
  opacity: 0.7;
}

/* Toggle switch */
.toggle-switch {
  width: 40px;
  height: 22px;
  background: var(--bg-card-hover);
  border: 1px solid var(--border);
  border-radius: 11px;
  position: relative;
  cursor: pointer;
  transition: background var(--motion-duration);
  flex-shrink: 0;
}
.toggle-switch.on {
  background: var(--accent);
  border-color: var(--accent);
}
.toggle-knob {
  position: absolute;
  top: 2px;
  left: 2px;
  width: 16px;
  height: 16px;
  background: #fff;
  border-radius: 50%;
  transition: transform var(--motion-duration);
  box-shadow: 0 1px 3px rgba(0,0,0,0.3);
}
.toggle-switch.on .toggle-knob {
  transform: translateX(18px);
}

.track-editing {
  background: rgba(var(--accent-rgb, 99,179,237), 0.12) !important;
  outline: 1px solid var(--accent);
}
</style>

<style scoped>
.always-on-top-setting {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0;
    border: 0;
    background: transparent;
    color: inherit;
    font: inherit;
    font-size: 13px;
    cursor: pointer;
}

.always-on-top-setting .toggle-switch,
.always-on-top-setting .toggle-knob {
    display: block;
}

.always-on-top-setting:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 5px;
    border-radius: 4px;
}
</style>
