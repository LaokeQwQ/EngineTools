package i18n

import (
	"os"
	"strings"
)

type Lang string

const (
	ZH Lang = "zh"
	JA Lang = "ja"
	KO Lang = "ko"
	EN Lang = "en"
)

type Messages struct {
	AppTitle                 string `json:"appTitle"`
	InstallPathLabel         string `json:"installPathLabel"`
	InstallPathNotFound      string `json:"installPathNotFound"`
	EngineVersionLabel       string `json:"engineVersionLabel"`
	WindowsVersionLabel      string `json:"windowsVersionLabel"`
	UTF8StatusLabel          string `json:"utf8StatusLabel"`
	UTF8Enabled              string `json:"utf8Enabled"`
	UTF8Disabled             string `json:"utf8Disabled"`
	ManifestStatusLabel      string `json:"manifestStatusLabel"`
	ManifestExists           string `json:"manifestExists"`
	ManifestNotExists        string `json:"manifestNotExists"`
	FixButton                string `json:"fixButton"`
	RestoreButton            string `json:"restoreButton"`
	OpenRegionSettings       string `json:"openRegionSettings"`
	UTF8AlreadyEnabled       string `json:"utf8AlreadyEnabled"`
	UTF8AlreadyEnabledTip    string `json:"utf8AlreadyEnabledTip"`
	ProcessRunningTitle      string `json:"processRunningTitle"`
	ProcessRunningMessage    string `json:"processRunningMessage"`
	KillingProcesses         string `json:"killingProcesses"`
	ProcessKilled            string `json:"processKilled"`
	NoProcessRunning         string `json:"noProcessRunning"`
	WritingManifest          string `json:"writingManifest"`
	ManifestWritten          string `json:"manifestWritten"`
	ManifestWriteError       string `json:"manifestWriteError"`
	ExeNotFound              string `json:"exeNotFound"`
	WritingRegistry          string `json:"writingRegistry"`
	RegistryWritten          string `json:"registryWritten"`
	RegistryWriteError       string `json:"registryWriteError"`
	DeletingManifests        string `json:"deletingManifests"`
	ManifestsDeleted         string `json:"manifestsDeleted"`
	DeletingRegistry         string `json:"deletingRegistry"`
	RegistryDeleted          string `json:"registryDeleted"`
	RefreshingSystem         string `json:"refreshingSystem"`
	SystemRefreshed          string `json:"systemRefreshed"`
	FixComplete              string `json:"fixComplete"`
	FixCompleteTip           string `json:"fixCompleteTip"`
	RestoreComplete          string `json:"restoreComplete"`
	RestoreCompleteTip       string `json:"restoreCompleteTip"`
	FixFailed                string `json:"fixFailed"`
	LogPrefix                string `json:"logPrefix"`
	Checking                 string `json:"checking"`
	StatusChecking           string `json:"statusChecking"`
	ProgressDetecting        string `json:"progressDetecting"`
	ProgressFixing           string `json:"progressFixing"`
	ProgressRestoring        string `json:"progressRestoring"`
	ProgressDone             string `json:"progressDone"`
	Language                 string `json:"language"`
	ACPCodePage              string `json:"acpCodePage"`
	NotInstalled             string `json:"notInstalled"`
	Version                  string `json:"version"`
	MarqueeFree              string `json:"marqueeFree"`
	MarqueeStar              string `json:"marqueeStar"`
	AdminStatusLabel         string `json:"adminStatusLabel"`
	AdminYes                 string `json:"adminYes"`
	AdminNo                  string `json:"adminNo"`
	StemsStatusLabel         string `json:"stemsStatusLabel"`
	StemsDetected            string `json:"stemsDetected"`
	StemsNotFound            string `json:"stemsNotFound"`
	RestoreConfirmTitle      string `json:"restoreConfirmTitle"`
	RestoreConfirmMessage    string `json:"restoreConfirmMessage"`
	BackupReminderTitle      string `json:"backupReminderTitle"`
	BackupReminderMessage    string `json:"backupReminderMessage"`
	TabStatus                string `json:"tabStatus"`
	TabDatabase              string `json:"tabDatabase"`
	TabTools                 string `json:"tabTools"`
	TabPlaylist              string `json:"tabPlaylist"`
	DBLibraryPathLabel       string `json:"dbLibraryPathLabel"`
	DBLibraryNotFound        string `json:"dbLibraryNotFound"`
	DBBackupButton           string `json:"dbBackupButton"`
	DBBackupNoteLabel        string `json:"dbBackupNoteLabel"`
	DBBackupNotePlaceholder  string `json:"dbBackupNotePlaceholder"`
	DBBackingUp              string `json:"dbBackingUp"`
	DBBackupComplete         string `json:"dbBackupComplete"`
	DBBackupError            string `json:"dbBackupError"`
	DBSelectDriveLabel       string `json:"dbSelectDriveLabel"`
	DBSelectDrivePlaceholder string `json:"dbSelectDrivePlaceholder"`
	DBSelectDriveConfirm     string `json:"dbSelectDriveConfirm"`
	DBDriveNotFound          string `json:"dbDriveNotFound"`
	DBRestoreButton          string `json:"dbRestoreButton"`
	DBRestoreSelectDate      string `json:"dbRestoreSelectDate"`
	DBRestoreConfirmTitle    string `json:"dbRestoreConfirmTitle"`
	DBRestoreConfirmMessage  string `json:"dbRestoreConfirmMessage"`
	DBRestoring              string `json:"dbRestoring"`
	DBRestoreComplete        string `json:"dbRestoreComplete"`
	DBOptimizeButton         string `json:"dbOptimizeButton"`
	DBOptimizing             string `json:"dbOptimizing"`
	DBOptimizeComplete       string `json:"dbOptimizeComplete"`
	DBRepairButton           string `json:"dbRepairButton"`
	DBRepairing              string `json:"dbRepairing"`
	DBRepairComplete         string `json:"dbRepairComplete"`
	DBRepairStart            string `json:"dbRepairStart"`
	DBRepairDone             string `json:"dbRepairDone"`
	DBNoteLabel              string `json:"dbNoteLabel"`
	DBNoneFound              string `json:"dbNoneFound"`
	DBNoBackups              string `json:"dbNoBackups"`
	MSICleanupButton         string `json:"msiCleanupButton"`
	MSICleanupTitle          string `json:"msiCleanupTitle"`
	MSICleanupDescription    string `json:"msiCleanupDescription"`
	MSIScanning              string `json:"msiScanning"`
	MSIFoundOrphans          string `json:"msiFoundOrphans"`
	MSINoOrphans             string `json:"msiNoOrphans"`
	MSICleaning              string `json:"msiCleaning"`
	MSICleanComplete         string `json:"msiCleanComplete"`
	MSICleanError            string `json:"msiCleanError"`
	MSIConfirmTitle          string `json:"msiConfirmTitle"`
	MSIConfirmMessage        string `json:"msiConfirmMessage"`
	ID3EditorTitle           string `json:"id3EditorTitle"`
	ID3SelectFile            string `json:"id3SelectFile"`
	ID3PickFileButton        string `json:"id3PickFileButton"`
	ID3SaveButton            string `json:"id3SaveButton"`
	ID3ClearAllButton        string `json:"id3ClearAllButton"`
	USBUnlockTitle           string `json:"usbUnlockTitle"`
	USBUnlockDescription     string `json:"usbUnlockDescription"`
	USBUnlockButton          string `json:"usbUnlockButton"`
	USBScanButton            string `json:"usbScanButton"`
	USBNoDevice              string `json:"usbNoDevice"`
	MIDI2Title               string `json:"midi2Title"`
	MIDI2Description         string `json:"midi2Description"`
	MIDI2Enabled             string `json:"midi2Enabled"`
	MIDI2Disabled            string `json:"midi2Disabled"`
	MIDI2Unavailable         string `json:"midi2Unavailable"`
	MIDI2DisableButton       string `json:"midi2DisableButton"`
	MIDI2EnableButton        string `json:"midi2EnableButton"`
	MIDI2Disabling           string `json:"midi2Disabling"`
	MIDI2Enabling            string `json:"midi2Enabling"`
	StemsEngineLabel         string `json:"stemsEngineLabel"`
	LogAnalysisTitle         string `json:"logAnalysisTitle"`
	LogAnalysisDescription   string `json:"logAnalysisDescription"`
	LogAnalyzeButton         string `json:"logAnalyzeButton"`
	LogAnalyzing             string `json:"logAnalyzing"`
	LogOpenDir               string `json:"logOpenDir"`
	LogTotalFiles            string `json:"logTotalFiles"`
	LogTotalLines            string `json:"logTotalLines"`
	LogLatestFile            string `json:"logLatestFile"`
	LogInfoCount             string `json:"logInfoCount"`
	LogWarningCount          string `json:"logWarningCount"`
	LogErrorCount            string `json:"logErrorCount"`
	LogTopWarnings           string `json:"logTopWarnings"`
	LogTopErrors             string `json:"logTopErrors"`
	LogNoFiles               string `json:"logNoFiles"`
	CacheCleanTitle          string `json:"cacheCleanTitle"`
	CacheCleanDescription    string `json:"cacheCleanDescription"`
	CacheCleanButton         string `json:"cacheCleanButton"`
	CacheCleaning            string `json:"cacheCleaning"`
	CacheCleanComplete       string `json:"cacheCleanComplete"`
	CacheLatestFile          string `json:"cacheLatestFile"`
	CacheSizeLabel           string `json:"cacheSizeLabel"`
	UpdateBadge              string `json:"updateBadge"`
	UpdateChecking           string `json:"updateChecking"`
	UpdateTooltip            string `json:"updateTooltip"`
	UpdateCheckButton        string `json:"updateCheckButton"`
	UpdateUpToDateToast      string `json:"updateUpToDateToast"`
	OperationSuccess         string `json:"operationSuccess"`
	OperationBusyError       string `json:"operationBusyError"`
	CancelButton             string `json:"cancelButton"`
	RefreshButton            string `json:"refreshButton"`
	LoadingLabel             string `json:"loadingLabel"`
	DriveTracksCount         string `json:"driveTracksCount"`
	// Library Stats
	LibraryStatsTitle  string `json:"libraryStatsTitle"`
	LibraryStatsButton string `json:"libraryStatsButton"`
	LibraryStatsBusy   string `json:"libraryStatsBusy"`
	// Missing Tracks
	MissingTracksTitle          string `json:"missingTracksTitle"`
	MissingTracksScan           string `json:"missingTracksScan"`
	MissingTracksScanning       string `json:"missingTracksScanning"`
	MissingTracksNone           string `json:"missingTracksNone"`
	MissingTracksRemove         string `json:"missingTracksRemove"`
	MissingTracksSelectAll      string `json:"missingTracksSelectAll"`
	MissingTracksDeselectAll    string `json:"missingTracksDeselectAll"`
	MissingRemoveConfirmTitle   string `json:"missingRemoveConfirmTitle"`
	MissingRemoveConfirmMessage string `json:"missingRemoveConfirmMessage"`
	MissingRemovedToast         string `json:"missingRemovedToast"`
	// Play History
	PlayHistoryTitle       string `json:"playHistoryTitle"`
	PlayHistoryLoad        string `json:"playHistoryLoad"`
	PlayHistoryLoading     string `json:"playHistoryLoading"`
	PlayHistoryMostPlayed  string `json:"playHistoryMostPlayed"`
	PlayHistoryRecent      string `json:"playHistoryRecent"`
	PlayHistoryNeverPlayed string `json:"playHistoryNeverPlayed"`
	// BPM/Key Sync
	BPMKeySyncTitle        string `json:"bpmKeySyncTitle"`
	BPMKeySyncLoad         string `json:"bpmKeySyncLoad"`
	BPMKeySyncReady        string `json:"bpmKeySyncReady"`
	BPMKeySyncWrite        string `json:"bpmKeySyncWrite"`
	BPMKeySyncWriting      string `json:"bpmKeySyncWriting"`
	SyncPreviewButton      string `json:"syncPreviewButton"`
	SyncConfirmTitle       string `json:"syncConfirmTitle"`
	SyncConfirmMessage     string `json:"syncConfirmMessage"`
	SyncCompletedToast     string `json:"syncCompletedToast"`
	SyncPartialFailedToast string `json:"syncPartialFailedToast"`
	SyncNoTracksToast      string `json:"syncNoTracksToast"`
	// Cover Compression
	CoverCompressTitle              string `json:"coverCompressTitle"`
	CoverCompressButton             string `json:"coverCompressButton"`
	CoverCompressCompressing        string `json:"coverCompressCompressing"`
	CoverCompressAllLibrary         string `json:"coverCompressAllLibrary"`
	CoverCompressTip                string `json:"coverCompressTip"`
	CoverCompressConfirmTitle       string `json:"coverCompressConfirmTitle"`
	CoverCompressConfirmMessage     string `json:"coverCompressConfirmMessage"`
	CoverCompressCompletedToast     string `json:"coverCompressCompletedToast"`
	CoverCompressAllSmallToast      string `json:"coverCompressAllSmallToast"`
	CoverCompressPartialFailedToast string `json:"coverCompressPartialFailedToast"`
	CoverCompressFailedToast        string `json:"coverCompressFailedToast"`
	CoverCompressedLabel            string `json:"coverCompressedLabel"`
	// Stats card labels
	TotalTracksLabel   string `json:"totalTracksLabel"`
	TotalDurationLabel string `json:"totalDurationLabel"`
	LibrarySizeLabel   string `json:"librarySizeLabel"`
	AnalyzedLabel      string `json:"analyzedLabel"`
	MissingTracksDesc  string `json:"missingTracksDesc"`
	BPMKeySyncDesc     string `json:"bpmKeySyncDesc"`
	// Generic result labels
	FailedLabel  string `json:"failedLabel"`
	SavedLabel   string `json:"savedLabel"`
	SkippedLabel string `json:"skippedLabel"`
	AndMoreLabel string `json:"andMoreLabel"`
	TracksUnit   string `json:"tracksUnit"`
	// Settings tab
	TabSettings                      string `json:"tabSettings"`
	SettingsLanguageLabel            string `json:"settingsLanguageLabel"`
	SettingsAlwaysOnTop              string `json:"settingsAlwaysOnTop"`
	SettingsExperimentalLabel        string `json:"settingsExperimentalLabel"`
	SettingsExperimentalEnabled      string `json:"settingsExperimentalEnabled"`
	SettingsExperimentalDisabled     string `json:"settingsExperimentalDisabled"`
	SettingsExperimentalDesc         string `json:"settingsExperimentalDesc"`
	SettingsExperimentalConfirmTitle string `json:"settingsExperimentalConfirmTitle"`
	SettingsExperimentalConfirmMsg   string `json:"settingsExperimentalConfirmMsg"`
	SettingsExperimentalConfirmBtn   string `json:"settingsExperimentalConfirmBtn"`
	SettingsAboutTitle               string `json:"settingsAboutTitle"`
	SettingsAboutDesc                string `json:"settingsAboutDesc"`
	SettingsContributors             string `json:"settingsContributors"`
	// ID3 editor
	ID3DropZoneHint           string `json:"id3DropZoneHint"`
	NoCoverLabel              string `json:"noCoverLabel"`
	ChangeCoverLabel          string `json:"changeCoverLabel"`
	RemoveCoverLabel          string `json:"removeCoverLabel"`
	ID3TitlePlaceholder       string `json:"id3TitlePlaceholder"`
	ID3ArtistPlaceholder      string `json:"id3ArtistPlaceholder"`
	ID3AlbumPlaceholder       string `json:"id3AlbumPlaceholder"`
	ID3YearPlaceholder        string `json:"id3YearPlaceholder"`
	ID3GenrePlaceholder       string `json:"id3GenrePlaceholder"`
	ID3SaveSuccessToast       string `json:"id3SaveSuccessToast"`
	ID3CoverSetToast          string `json:"id3CoverSetToast"`
	ID3CoverClearedToast      string `json:"id3CoverClearedToast"`
	ID3AllClearedToast        string `json:"id3AllClearedToast"`
	ID3UnsupportedDropToast   string `json:"id3UnsupportedDropToast"`
	ID3ClearAllConfirmTitle   string `json:"id3ClearAllConfirmTitle"`
	ID3ClearAllConfirmMessage string `json:"id3ClearAllConfirmMessage"`
	// USB Unlock & MIDI 2.0 toasts/confirmations
	USBUnlockConfirmTitle   string `json:"usbUnlockConfirmTitle"`
	USBUnlockConfirmMessage string `json:"usbUnlockConfirmMessage"`
	USBUnlockSuccessToast   string `json:"usbUnlockSuccessToast"`
	USBNoBlockersToast      string `json:"usbNoBlockersToast"`
	MIDI2DisabledToast      string `json:"midi2DisabledToast"`
	MIDI2EnabledToast       string `json:"midi2EnabledToast"`
	MIDI2NotAvailableButton string `json:"midi2NotAvailableButton"`
	// Anti-Piracy
	AntiPiracyTitle                     string `json:"antiPiracyTitle"`
	AntiPiracyDescription               string `json:"antiPiracyDescription"`
	AntiPiracyScopePlaylist             string `json:"antiPiracyScopePlaylist"`
	AntiPiracyScopeFolder               string `json:"antiPiracyScopeFolder"`
	AntiPiracyScopeFile                 string `json:"antiPiracyScopeFile"`
	AntiPiracyPickFileButton            string `json:"antiPiracyPickFileButton"`
	AntiPiracyPickFolderButton          string `json:"antiPiracyPickFolderButton"`
	AntiPiracySelectPlaylistPlaceholder string `json:"antiPiracySelectPlaylistPlaceholder"`
	AntiPiracyV1Button                  string `json:"antiPiracyV1Button"`
	AntiPiracyV2Button                  string `json:"antiPiracyV2Button"`
	AntiPiracyRestoreButton             string `json:"antiPiracyRestoreButton"`
	AntiPiracyV1ConfirmTitle            string `json:"antiPiracyV1ConfirmTitle"`
	AntiPiracyV1ConfirmMessage          string `json:"antiPiracyV1ConfirmMessage"`
	AntiPiracyV2ConfirmTitle            string `json:"antiPiracyV2ConfirmTitle"`
	AntiPiracyV2ConfirmMessage          string `json:"antiPiracyV2ConfirmMessage"`
	AntiPiracyRestoreConfirmTitle       string `json:"antiPiracyRestoreConfirmTitle"`
	AntiPiracyRestoreConfirmMessage     string `json:"antiPiracyRestoreConfirmMessage"`
	AntiPiracyV1DoneToast               string `json:"antiPiracyV1DoneToast"`
	AntiPiracyV2DoneToast               string `json:"antiPiracyV2DoneToast"`
	AntiPiracyRestoreDoneToast          string `json:"antiPiracyRestoreDoneToast"`
	AntiPiracyBackupExistsBadge         string `json:"antiPiracyBackupExistsBadge"`
	AntiPiracyNoBackupBadge             string `json:"antiPiracyNoBackupBadge"`
	AntiPiracyNeedTwoTracksToast        string `json:"antiPiracyNeedTwoTracksToast"`
	AntiPiracyBackupExistsError         string `json:"antiPiracyBackupExistsError"`
}

var translations = map[Lang]Messages{
	ZH: {
		AppTitle:                            "Engine Tools",
		InstallPathLabel:                    "安装路径",
		InstallPathNotFound:                 "未找到 Engine DJ 安装路径",
		EngineVersionLabel:                  "Engine DJ 版本",
		WindowsVersionLabel:                 "Windows 版本",
		UTF8StatusLabel:                     "系统 UTF-8 支持",
		UTF8Enabled:                         "已开启",
		UTF8Disabled:                        "未开启",
		ManifestStatusLabel:                 "外部 Manifest",
		ManifestExists:                      "已配置",
		ManifestNotExists:                   "未配置",
		FixButton:                           "修复 Unicode 特殊字符读取问题（中日韩/希腊文/拉丁扩展等）",
		RestoreButton:                       "还原修复",
		OpenRegionSettings:                  "前往区域设置",
		UTF8AlreadyEnabled:                  "系统已开启 UTF-8 支持",
		UTF8AlreadyEnabledTip:               "检测到系统已开启 UTF-8 支持，建议先前往 控制面板 → 区域 → 管理 → 更改系统区域设置，关闭「使用 Unicode UTF-8 提供全球语言支持」，然后使用本工具按应用级别开启。",
		ProcessRunningTitle:                 "检测到正在运行的程序",
		ProcessRunningMessage:               "以下程序正在运行，需要关闭后才能继续：\n\n%s\n\n是否关闭这些程序？",
		KillingProcesses:                    "正在结束进程...",
		ProcessKilled:                       "已终止进程",
		NoProcessRunning:                    "未检测到运行中的程序",
		WritingManifest:                     "正在写入 manifest 文件...",
		ManifestWritten:                     "Manifest 文件写入成功",
		ManifestWriteError:                  "Manifest 文件写入失败",
		ExeNotFound:                         "未找到 Engine DJ.exe",
		WritingRegistry:                     "正在写入注册表...",
		RegistryWritten:                     "注册表写入成功",
		RegistryWriteError:                  "注册表写入失败",
		DeletingManifests:                   "正在删除 manifest 文件...",
		ManifestsDeleted:                    "Manifest 文件已删除",
		DeletingRegistry:                    "正在删除注册表项...",
		RegistryDeleted:                     "注册表项已删除",
		RefreshingSystem:                    "正在刷新系统设置...",
		SystemRefreshed:                     "系统设置已刷新",
		FixComplete:                         "修复完成",
		FixCompleteTip:                      "修复已完成！如果仍遇到字符显示问题，请重启电脑后重试。",
		RestoreComplete:                     "还原完成",
		RestoreCompleteTip:                  "修复已还原！如需重新修复，请再次点击修复按钮。",
		FixFailed:                           "修复失败",
		LogPrefix:                           "[%s] %s",
		Checking:                            "正在检测",
		StatusChecking:                      "正在检测系统状态...",
		ProgressDetecting:                   "检测中...",
		ProgressFixing:                      "修复中...",
		ProgressRestoring:                   "还原中...",
		ProgressDone:                        "完成",
		Language:                            "语言",
		ACPCodePage:                         "ACP 代码页",
		NotInstalled:                        "未安装",
		Version:                             "版本",
		MarqueeFree:                         "该程序免费分发，若您为收费获取请及时申诉",
		MarqueeStar:                         "若您喜欢，请给项目点个 Star",
		AdminStatusLabel:                    "管理员权限",
		AdminYes:                            "已获取",
		AdminNo:                             "未获取",
		StemsStatusLabel:                    "STEM 分离引擎",
		StemsDetected:                       "已检测到",
		StemsNotFound:                       "未检测到",
		RestoreConfirmTitle:                 "确认还原",
		RestoreConfirmMessage:               "确定要还原修复吗？所有修改将被撤销。",
		BackupReminderTitle:                 "备份提醒",
		BackupReminderMessage:               "建议在操作前备份数据库，是否继续？",
		TabStatus:                           "状态",
		TabDatabase:                         "数据库",
		TabTools:                            "工具",
		DBLibraryPathLabel:                  "数据库路径",
		DBLibraryNotFound:                   "未找到 Engine Library",
		DBBackupButton:                      "备份数据库",
		DBBackupNoteLabel:                   "备份备注",
		DBBackupNotePlaceholder:             "可选：输入备注信息",
		DBBackingUp:                         "正在备份...",
		DBBackupComplete:                    "备份完成",
		DBBackupError:                       "备份失败",
		DBRestoreButton:                     "还原数据库",
		DBRestoreSelectDate:                 "选择要还原的日期",
		DBSelectDriveLabel:                  "选择盘符",
		DBSelectDrivePlaceholder:            "选择驱动器",
		DBSelectDriveConfirm:                "确定",
		DBRestoreConfirmTitle:               "确认还原数据库",
		DBRestoreConfirmMessage:             "确定要还原到选定日期的备份吗？当前数据将被替换。",
		DBRestoring:                         "正在还原...",
		DBRestoreComplete:                   "数据库还原完成",
		DBOptimizeButton:                    "优化数据库",
		DBOptimizing:                        "正在优化...",
		DBOptimizeComplete:                  "优化完成",
		DBRepairButton:                      "修复数据库",
		DBRepairing:                         "正在修复...",
		DBRepairComplete:                    "修复完成",
		DBRepairStart:                       "正在检查和修复数据库...",
		DBRepairDone:                        "数据库修复完成",
		DBNoteLabel:                         "备注",
		DBNoneFound:                         "未找到",
		DBNoBackups:                         "暂无备份",
		MSICleanupButton:                    "MSI 残留清理",
		MSICleanupTitle:                     "MSI 残留清理",
		MSICleanupDescription:               "用于 Engine DJ 安装/卸载/更新时遇到残留文件导致的问题",
		MSIScanning:                         "正在扫描...",
		MSIFoundOrphans:                     "发现 %d 个残留",
		MSINoOrphans:                        "未发现 MSI 残留",
		MSICleaning:                         "正在清理...",
		MSICleanComplete:                    "清理完成",
		MSICleanError:                       "清理失败",
		MSIConfirmTitle:                     "确认清理",
		MSIConfirmMessage:                   "确定要清理选中的 MSI 残留吗？此操作不可恢复。",
		ID3EditorTitle:                      "ID3 标签编辑器",
		ID3SelectFile:                       "选择音频文件",
		ID3PickFileButton:                   "选择文件",
		ID3SaveButton:                       "保存",
		ID3ClearAllButton:                   "清除全部",
		USBUnlockTitle:                      "U盘解锁",
		USBUnlockDescription:                "扫描并结束占用带有 Engine Library 的 U 盘的非 Engine DJ 进程，便于安全弹出或恢复读写",
		USBUnlockButton:                     "解锁",
		USBScanButton:                       "扫描占用进程",
		USBNoDevice:                         "未检测到带有 Engine Library 的 U盘",
		MIDI2Title:                          "MIDI 2.0 控制",
		MIDI2Description:                    "禁用 Windows 11 的 MIDI 2.0 功能，同时保留 MIDI 1.0 服务",
		MIDI2Enabled:                        "MIDI 2.0 当前已启用",
		MIDI2Disabled:                       "MIDI 2.0 当前已禁用",
		MIDI2Unavailable:                    "此系统未找到 MIDI 2.0 服务",
		MIDI2DisableButton:                  "禁用 MIDI 2.0",
		MIDI2EnableButton:                   "启用 MIDI 2.0",
		MIDI2Disabling:                      "正在禁用...",
		MIDI2Enabling:                       "正在启用...",
		StemsEngineLabel:                    "STEM 分离引擎",
		LogAnalysisTitle:                    "日志分析",
		LogAnalyzeButton:                    "分析日志",
		LogAnalyzing:                        "正在分析...",
		LogOpenDir:                          "打开日志目录",
		LogTotalFiles:                       "日志文件数",
		LogTotalLines:                       "总行数",
		LogInfoCount:                        "信息",
		LogWarningCount:                     "警告",
		LogErrorCount:                       "错误",
		LogTopWarnings:                      "高频警告",
		LogTopErrors:                        "高频错误",
		LogNoFiles:                          "未找到日志文件",
		CacheCleanTitle:                     "缓存清理",
		CacheCleanDescription:               "清除 Engine DJ 界面缓存，修复更新后的显示异常",
		CacheCleanButton:                    "清除缓存",
		CacheCleaning:                       "正在清除...",
		CacheCleanComplete:                  "缓存已清除",
		UpdateBadge:                         "有更新",
		UpdateChecking:                      "检查中...",
		UpdateTooltip:                       "有新版本可用",
		OperationSuccess:                    "操作完成",
		LibraryStatsTitle:                   "曲库统计",
		LibraryStatsButton:                  "查看统计",
		LibraryStatsBusy:                    "分析中...",
		MissingTracksTitle:                  "缺失曲目",
		MissingTracksScan:                   "扫描缺失文件",
		MissingTracksScanning:               "扫描中...",
		MissingTracksNone:                   "所有文件均可访问 ✓",
		MissingTracksRemove:                 "从数据库删除",
		MissingTracksSelectAll:              "全选",
		MissingTracksDeselectAll:            "取消全选",
		PlayHistoryTitle:                    "播放历史",
		PlayHistoryLoad:                     "加载统计",
		PlayHistoryLoading:                  "加载中...",
		PlayHistoryMostPlayed:               "最多播放",
		PlayHistoryRecent:                   "最近播放",
		PlayHistoryNeverPlayed:              "从未播放",
		BPMKeySyncTitle:                     "BPM/调号写回",
		BPMKeySyncLoad:                      "加载可写回曲目",
		BPMKeySyncReady:                     "首曲目待写回",
		BPMKeySyncWrite:                     "写回标签",
		BPMKeySyncWriting:                   "写入中...",
		CoverCompressTitle:                  "封面压缩",
		CoverCompressButton:                 "压缩封面至 1 MB 以内",
		CoverCompressCompressing:            "压缩中...",
		CoverCompressAllLibrary:             "全部曲库",
		CoverCompressTip:                    "将所有歌曲的 ID3 封面压缩至 1 MB 以内，可有效改善 Engine OS 设备（SC6000、Prime 4 等）读取 U 盘时的加载性能，超大封面（常见于 FLAC 文件）是 USB 卡顿的主要原因之一。",
		TotalTracksLabel:                    "曲目总数",
		TotalDurationLabel:                  "总时长",
		LibrarySizeLabel:                    "占用空间",
		AnalyzedLabel:                       "已分析",
		MissingTracksDesc:                   "扫描文件路径已失效的曲目",
		BPMKeySyncDesc:                      "将 Engine DJ 分析出的 BPM 和调号写回音频文件标签（TBPM / TKEY）",
		FailedLabel:                         "失败",
		SavedLabel:                          "节省",
		SkippedLabel:                        "已跳过",
		AndMoreLabel:                        "及其他",
		TracksUnit:                          "首",
		TabSettings:                         "设置",
		SettingsLanguageLabel:               "显示语言",
		SettingsAlwaysOnTop:                 "始终置顶",
		SettingsExperimentalLabel:           "开启实验性功能",
		SettingsExperimentalDesc:            "解锁隐藏的开发者功能，请谨慎使用。",
		SettingsExperimentalConfirmTitle:    "开启实验性功能",
		SettingsExperimentalConfirmMsg:      "实验性功能包含对音频文件的批量修改操作，操作不当可能导致标签数据损坏。\n\n请确认您已备份所有重要音乐文件，并了解相关风险。\n\n启用记录将以追加方式写入本地审计文件。",
		SettingsExperimentalConfirmBtn:      "我已了解风险，确认开启",
		SettingsAboutTitle:                  "关于",
		SettingsAboutDesc:                   "非官方个人工具 · 与 inMusic / Engine DJ 品牌无关",
		SettingsContributors:                "贡献者",
		ID3DropZoneHint:                     "将音频文件拖入此处，或点击选择",
		NoCoverLabel:                        "无封面",
		ChangeCoverLabel:                    "更换",
		RemoveCoverLabel:                    "删除",
		ID3TitlePlaceholder:                 "标题",
		ID3ArtistPlaceholder:                "艺术家",
		ID3AlbumPlaceholder:                 "专辑",
		ID3YearPlaceholder:                  "年份",
		ID3GenrePlaceholder:                 "流派",
		TabPlaylist:                         "播放列表",
		DBDriveNotFound:                     "未在所选驱动器中找到 Engine Library",
		LogAnalysisDescription:              "分析 Engine DJ 日志文件中的错误与警告信息",
		LogLatestFile:                       "最新日志文件",
		CacheLatestFile:                     "最新日志文件",
		CacheSizeLabel:                      "缓存大小",
		UpdateCheckButton:                   "检查更新",
		UpdateUpToDateToast:                 "当前已是最新版本",
		OperationBusyError:                  "当前有同类操作正在进行，请等待完成后重试",
		CancelButton:                        "取消",
		RefreshButton:                       "刷新",
		LoadingLabel:                        "加载中...",
		DriveTracksCount:                    "%d 首曲目",
		MissingRemoveConfirmTitle:           "确认删除缺失记录",
		MissingRemoveConfirmMessage:         "确定要从数据库删除 %d 条缺失曲目记录吗？此操作不可撤销。",
		MissingRemovedToast:                 "已从数据库删除 %d 条缺失记录",
		SyncPreviewButton:                   "预览待写回曲目",
		SyncConfirmTitle:                    "确认写回 BPM/调号",
		SyncConfirmMessage:                  "将向 %d 个音频文件写回 BPM 和调号标签。确认继续？",
		SyncCompletedToast:                  "写回完成：%d 首成功",
		SyncPartialFailedToast:              "%d 个文件写入失败",
		SyncNoTracksToast:                   "未找到可写回的已分析曲目",
		CoverCompressConfirmTitle:           "确认压缩封面",
		CoverCompressConfirmMessage:         "将压缩 %s 中所有大于 1 MB 的封面至 1 MB 以内。此操作会修改音频文件的标签。\n\n确认继续？",
		CoverCompressCompletedToast:         "压缩完成：%d 首，节省 %s",
		CoverCompressAllSmallToast:          "所有封面已在 1 MB 以内，无需压缩",
		CoverCompressPartialFailedToast:     "已压缩 %d 首，但有 %d 首失败",
		CoverCompressFailedToast:            "封面压缩失败：%d 首出错",
		CoverCompressedLabel:                "已压缩",
		SettingsExperimentalEnabled:         "已开启",
		SettingsExperimentalDisabled:        "已关闭",
		ID3SaveSuccessToast:                 "标签已保存",
		ID3CoverSetToast:                    "封面已更新",
		ID3CoverClearedToast:                "封面已删除",
		ID3AllClearedToast:                  "已清除全部标签",
		ID3UnsupportedDropToast:             "不支持该文件格式，请拖入受支持的音频文件（MP3 / FLAC / WAV / AIFF / M4A / OGG）",
		ID3ClearAllConfirmTitle:             "确认清除全部标签",
		ID3ClearAllConfirmMessage:           "确定要清除此文件的所有元数据标签和内嵌封面吗？此操作不可撤销。",
		USBUnlockConfirmTitle:               "确认解锁 U 盘",
		USBUnlockConfirmMessage:             "确定要强制结束占用 %s 驱动器的非 Engine DJ 进程吗？这些程序中未保存的数据可能会丢失。",
		USBUnlockSuccessToast:               "已结束 %d 个占用进程",
		USBNoBlockersToast:                  "未发现占用进程",
		MIDI2DisabledToast:                  "MIDI 2.0 已禁用，重启电脑后完全生效",
		MIDI2EnabledToast:                   "MIDI 2.0 已重新启用，重启电脑后完全生效",
		MIDI2NotAvailableButton:             "不可用",
		AntiPiracyTitle:                     "防偷歌模式",
		AntiPiracyDescription:               "对所选范围内的音频文件批量清除或打乱基础标签（保留封面、BPM 与调号），操作前自动备份",
		AntiPiracyScopePlaylist:             "播放列表",
		AntiPiracyScopeFolder:               "文件夹",
		AntiPiracyScopeFile:                 "单个文件",
		AntiPiracyPickFileButton:            "选择单个音频文件",
		AntiPiracyPickFolderButton:          "选择音乐目录",
		AntiPiracySelectPlaylistPlaceholder: "选择播放列表",
		AntiPiracyV1Button:                  "v1 清除标签",
		AntiPiracyV2Button:                  "v2 打乱标签",
		AntiPiracyRestoreButton:             "恢复备份",
		AntiPiracyV1ConfirmTitle:            "确认执行 v1 清除标签",
		AntiPiracyV1ConfirmMessage:          "将备份并清除所选范围内所有音频文件的基础识别标签（标题、艺术家、专辑、年份、流派），封面与 BPM/调号将被保留。确认执行？",
		AntiPiracyV2ConfirmTitle:            "确认执行 v2 打乱标签",
		AntiPiracyV2ConfirmMessage:          "将备份并错位打乱所选范围内音频文件的基础识别标签（至少需要 2 首曲目），封面与 BPM/调号将被保留。确认执行？",
		AntiPiracyRestoreConfirmTitle:       "确认恢复备份",
		AntiPiracyRestoreConfirmMessage:     "确定要从备份还原所选范围的原始标签吗？",
		AntiPiracyV1DoneToast:               "v1 执行完成：已清除 %d 个文件的基础标签",
		AntiPiracyV2DoneToast:               "v2 执行完成：已打乱 %d 个文件的基础标签",
		AntiPiracyRestoreDoneToast:          "恢复完成：已还原 %d 个文件的原始标签",
		AntiPiracyBackupExistsBadge:         "已有备份",
		AntiPiracyNoBackupBadge:             "暂无备份",
		AntiPiracyNeedTwoTracksToast:        "v2 打乱标签至少需要 2 首受支持的音频文件",
		AntiPiracyBackupExistsError:         "该目标已有未还原的备份，请先执行「恢复备份」后再重新操作",
	},
	JA: {
		AppTitle:                            "Engine Tools",
		InstallPathLabel:                    "インストールパス",
		InstallPathNotFound:                 "Engine DJ のインストールパスが見つかりません",
		EngineVersionLabel:                  "Engine DJ バージョン",
		WindowsVersionLabel:                 "Windows バージョン",
		UTF8StatusLabel:                     "システム UTF-8 サポート",
		UTF8Enabled:                         "有効",
		UTF8Disabled:                        "無効",
		ManifestStatusLabel:                 "外部 Manifest",
		ManifestExists:                      "設定済み",
		ManifestNotExists:                   "未設定",
		FixButton:                           "中日韓・ギリシャ文字・ラテン拡張など Unicode 特殊文字の文字化けを修正",
		RestoreButton:                       "修正を元に戻す",
		OpenRegionSettings:                  "地域設定を開く",
		UTF8AlreadyEnabled:                  "システムの UTF-8 サポートは既に有効です",
		UTF8AlreadyEnabledTip:               "システムの UTF-8 サポートが既に有効になっています。先に コントロールパネル → 地域 → 管理 → システムロケールの変更 で「Unicode UTF-8 で世界的な言語サポートを提供する」を無効にしてから、このツールでアプリケーションレベルで有効にしてください。",
		ProcessRunningTitle:                 "実行中のプログラムが検出されました",
		ProcessRunningMessage:               "以下のプログラムが実行中です。続行するには閉じる必要があります：\n\n%s\n\nこれらのプログラムを閉じますか？",
		KillingProcesses:                    "プロセスを終了中...",
		ProcessKilled:                       "プロセスを終了しました",
		NoProcessRunning:                    "実行中のプログラムはありません",
		WritingManifest:                     "Manifest ファイルを書き込み中...",
		ManifestWritten:                     "Manifest ファイルの書き込みに成功しました",
		ManifestWriteError:                  "Manifest ファイルの書き込みに失敗しました",
		ExeNotFound:                         "Engine DJ.exe が見つかりません",
		WritingRegistry:                     "レジストリを書き込み中...",
		RegistryWritten:                     "レジストリの書き込みに成功しました",
		RegistryWriteError:                  "レジストリの書き込みに失敗しました",
		DeletingManifests:                   "Manifest ファイルを削除中...",
		ManifestsDeleted:                    "Manifest ファイルを削除しました",
		DeletingRegistry:                    "レジストリエントリを削除中...",
		RegistryDeleted:                     "レジストリエントリを削除しました",
		RefreshingSystem:                    "システム設定を更新中...",
		SystemRefreshed:                     "システム設定を更新しました",
		FixComplete:                         "修正完了",
		FixCompleteTip:                      "修正が完了しました！文字の表示問題が続く場合は、コンピュータを再起動してください。",
		RestoreComplete:                     "復元完了",
		RestoreCompleteTip:                  "修正を元に戻しました。再度修正するには修正ボタンをクリックしてください。",
		FixFailed:                           "修正に失敗しました",
		LogPrefix:                           "[%s] %s",
		Checking:                            "確認中",
		StatusChecking:                      "システム状態を確認中...",
		ProgressDetecting:                   "確認中...",
		ProgressFixing:                      "修正中...",
		ProgressRestoring:                   "復元中...",
		ProgressDone:                        "完了",
		Language:                            "言語",
		ACPCodePage:                         "ACP コードページ",
		NotInstalled:                        "未インストール",
		Version:                             "バージョン",
		MarqueeFree:                         "このツールは無料で配布されています。有料で入手された場合は返金をご申請ください",
		MarqueeStar:                         "気に入ったら、プロジェクトに Star をお願いします",
		AdminStatusLabel:                    "管理者権限",
		AdminYes:                            "取得済み",
		AdminNo:                             "未取得",
		StemsStatusLabel:                    "STEM 分離エンジン",
		StemsDetected:                       "検出されました",
		StemsNotFound:                       "検出されません",
		RestoreConfirmTitle:                 "復元の確認",
		RestoreConfirmMessage:               "修正を元に戻しますか？すべての変更が取り消されます。",
		BackupReminderTitle:                 "バックアップの注意",
		BackupReminderMessage:               "操作前にデータベースのバックアップを推奨します。続行しますか？",
		TabStatus:                           "ステータス",
		TabDatabase:                         "データベース",
		TabTools:                            "ツール",
		DBLibraryPathLabel:                  "データベースパス",
		DBLibraryNotFound:                   "Engine Library が見つかりません",
		DBBackupButton:                      "バックアップ",
		DBBackupNoteLabel:                   "メモ",
		DBBackupNotePlaceholder:             "任意：メモを入力",
		DBBackingUp:                         "バックアップ中...",
		DBBackupComplete:                    "バックアップ完了",
		DBBackupError:                       "バックアップ失敗",
		DBRestoreButton:                     "復元",
		DBRestoreSelectDate:                 "復元する日付を選択",
		DBSelectDriveLabel:                  "ドライブを選択",
		DBSelectDrivePlaceholder:            "ドライブを選んでください",
		DBSelectDriveConfirm:                "確認",
		DBRestoreConfirmTitle:               "データベース復元の確認",
		DBRestoreConfirmMessage:             "選択した日付のバックアップに復元しますか？現在のデータは上書きされます。",
		DBRestoring:                         "復元中...",
		DBRestoreComplete:                   "データベース復元完了",
		DBOptimizeButton:                    "最適化",
		DBOptimizing:                        "最適化中...",
		DBOptimizeComplete:                  "最適化完了",
		DBRepairButton:                      "修復",
		DBRepairing:                         "修復中...",
		DBRepairComplete:                    "修復完了",
		DBRepairStart:                       "データベースを修復しています...",
		DBRepairDone:                        "データベース修復完了",
		DBNoteLabel:                         "メモ",
		DBNoneFound:                         "見つかりません",
		DBNoBackups:                         "バックアップなし",
		MSICleanupButton:                    "MSI クリーンアップ",
		MSICleanupTitle:                     "MSI クリーンアップ",
		MSICleanupDescription:               "システム内の不要な MSI インストール残留をスキャンして削除します",
		MSIScanning:                         "スキャン中...",
		MSIFoundOrphans:                     "%d 件の残留を発見",
		MSINoOrphans:                        "MSI 残留は見つかりません",
		MSICleaning:                         "クリーンアップ中...",
		MSICleanComplete:                    "クリーンアップ完了",
		MSICleanError:                       "クリーンアップ失敗",
		MSIConfirmTitle:                     "クリーンアップの確認",
		MSIConfirmMessage:                   "選択した MSI 残留を削除しますか？この操作は元に戻せません。",
		ID3EditorTitle:                      "ID3 タグエディタ",
		ID3SelectFile:                       "オーディオファイルを選択",
		ID3PickFileButton:                   "ファイルを選択",
		ID3SaveButton:                       "保存",
		ID3ClearAllButton:                   "すべてクリア",
		USBUnlockTitle:                      "USB ロック解除",
		USBUnlockDescription:                "Engine Library を含む USB ドライブをロックしている Engine DJ 以外のプロセスを検出し、安全に終了します",
		USBUnlockButton:                     "ロック解除",
		USBScanButton:                       "ブロックプロセスをスキャン",
		USBNoDevice:                         "Engine Library を含む USB デバイスが検出されません",
		MIDI2Title:                          "MIDI 2.0 制御",
		MIDI2Description:                    "Windows 11 の MIDI 2.0 機能を無効にし、MIDI 1.0 サービスを保持",
		MIDI2Enabled:                        "MIDI 2.0 は現在有効です",
		MIDI2Disabled:                       "MIDI 2.0 は現在無効です",
		MIDI2Unavailable:                    "このシステムに MIDI 2.0 サービスが見つかりません",
		MIDI2DisableButton:                  "MIDI 2.0 を無効にする",
		MIDI2EnableButton:                   "MIDI 2.0 を有効にする",
		MIDI2Disabling:                      "無効化中...",
		MIDI2Enabling:                       "有効化中...",
		StemsEngineLabel:                    "STEM 分離エンジン",
		LogAnalysisTitle:                    "ログ分析",
		LogAnalyzeButton:                    "ログを分析",
		LogAnalyzing:                        "分析中...",
		LogOpenDir:                          "ログフォルダを開く",
		LogTotalFiles:                       "ログファイル数",
		LogTotalLines:                       "総行数",
		LogInfoCount:                        "情報",
		LogWarningCount:                     "警告",
		LogErrorCount:                       "エラー",
		LogTopWarnings:                      "頻出警告",
		LogTopErrors:                        "頻出エラー",
		LogNoFiles:                          "ログファイルが見つかりません",
		CacheCleanTitle:                     "キャッシュクリア",
		CacheCleanDescription:               "Engine DJ の UI キャッシュを削除して表示の問題を修正",
		CacheCleanButton:                    "キャッシュを削除",
		CacheCleaning:                       "削除中...",
		CacheCleanComplete:                  "キャッシュを削除しました",
		UpdateBadge:                         "更新あり",
		UpdateChecking:                      "確認中...",
		UpdateTooltip:                       "新しいバージョンが利用可能です",
		OperationSuccess:                    "操作完了",
		LibraryStatsTitle:                   "ライブラリ統計",
		LibraryStatsButton:                  "統計を表示",
		LibraryStatsBusy:                    "分析中...",
		MissingTracksTitle:                  "見つからないトラック",
		MissingTracksScan:                   "ファイルをスキャン",
		MissingTracksScanning:               "スキャン中...",
		MissingTracksNone:                   "すべてのファイルにアクセス可能 ✓",
		MissingTracksRemove:                 "データベースから削除",
		MissingTracksSelectAll:              "すべて選択",
		MissingTracksDeselectAll:            "選択解除",
		PlayHistoryTitle:                    "再生履歴",
		PlayHistoryLoad:                     "統計を読み込む",
		PlayHistoryLoading:                  "読み込み中...",
		PlayHistoryMostPlayed:               "再生回数順",
		PlayHistoryRecent:                   "最近再生",
		PlayHistoryNeverPlayed:              "未再生",
		BPMKeySyncTitle:                     "BPM/キー タグ書き戻し",
		BPMKeySyncLoad:                      "書き戻し対象を読み込む",
		BPMKeySyncReady:                     "曲を書き戻し待ち",
		BPMKeySyncWrite:                     "タグを書き戻す",
		BPMKeySyncWriting:                   "書き込み中...",
		CoverCompressTitle:                  "カバーアート圧縮",
		CoverCompressButton:                 "カバーを 1 MB 以下に圧縮",
		CoverCompressCompressing:            "圧縮中...",
		CoverCompressAllLibrary:             "ライブラリ全体",
		CoverCompressTip:                    "すべてのトラックのID3カバーを1MB以下に圧縮することで、Engine OSデバイス（SC6000、Prime 4等）がUSBライブラリを読み込む際のパフォーマンスを大幅に改善できます。",
		TotalTracksLabel:                    "トラック総数",
		TotalDurationLabel:                  "合計時間",
		LibrarySizeLabel:                    "使用容量",
		AnalyzedLabel:                       "分析済み",
		MissingTracksDesc:                   "ファイルが見つからないトラックをスキャン",
		BPMKeySyncDesc:                      "Engine DJの分析済みBPMとキーをファイルのID3タグに書き戻す（TBPM / TKEY）",
		FailedLabel:                         "失敗",
		SavedLabel:                          "節約",
		SkippedLabel:                        "スキップ",
		AndMoreLabel:                        "他",
		TracksUnit:                          "曲",
		TabSettings:                         "設定",
		SettingsLanguageLabel:               "表示言語",
		SettingsAlwaysOnTop:                 "常に最前面に表示",
		SettingsExperimentalLabel:           "実験的機能を有効にする",
		SettingsExperimentalDesc:            "隠された開発者向け機能を解放します。慎重に扱ってください。",
		SettingsExperimentalConfirmTitle:    "実験的機能の有効化",
		SettingsExperimentalConfirmMsg:      "実験的機能には音楽ファイルへの一括変更操作が含まれます。誤った使用はタグデータの破損を引き起こす可能性があります。\n\n重要な音楽ファイルをバックアップしていることを確認してください。\n\n有効化の記録はローカル監査ファイルに追記されます。",
		SettingsExperimentalConfirmBtn:      "リスクを理解した上で有効にする",
		SettingsAboutTitle:                  "このアプリについて",
		SettingsAboutDesc:                   "非公式の個人ツール・inMusic / Engine DJ ブランドとは無関係",
		SettingsContributors:                "コントリビューター",
		ID3DropZoneHint:                     "音声ファイルをドロップ、またはクリックして選択",
		NoCoverLabel:                        "カバーなし",
		ChangeCoverLabel:                    "変更",
		RemoveCoverLabel:                    "削除",
		ID3TitlePlaceholder:                 "タイトル",
		ID3ArtistPlaceholder:                "アーティスト",
		ID3AlbumPlaceholder:                 "アルバム",
		ID3YearPlaceholder:                  "年",
		ID3GenrePlaceholder:                 "ジャンル",
		TabPlaylist:                         "プレイリスト",
		DBDriveNotFound:                     "選択したドライブに Engine Library が見つかりません",
		LogAnalysisDescription:              "Engine DJ のログファイルを分析し、エラーや警告を確認します",
		LogLatestFile:                       "最新のログファイル",
		CacheLatestFile:                     "最新のログファイル",
		CacheSizeLabel:                      "キャッシュサイズ",
		UpdateCheckButton:                   "アップデートを確認",
		UpdateUpToDateToast:                 "最新バージョンを使用しています",
		OperationBusyError:                  "同じカテゴリの操作が実行中です。完了してから再試行してください",
		CancelButton:                        "キャンセル",
		RefreshButton:                       "更新",
		LoadingLabel:                        "読み込み中...",
		DriveTracksCount:                    "%d 曲",
		MissingRemoveConfirmTitle:           "見つからないトラック削除の確認",
		MissingRemoveConfirmMessage:         "データベースから %d 件の見つからないトラックを削除しますか？この操作は元に戻せません。",
		MissingRemovedToast:                 "データベースから %d 件のレコードを削除しました",
		SyncPreviewButton:                   "対象トラックをプレビュー",
		SyncConfirmTitle:                    "BPM/キー書き戻しの確認",
		SyncConfirmMessage:                  "%d 個のオーディオファイルに BPM とキーのタグを書き戻します。続行しますか？",
		SyncCompletedToast:                  "書き戻し完了：%d 曲成功",
		SyncPartialFailedToast:              "%d 個のファイルへの書き込みに失敗しました",
		SyncNoTracksToast:                   "書き戻し可能な分析済みトラックが見つかりません",
		CoverCompressConfirmTitle:           "カバー圧縮の確認",
		CoverCompressConfirmMessage:         "%s 内の 1 MB を超えるカバーアートをすべて 1 MB 以下に圧縮します。オーディオファイルのタグが変更されます。\n\n続行しますか？",
		CoverCompressCompletedToast:         "圧縮完了：%d 曲、%s 節約",
		CoverCompressAllSmallToast:          "すべてのカバーはすでに 1 MB 以下です",
		CoverCompressPartialFailedToast:     "%d 曲を圧縮しましたが、%d 曲が失敗しました",
		CoverCompressFailedToast:            "カバー圧縮に失敗しました：%d 曲エラー",
		CoverCompressedLabel:                "圧縮済み",
		SettingsExperimentalEnabled:         "有効",
		SettingsExperimentalDisabled:        "無効",
		ID3SaveSuccessToast:                 "タグを保存しました",
		ID3CoverSetToast:                    "カバーを更新しました",
		ID3CoverClearedToast:                "カバーを削除しました",
		ID3AllClearedToast:                  "すべてのタグをクリアしました",
		ID3UnsupportedDropToast:             "未対応のファイル形式です。対応する音声ファイル（MP3 / FLAC / WAV / AIFF / M4A / OGG）をドロップしてください",
		ID3ClearAllConfirmTitle:             "すべてのタグをクリア",
		ID3ClearAllConfirmMessage:           "このファイルのすべてのメタデータタグと埋め込みカバーを削除しますか？この操作は元に戻せません。",
		USBUnlockConfirmTitle:               "USB ロック解除の確認",
		USBUnlockConfirmMessage:             "ドライブ %s をロックしている Engine DJ 以外のプロセスを強制終了しますか？未保存のデータが失われる可能性があります。",
		USBUnlockSuccessToast:               "%d 件のブロックプロセスを終了しました",
		USBNoBlockersToast:                  "ブロックプロセスは見つかりませんでした",
		MIDI2DisabledToast:                  "MIDI 2.0 を無効にしました（再起動後に完全に反映されます）",
		MIDI2EnabledToast:                   "MIDI 2.0 を再度有効にしました（再起動後に完全に反映されます）",
		MIDI2NotAvailableButton:             "利用不可",
		AntiPiracyTitle:                     "盗用防止モード",
		AntiPiracyDescription:               "選択範囲の音声ファイルの基本タグを一括クリアまたはシャッフルします（カバー・BPM・キーは保持、実行前に自動バックアップ）",
		AntiPiracyScopePlaylist:             "プレイリスト",
		AntiPiracyScopeFolder:               "フォルダ",
		AntiPiracyScopeFile:                 "単一ファイル",
		AntiPiracyPickFileButton:            "音声ファイルを選択",
		AntiPiracyPickFolderButton:          "音楽フォルダを選択",
		AntiPiracySelectPlaylistPlaceholder: "プレイリストを選択",
		AntiPiracyV1Button:                  "v1 タグをクリア",
		AntiPiracyV2Button:                  "v2 タグをシャッフル",
		AntiPiracyRestoreButton:             "バックアップから復元",
		AntiPiracyV1ConfirmTitle:            "v1 タグクリアの確認",
		AntiPiracyV1ConfirmMessage:          "選択範囲の音声ファイルの基本タグ（タイトル・アーティスト・アルバム・年・ジャンル）をバックアップ後にクリアします（カバーと BPM/キーは保持）。続行しますか？",
		AntiPiracyV2ConfirmTitle:            "v2 タグシャッフルの確認",
		AntiPiracyV2ConfirmMessage:          "選択範囲の音声ファイルの基本タグをバックアップ後にシャッフルします（2 曲以上必要、カバーと BPM/キーは保持）。続行しますか？",
		AntiPiracyRestoreConfirmTitle:       "バックアップ復元の確認",
		AntiPiracyRestoreConfirmMessage:     "バックアップから選択範囲の元のタグを復元しますか？",
		AntiPiracyV1DoneToast:               "v1 完了：%d 個のファイルのタグをクリアしました",
		AntiPiracyV2DoneToast:               "v2 完了：%d 個のファイルのタグをシャッフルしました",
		AntiPiracyRestoreDoneToast:          "復元完了：%d 個のファイルのタグを復元しました",
		AntiPiracyBackupExistsBadge:         "バックアップあり",
		AntiPiracyNoBackupBadge:             "バックアップなし",
		AntiPiracyNeedTwoTracksToast:        "v2 シャッフルには対応する音声ファイルが 2 曲以上必要です",
		AntiPiracyBackupExistsError:         "この対象には未復元のバックアップが存在します。先に復元を実行してください",
	},
	KO: {
		AppTitle:                            "Engine Tools",
		InstallPathLabel:                    "설치 경로",
		InstallPathNotFound:                 "Engine DJ 설치 경로를 찾을 수 없습니다",
		EngineVersionLabel:                  "Engine DJ 버전",
		WindowsVersionLabel:                 "Windows 버전",
		UTF8StatusLabel:                     "시스템 UTF-8 지원",
		UTF8Enabled:                         "활성화됨",
		UTF8Disabled:                        "비활성화됨",
		ManifestStatusLabel:                 "외부 Manifest",
		ManifestExists:                      "구성됨",
		ManifestNotExists:                   "미구성",
		FixButton:                           "중일한·그리스 문자·라틴 확장 등 Unicode 특수 문자 인코딩 문제 수정",
		RestoreButton:                       "수정 되돌리기",
		OpenRegionSettings:                  "지역 설정 열기",
		UTF8AlreadyEnabled:                  "시스템 UTF-8 지원이 이미 활성화되어 있습니다",
		UTF8AlreadyEnabledTip:               "시스템 UTF-8 지원이 이미 활성화되어 있습니다. 먼저 제어판 → 지역 → 관리 → 시스템 로캘 변경에서 '유니코드 UTF-8으로 전 세계 언어 지원 제공'을 비활성화한 다음 이 도구로 애플리케이션 수준에서 활성화하세요.",
		ProcessRunningTitle:                 "실행 중인 프로그램이 감지되었습니다",
		ProcessRunningMessage:               "다음 프로그램이 실행 중입니다. 계속하려면 종료해야 합니다:\n\n%s\n\n이 프로그램들을 종료하시겠습니까?",
		KillingProcesses:                    "프로세스 종료 중...",
		ProcessKilled:                       "프로세스가 종료되었습니다",
		NoProcessRunning:                    "실행 중인 프로그램이 없습니다",
		WritingManifest:                     "Manifest 파일 쓰는 중...",
		ManifestWritten:                     "Manifest 파일 쓰기 성공",
		ManifestWriteError:                  "Manifest 파일 쓰기 실패",
		ExeNotFound:                         "Engine DJ.exe를 찾을 수 없습니다",
		WritingRegistry:                     "레지스트리 쓰는 중...",
		RegistryWritten:                     "레지스트리 쓰기 성공",
		RegistryWriteError:                  "레지스트리 쓰기 실패",
		DeletingManifests:                   "Manifest 파일 삭제 중...",
		ManifestsDeleted:                    "Manifest 파일이 삭제되었습니다",
		DeletingRegistry:                    "레지스트리 항목 삭제 중...",
		RegistryDeleted:                     "레지스트리 항목이 삭제되었습니다",
		RefreshingSystem:                    "시스템 설정 새로고침 중...",
		SystemRefreshed:                     "시스템 설정이 새로고침되었습니다",
		FixComplete:                         "수정 완료",
		FixCompleteTip:                      "수정이 완료되었습니다! 문자 표시 문제가 계속되면 컴퓨터를 재시작하세요.",
		RestoreComplete:                     "복원 완료",
		RestoreCompleteTip:                  "수정이 되돌려졌습니다. 다시 수정하려면 수정 버튼을 클릭하세요.",
		FixFailed:                           "수정 실패",
		LogPrefix:                           "[%s] %s",
		Checking:                            "확인 중",
		StatusChecking:                      "시스템 상태 확인 중...",
		ProgressDetecting:                   "확인 중...",
		ProgressFixing:                      "수정 중...",
		ProgressRestoring:                   "복원 중...",
		ProgressDone:                        "완료",
		Language:                            "언어",
		ACPCodePage:                         "ACP 코드 페이지",
		NotInstalled:                        "설치되지 않음",
		Version:                             "버전",
		MarqueeFree:                         "이 프로그램은 무료로 배포됩니다. 유료로 얻으셨다면 환불을 신청하세요",
		MarqueeStar:                         "마음에 드시면 프로젝트에 Star를 부탁드립니다",
		AdminStatusLabel:                    "관리자 권한",
		AdminYes:                            "활성",
		AdminNo:                             "미활성",
		StemsStatusLabel:                    "STEM 분리 엔진",
		StemsDetected:                       "감지됨",
		StemsNotFound:                       "감지되지 않음",
		RestoreConfirmTitle:                 "복원 확인",
		RestoreConfirmMessage:               "수정 사항을 되돌리시겠습니까? 모든 변경 사항이 취소됩니다.",
		BackupReminderTitle:                 "백업 알림",
		BackupReminderMessage:               "작업 전에 데이터베이스 백업을 권장합니다. 계속하시겠습니까?",
		TabStatus:                           "상태",
		TabDatabase:                         "데이터베이스",
		TabTools:                            "도구",
		DBLibraryPathLabel:                  "데이터베이스 경로",
		DBLibraryNotFound:                   "Engine Library를 찾을 수 없습니다",
		DBBackupButton:                      "백업",
		DBBackupNoteLabel:                   "메모",
		DBBackupNotePlaceholder:             "선택: 메모 입력",
		DBBackingUp:                         "백업 중...",
		DBBackupComplete:                    "백업 완료",
		DBBackupError:                       "백업 실패",
		DBRestoreButton:                     "복원",
		DBRestoreSelectDate:                 "복원할 날짜 선택",
		DBSelectDriveLabel:                  "드라이브 선택",
		DBSelectDrivePlaceholder:            "데이터베이스를 검색할 드라이브 선택",
		DBSelectDriveConfirm:                "확인",
		DBRestoreConfirmTitle:               "데이터베이스 복원 확인",
		DBRestoreConfirmMessage:             "선택한 날짜의 백업으로 복원하시겠습니까? 현재 데이터가 대체됩니다.",
		DBRestoring:                         "복원 중...",
		DBRestoreComplete:                   "데이터베이스 복원 완료",
		DBOptimizeButton:                    "최적화",
		DBOptimizing:                        "최적화 중...",
		DBOptimizeComplete:                  "최적화 완료",
		DBRepairButton:                      "복구",
		DBRepairing:                         "복구 중...",
		DBRepairComplete:                    "복구 완료",
		DBRepairStart:                       "데이터베이스 수리 중...",
		DBRepairDone:                        "데이터베이스 수리 완료",
		DBNoteLabel:                         "메모",
		DBNoneFound:                         "찾을 수 없음",
		DBNoBackups:                         "백업 없음",
		MSICleanupButton:                    "MSI 정리",
		MSICleanupTitle:                     "MSI 정리",
		MSICleanupDescription:               "시스템에서 불필요한 MSI 설치 잔여물을 검사하여 삭제합니다",
		MSIScanning:                         "검사 중...",
		MSIFoundOrphans:                     "%d개의 잔여물 발견",
		MSINoOrphans:                        "MSI 잔여물이 발견되지 않음",
		MSICleaning:                         "정리 중...",
		MSICleanComplete:                    "정리 완료",
		MSICleanError:                       "정리 실패",
		MSIConfirmTitle:                     "정리 확인",
		MSIConfirmMessage:                   "선택한 MSI 잔여물을 삭제하시겠습니까? 이 작업은 되돌릴 수 없습니다.",
		ID3EditorTitle:                      "ID3 태그 편집기",
		ID3SelectFile:                       "오디오 파일 선택",
		ID3PickFileButton:                   "파일 선택",
		ID3SaveButton:                       "저장",
		ID3ClearAllButton:                   "모두 지우기",
		USBUnlockTitle:                      "USB 잠금 해제",
		USBUnlockDescription:                "Engine Library가 포함된 USB 드라이브를 점유 중인 비-Engine DJ 프로세스를 검색하여 안전하게 종료합니다",
		USBUnlockButton:                     "잠금 해제",
		USBScanButton:                       "차단 프로세스 스캔",
		USBNoDevice:                         "Engine Library가 포함된 USB 장치가 감지되지 않음",
		MIDI2Title:                          "MIDI 2.0 제어",
		MIDI2Description:                    "Windows 11의 MIDI 2.0 기능을 비활성화하고 MIDI 1.0 서비스를 유지",
		MIDI2Enabled:                        "MIDI 2.0이 현재 활성화되어 있습니다",
		MIDI2Disabled:                       "MIDI 2.0이 현재 비활성화되어 있습니다",
		MIDI2Unavailable:                    "이 시스템에서 MIDI 2.0 서비스를 찾을 수 없습니다",
		MIDI2DisableButton:                  "MIDI 2.0 비활성화",
		MIDI2EnableButton:                   "MIDI 2.0 활성화",
		MIDI2Disabling:                      "비활성화 중...",
		MIDI2Enabling:                       "활성화 중...",
		StemsEngineLabel:                    "STEM 분리 엔진",
		LogAnalysisTitle:                    "로그 분석",
		LogAnalyzeButton:                    "로그 분석",
		LogAnalyzing:                        "분석 중...",
		LogOpenDir:                          "로그 폴더 열기",
		LogTotalFiles:                       "로그 파일 수",
		LogTotalLines:                       "총 줄 수",
		LogInfoCount:                        "정보",
		LogWarningCount:                     "경고",
		LogErrorCount:                       "오류",
		LogTopWarnings:                      "빈번한 경고",
		LogTopErrors:                        "빈번한 오류",
		LogNoFiles:                          "로그 파일을 찾을 수 없습니다",
		CacheCleanTitle:                     "캐시 정리",
		CacheCleanDescription:               "Engine DJ UI 캐시를 삭제하여 화면 표시 문제를 해결",
		CacheCleanButton:                    "캐시 삭제",
		CacheCleaning:                       "삭제 중...",
		CacheCleanComplete:                  "캐시가 삭제되었습니다",
		UpdateBadge:                         "업데이트",
		UpdateChecking:                      "확인 중...",
		UpdateTooltip:                       "새 버전을 사용할 수 있습니다",
		OperationSuccess:                    "작업 완료",
		LibraryStatsTitle:                   "라이브러리 통계",
		LibraryStatsButton:                  "통계 보기",
		LibraryStatsBusy:                    "분석 중...",
		MissingTracksTitle:                  "누락된 트랙",
		MissingTracksScan:                   "누락 파일 스캔",
		MissingTracksScanning:               "스캔 중...",
		MissingTracksNone:                   "모든 파일 접근 가능 ✓",
		MissingTracksRemove:                 "데이터베이스에서 삭제",
		MissingTracksSelectAll:              "모두 선택",
		MissingTracksDeselectAll:            "선택 해제",
		PlayHistoryTitle:                    "재생 기록",
		PlayHistoryLoad:                     "통계 불러오기",
		PlayHistoryLoading:                  "불러오는 중...",
		PlayHistoryMostPlayed:               "많이 재생됨",
		PlayHistoryRecent:                   "최근 재생",
		PlayHistoryNeverPlayed:              "재생 안 됨",
		BPMKeySyncTitle:                     "BPM/키 태그 동기화",
		BPMKeySyncLoad:                      "동기화 가능 트랙 불러오기",
		BPMKeySyncReady:                     "개 트랙 준비됨",
		BPMKeySyncWrite:                     "태그 쓰기",
		BPMKeySyncWriting:                   "쓰는 중...",
		CoverCompressTitle:                  "커버 이미지 압축",
		CoverCompressButton:                 "커버를 1 MB 이하로 압축",
		CoverCompressCompressing:            "압축 중...",
		CoverCompressAllLibrary:             "전체 라이브러리",
		CoverCompressTip:                    "모든 트랙의 ID3 커버를 1MB 이하로 압축하면 Engine OS 기기(SC6000, Prime 4 등)가 USB 라이브러리를 읽을 때 성능이 크게 향상됩니다.",
		TotalTracksLabel:                    "트랙 수",
		TotalDurationLabel:                  "총 재생 시간",
		LibrarySizeLabel:                    "사용 용량",
		AnalyzedLabel:                       "분석 완료",
		MissingTracksDesc:                   "파일 경로가 유효하지 않은 트랙 스캔",
		BPMKeySyncDesc:                      "Engine DJ 분석 BPM 및 키를 오디오 파일 태그에 쓰기（TBPM / TKEY）",
		FailedLabel:                         "실패",
		SavedLabel:                          "절약",
		SkippedLabel:                        "건너뜀",
		AndMoreLabel:                        "외",
		TracksUnit:                          "곡",
		TabSettings:                         "설정",
		SettingsLanguageLabel:               "표시 언어",
		SettingsAlwaysOnTop:                 "항상 위에 표시",
		SettingsExperimentalLabel:           "실험적 기능 활성화",
		SettingsExperimentalDesc:            "숨겨진 개발자 기능을 활성화합니다. 신중하게 사용하세요.",
		SettingsExperimentalConfirmTitle:    "실험적 기능 활성화",
		SettingsExperimentalConfirmMsg:      "실험적 기능에는 음악 파일의 일괄 수정 작업이 포함됩니다. 잘못 사용하면 태그 데이터가 손상될 수 있습니다.\n\n중요한 음악 파일을 백업했는지 확인하세요.\n\n활성화 기록은 로컬 감사 파일에 추가됩니다.",
		SettingsExperimentalConfirmBtn:      "위험을 이해하고 활성화",
		SettingsAboutTitle:                  "앱 정보",
		SettingsAboutDesc:                   "비공식 개인 도구 · inMusic / Engine DJ 브랜드와 무관",
		SettingsContributors:                "기여자",
		ID3DropZoneHint:                     "오디오 파일을 드롭하거나 클릭하여 선택",
		NoCoverLabel:                        "커버 없음",
		ChangeCoverLabel:                    "변경",
		RemoveCoverLabel:                    "삭제",
		ID3TitlePlaceholder:                 "제목",
		ID3ArtistPlaceholder:                "아티스트",
		ID3AlbumPlaceholder:                 "앨범",
		ID3YearPlaceholder:                  "연도",
		ID3GenrePlaceholder:                 "장르",
		TabPlaylist:                         "재생목록",
		DBDriveNotFound:                     "선택한 드라이브에서 Engine Library를 찾을 수 없습니다",
		LogAnalysisDescription:              "Engine DJ 로그 파일의 오류와 경고를 분석합니다",
		LogLatestFile:                       "최신 로그 파일",
		CacheLatestFile:                     "최신 로그 파일",
		CacheSizeLabel:                      "캐시 크기",
		UpdateCheckButton:                   "업데이트 확인",
		UpdateUpToDateToast:                 "최신 버전을 사용 중입니다",
		OperationBusyError:                  "동일한 유형의 작업이 이미 진행 중입니다. 완료된 후 다시 시도하세요",
		CancelButton:                        "취소",
		RefreshButton:                       "새로고침",
		LoadingLabel:                        "불러오는 중...",
		DriveTracksCount:                    "%d곡",
		MissingRemoveConfirmTitle:           "누락된 트랙 삭제 확인",
		MissingRemoveConfirmMessage:         "데이터베이스에서 누락된 트랙 %d개를 삭제하시겠습니까? 이 작업은 되돌릴 수 없습니다.",
		MissingRemovedToast:                 "데이터베이스에서 %d개 레코드를 삭제했습니다",
		SyncPreviewButton:                   "동기화 대상 미리보기",
		SyncConfirmTitle:                    "BPM/키 태그 쓰기 확인",
		SyncConfirmMessage:                  "%d개의 오디오 파일에 BPM 및 키 태그를 기록합니다. 계속하시겠습니까?",
		SyncCompletedToast:                  "태그 쓰기 완료: %d곡 성공",
		SyncPartialFailedToast:              "%d개 파일 쓰기 실패",
		SyncNoTracksToast:                   "동기화할 수 있는 분석 완료 트랙이 없습니다",
		CoverCompressConfirmTitle:           "커버 압축 확인",
		CoverCompressConfirmMessage:         "%s의 1 MB를 초과하는 모든 커버 이미지를 1 MB 이하로 압축합니다. 오디오 파일의 태그가 수정됩니다.\n\n계속하시겠습니까?",
		CoverCompressCompletedToast:         "압축 완료: %d곡, %s 절약",
		CoverCompressAllSmallToast:          "모든 커버가 이미 1 MB 이하입니다",
		CoverCompressPartialFailedToast:     "%d곡 압축 완료, %d곡 실패",
		CoverCompressFailedToast:            "커버 압축 실패: %d곡 오류",
		CoverCompressedLabel:                "압축됨",
		SettingsExperimentalEnabled:         "활성화됨",
		SettingsExperimentalDisabled:        "비활성화됨",
		ID3SaveSuccessToast:                 "태그가 저장되었습니다",
		ID3CoverSetToast:                    "커버가 업데이트되었습니다",
		ID3CoverClearedToast:                "커버가 삭제되었습니다",
		ID3AllClearedToast:                  "모든 태그를 지웠습니다",
		ID3UnsupportedDropToast:             "지원하지 않는 파일 형식입니다. 지원되는 오디오 파일(MP3 / FLAC / WAV / AIFF / M4A / OGG)을 드롭하세요",
		ID3ClearAllConfirmTitle:             "모든 태그 지우기 확인",
		ID3ClearAllConfirmMessage:           "이 파일의 모든 메타데이터 태그와 포함된 커버를 삭제하시겠습니까? 이 작업은 되돌릴 수 없습니다.",
		USBUnlockConfirmTitle:               "USB 잠금 해제 확인",
		USBUnlockConfirmMessage:             "드라이브 %s를 점유 중인 비-Engine DJ 프로세스를 강제 종료하시겠습니까? 저장되지 않은 데이터가 손실될 수 있습니다.",
		USBUnlockSuccessToast:               "차단 프로세스 %d개를 종료했습니다",
		USBNoBlockersToast:                  "차단 중인 프로세스가 없습니다",
		MIDI2DisabledToast:                  "MIDI 2.0이 비활성화되었습니다 (재시작 후 완전히 적용됩니다)",
		MIDI2EnabledToast:                   "MIDI 2.0이 다시 활성화되었습니다 (재시작 후 완전히 적용됩니다)",
		MIDI2NotAvailableButton:             "사용 불가",
		AntiPiracyTitle:                     "트랙 보호 모드",
		AntiPiracyDescription:               "선택한 범위의 오디오 파일 기본 태그를 일괄 지우거나 섞습니다(커버·BPM·키 유지, 작업 전 자동 백업)",
		AntiPiracyScopePlaylist:             "재생목록",
		AntiPiracyScopeFolder:               "폴더",
		AntiPiracyScopeFile:                 "단일 파일",
		AntiPiracyPickFileButton:            "오디오 파일 선택",
		AntiPiracyPickFolderButton:          "음악 폴더 선택",
		AntiPiracySelectPlaylistPlaceholder: "재생목록 선택",
		AntiPiracyV1Button:                  "v1 태그 지우기",
		AntiPiracyV2Button:                  "v2 태그 섞기",
		AntiPiracyRestoreButton:             "백업 복원",
		AntiPiracyV1ConfirmTitle:            "v1 태그 지우기 확인",
		AntiPiracyV1ConfirmMessage:          "선택한 범위의 오디오 파일 기본 태그(제목, 아티스트, 앨범, 연도, 장르)를 백업 후 지웁니다(커버 및 BPM/키 유지). 계속하시겠습니까?",
		AntiPiracyV2ConfirmTitle:            "v2 태그 섞기 확인",
		AntiPiracyV2ConfirmMessage:          "선택한 범위의 오디오 파일 기본 태그를 백업 후 무작위로 섞습니다(최소 2곡 필요, 커버 및 BPM/키 유지). 계속하시겠습니까?",
		AntiPiracyRestoreConfirmTitle:       "백업 복원 확인",
		AntiPiracyRestoreConfirmMessage:     "백업에서 선택한 범위의 원본 태그를 복원하시겠습니까?",
		AntiPiracyV1DoneToast:               "v1 완료: %d개 파일의 태그를 지웠습니다",
		AntiPiracyV2DoneToast:               "v2 완료: %d개 파일의 태그를 섞었습니다",
		AntiPiracyRestoreDoneToast:          "복원 완료: %d개 파일의 원본 태그를 복원했습니다",
		AntiPiracyBackupExistsBadge:         "백업 있음",
		AntiPiracyNoBackupBadge:             "백업 없음",
		AntiPiracyNeedTwoTracksToast:        "v2 태그 섞기에는 지원되는 오디오 파일이 2곡 이상 필요합니다",
		AntiPiracyBackupExistsError:         "이 대상에 아직 복원되지 않은 백업이 있습니다. 먼저 백업을 복원하세요",
	},
	EN: {
		AppTitle:                            "Engine Tools",
		InstallPathLabel:                    "Install Path",
		InstallPathNotFound:                 "Engine DJ install path not found",
		EngineVersionLabel:                  "Engine DJ Version",
		WindowsVersionLabel:                 "Windows Version",
		UTF8StatusLabel:                     "System UTF-8 Support",
		UTF8Enabled:                         "Enabled",
		UTF8Disabled:                        "Disabled",
		ManifestStatusLabel:                 "External Manifest",
		ManifestExists:                      "Configured",
		ManifestNotExists:                   "Not Configured",
		FixButton:                           "Fix Unicode Character Encoding Issues (CJK / Greek / Latin Extended…)",
		RestoreButton:                       "Restore Fix",
		OpenRegionSettings:                  "Open Region Settings",
		UTF8AlreadyEnabled:                  "System UTF-8 support is already enabled",
		UTF8AlreadyEnabledTip:               "System UTF-8 support is already enabled. It is recommended to go to Control Panel → Region → Administrative → Change system locale and disable 'Beta: Use Unicode UTF-8 for worldwide language support', then use this tool to enable it at the application level.",
		ProcessRunningTitle:                 "Running Programs Detected",
		ProcessRunningMessage:               "The following programs are running and need to be closed to continue:\n\n%s\n\nClose these programs?",
		KillingProcesses:                    "Terminating processes...",
		ProcessKilled:                       "Processes terminated",
		NoProcessRunning:                    "No running programs detected",
		WritingManifest:                     "Writing manifest file...",
		ManifestWritten:                     "Manifest file written successfully",
		ManifestWriteError:                  "Failed to write manifest file",
		ExeNotFound:                         "Engine DJ.exe not found",
		WritingRegistry:                     "Writing registry...",
		RegistryWritten:                     "Registry written successfully",
		RegistryWriteError:                  "Failed to write registry",
		DeletingManifests:                   "Deleting manifest files...",
		ManifestsDeleted:                    "Manifest files deleted",
		DeletingRegistry:                    "Deleting registry entries...",
		RegistryDeleted:                     "Registry entries deleted",
		RefreshingSystem:                    "Refreshing system settings...",
		SystemRefreshed:                     "System settings refreshed",
		FixComplete:                         "Fix Complete",
		FixCompleteTip:                      "Fix completed! If you still experience character display issues, please restart your computer.",
		RestoreComplete:                     "Restore Complete",
		RestoreCompleteTip:                  "Fix has been restored! Click the fix button again to re-apply.",
		FixFailed:                           "Fix Failed",
		LogPrefix:                           "[%s] %s",
		Checking:                            "Checking",
		StatusChecking:                      "Checking system status...",
		ProgressDetecting:                   "Detecting...",
		ProgressFixing:                      "Fixing...",
		ProgressRestoring:                   "Restoring...",
		ProgressDone:                        "Done",
		Language:                            "Language",
		ACPCodePage:                         "ACP Code Page",
		NotInstalled:                        "Not Installed",
		Version:                             "Version",
		MarqueeFree:                         "This program is distributed free of charge. If you paid for it, please request a refund",
		MarqueeStar:                         "If you like this project, please give it a Star on GitHub",
		AdminStatusLabel:                    "Admin Privileges",
		AdminYes:                            "Granted",
		AdminNo:                             "Not Granted",
		StemsStatusLabel:                    "STEM Separation Engine",
		StemsDetected:                       "Detected",
		StemsNotFound:                       "Not Detected",
		RestoreConfirmTitle:                 "Confirm Restore",
		RestoreConfirmMessage:               "Are you sure you want to restore the fix? All changes will be reverted.",
		BackupReminderTitle:                 "Backup Reminder",
		BackupReminderMessage:               "It is recommended to backup your database before proceeding. Continue?",
		TabStatus:                           "Status",
		TabDatabase:                         "Database",
		TabTools:                            "Tools",
		DBLibraryPathLabel:                  "Database Path",
		DBLibraryNotFound:                   "Engine Library not found",
		DBBackupButton:                      "Backup",
		DBBackupNoteLabel:                   "Note",
		DBBackupNotePlaceholder:             "Optional: enter a note",
		DBBackingUp:                         "Backing up...",
		DBBackupComplete:                    "Backup Complete",
		DBBackupError:                       "Backup Failed",
		DBRestoreButton:                     "Restore",
		DBRestoreSelectDate:                 "Select date to restore",
		DBSelectDriveLabel:                  "Select Drive",
		DBSelectDrivePlaceholder:            "Choose a drive to scan for the database",
		DBSelectDriveConfirm:                "OK",
		DBRestoreConfirmTitle:               "Confirm Database Restore",
		DBRestoreConfirmMessage:             "Restore to the selected backup date? Current data will be overwritten.",
		DBRestoring:                         "Restoring...",
		DBRestoreComplete:                   "Database Restore Complete",
		DBOptimizeButton:                    "Optimize",
		DBOptimizing:                        "Optimizing...",
		DBOptimizeComplete:                  "Optimize Complete",
		DBRepairButton:                      "Repair",
		DBRepairing:                         "Repairing...",
		DBRepairComplete:                    "Repair Complete",
		DBRepairStart:                       "Repairing database...",
		DBRepairDone:                        "Database repair complete",
		DBNoteLabel:                         "Note",
		DBNoneFound:                         "Not Found",
		DBNoBackups:                         "No Backups",
		MSICleanupButton:                    "MSI Cleanup",
		MSICleanupTitle:                     "MSI Cleanup",
		MSICleanupDescription:               "Scan and remove orphaned MSI installation residuals",
		MSIScanning:                         "Scanning...",
		MSIFoundOrphans:                     "%d orphans found",
		MSINoOrphans:                        "No MSI orphans found",
		MSICleaning:                         "Cleaning...",
		MSICleanComplete:                    "Cleanup Complete",
		MSICleanError:                       "Cleanup Failed",
		MSIConfirmTitle:                     "Confirm Cleanup",
		MSIConfirmMessage:                   "Delete selected MSI residuals? This operation cannot be undone.",
		ID3EditorTitle:                      "ID3 Tag Editor",
		ID3SelectFile:                       "Select Audio File",
		ID3PickFileButton:                   "Select File",
		ID3SaveButton:                       "Save",
		ID3ClearAllButton:                   "Clear All",
		USBUnlockTitle:                      "USB Unlock",
		USBUnlockDescription:                "Scan and terminate non-Engine DJ processes locking a removable USB drive with Engine Library",
		USBUnlockButton:                     "Unlock",
		USBScanButton:                       "Scan blocking processes",
		USBNoDevice:                         "No USB with Engine Library detected",
		MIDI2Title:                          "MIDI 2.0 Control",
		MIDI2Description:                    "Disable Windows 11 MIDI 2.0 features while preserving MIDI 1.0 service",
		MIDI2Enabled:                        "MIDI 2.0 is currently enabled",
		MIDI2Disabled:                       "MIDI 2.0 is currently disabled",
		MIDI2Unavailable:                    "MIDI 2.0 services not found on this system",
		MIDI2DisableButton:                  "Disable MIDI 2.0",
		MIDI2EnableButton:                   "Enable MIDI 2.0",
		MIDI2Disabling:                      "Disabling...",
		MIDI2Enabling:                       "Enabling...",
		StemsEngineLabel:                    "STEM Separation Engine",
		LogAnalysisTitle:                    "Log Analysis",
		LogAnalyzeButton:                    "Analyze Logs",
		LogAnalyzing:                        "Analyzing...",
		LogOpenDir:                          "Open Logs Folder",
		LogTotalFiles:                       "Log Files",
		LogTotalLines:                       "Total Lines",
		LogInfoCount:                        "Info",
		LogWarningCount:                     "Warnings",
		LogErrorCount:                       "Errors",
		LogTopWarnings:                      "Top Warnings",
		LogTopErrors:                        "Top Errors",
		LogNoFiles:                          "No log files found",
		CacheCleanTitle:                     "Cache Cleanup",
		CacheCleanDescription:               "Clear Engine DJ UI cache to fix display glitches after updates",
		CacheCleanButton:                    "Clear Cache",
		CacheCleaning:                       "Clearing...",
		CacheCleanComplete:                  "Cache cleared",
		UpdateBadge:                         "Update",
		UpdateChecking:                      "Checking...",
		UpdateTooltip:                       "New version available",
		OperationSuccess:                    "Operation complete",
		LibraryStatsTitle:                   "Library Stats",
		LibraryStatsButton:                  "Show Stats",
		LibraryStatsBusy:                    "Analyzing...",
		MissingTracksTitle:                  "Missing Tracks",
		MissingTracksScan:                   "Scan Missing Files",
		MissingTracksScanning:               "Scanning...",
		MissingTracksNone:                   "All files accessible ✓",
		MissingTracksRemove:                 "Remove from Database",
		MissingTracksSelectAll:              "Select All",
		MissingTracksDeselectAll:            "Deselect All",
		PlayHistoryTitle:                    "Play History",
		PlayHistoryLoad:                     "Load Stats",
		PlayHistoryLoading:                  "Loading...",
		PlayHistoryMostPlayed:               "Most Played",
		PlayHistoryRecent:                   "Recently Played",
		PlayHistoryNeverPlayed:              "Never Played",
		BPMKeySyncTitle:                     "BPM / Key Write-back",
		BPMKeySyncLoad:                      "Load Tracks",
		BPMKeySyncReady:                     "tracks ready",
		BPMKeySyncWrite:                     "Write Tags",
		BPMKeySyncWriting:                   "Writing...",
		CoverCompressTitle:                  "Cover Compression",
		CoverCompressButton:                 "Compress Covers to ≤1 MB",
		CoverCompressCompressing:            "Compressing...",
		CoverCompressAllLibrary:             "Entire Library",
		CoverCompressTip:                    "Compressing all track ID3 covers to under 1 MB significantly improves Engine OS device (SC6000, Prime 4, etc.) USB library load performance. Oversized covers — common in FLAC files — are a leading cause of USB read lag.",
		TotalTracksLabel:                    "Total Tracks",
		TotalDurationLabel:                  "Total Duration",
		LibrarySizeLabel:                    "Library Size",
		AnalyzedLabel:                       "Analyzed",
		MissingTracksDesc:                   "Scan for tracks whose file path is no longer valid",
		BPMKeySyncDesc:                      "Write Engine DJ's analyzed BPM and key back to audio file tags (TBPM / TKEY)",
		FailedLabel:                         "failed",
		SavedLabel:                          "saved",
		SkippedLabel:                        "skipped",
		AndMoreLabel:                        "and",
		TracksUnit:                          "more",
		TabSettings:                         "Settings",
		SettingsLanguageLabel:               "Display Language",
		SettingsAlwaysOnTop:                 "Always on top",
		SettingsExperimentalLabel:           "Enable Experimental Features",
		SettingsExperimentalDesc:            "Unlock hidden developer features. Handle with care.",
		SettingsExperimentalConfirmTitle:    "Enable Experimental Features",
		SettingsExperimentalConfirmMsg:      "Experimental features may modify your audio files and library data.\n\nPlease ensure you have backed up your important files before proceeding.\n\nAn activation record will be appended to a local audit file.",
		SettingsExperimentalConfirmBtn:      "I understand the risks, enable",
		SettingsAboutTitle:                  "About",
		SettingsAboutDesc:                   "Unofficial personal tool · Not affiliated with inMusic / Engine DJ",
		SettingsContributors:                "Contributors",
		ID3DropZoneHint:                     "Drop audio file here, or click to select",
		NoCoverLabel:                        "No Cover",
		ChangeCoverLabel:                    "Change",
		RemoveCoverLabel:                    "Remove",
		ID3TitlePlaceholder:                 "Title",
		ID3ArtistPlaceholder:                "Artist",
		ID3AlbumPlaceholder:                 "Album",
		ID3YearPlaceholder:                  "Year",
		ID3GenrePlaceholder:                 "Genre",
		TabPlaylist:                         "Playlists",
		DBDriveNotFound:                     "Engine Library not found on the selected drive",
		LogAnalysisDescription:              "Analyze Engine DJ log files for errors and warnings",
		LogLatestFile:                       "Latest Log",
		CacheLatestFile:                     "Latest Log File",
		CacheSizeLabel:                      "Cache Size",
		UpdateCheckButton:                   "Check for Updates",
		UpdateUpToDateToast:                 "You are using the latest version",
		OperationBusyError:                  "Another operation of this type is already in progress. Please wait and try again",
		CancelButton:                        "Cancel",
		RefreshButton:                       "Refresh",
		LoadingLabel:                        "Loading...",
		DriveTracksCount:                    "%d tracks",
		MissingRemoveConfirmTitle:           "Confirm Missing Track Removal",
		MissingRemoveConfirmMessage:         "Remove %d missing track record(s) from the database? This action cannot be undone.",
		MissingRemovedToast:                 "Removed %d missing track record(s)",
		SyncPreviewButton:                   "Preview Tracks",
		SyncConfirmTitle:                    "Confirm BPM / Key Write-back",
		SyncConfirmMessage:                  "Write BPM and key tags back to %d audio file(s). Continue?",
		SyncCompletedToast:                  "Write-back complete: %d succeeded",
		SyncPartialFailedToast:              "%d file(s) failed to write",
		SyncNoTracksToast:                   "No analyzed tracks available to sync",
		CoverCompressConfirmTitle:           "Confirm Cover Compression",
		CoverCompressConfirmMessage:         "Compress all cover art larger than 1 MB in %s to under 1 MB. This modifies audio file tags.\n\nContinue?",
		CoverCompressCompletedToast:         "Compressed %d track(s), saved %s",
		CoverCompressAllSmallToast:          "All covers are already under 1 MB",
		CoverCompressPartialFailedToast:     "Compressed %d track(s), but %d failed",
		CoverCompressFailedToast:            "Cover compression failed: %d error(s)",
		CoverCompressedLabel:                "compressed",
		SettingsExperimentalEnabled:         "Enabled",
		SettingsExperimentalDisabled:        "Disabled",
		ID3SaveSuccessToast:                 "Tags saved",
		ID3CoverSetToast:                    "Cover updated",
		ID3CoverClearedToast:                "Cover removed",
		ID3AllClearedToast:                  "All tags cleared",
		ID3UnsupportedDropToast:             "Unsupported file format. Drop a supported audio file (MP3 / FLAC / WAV / AIFF / M4A / OGG)",
		ID3ClearAllConfirmTitle:             "Confirm Clear All Tags",
		ID3ClearAllConfirmMessage:           "Clear all metadata tags and embedded cover art from this file? This cannot be undone.",
		USBUnlockConfirmTitle:               "Confirm USB Unlock",
		USBUnlockConfirmMessage:             "Terminate non-Engine DJ processes locking drive %s? Unsaved data in those programs may be lost.",
		USBUnlockSuccessToast:               "Terminated %d blocking process(es)",
		USBNoBlockersToast:                  "No blocking processes found",
		MIDI2DisabledToast:                  "MIDI 2.0 disabled (restart Windows for full effect)",
		MIDI2EnabledToast:                   "MIDI 2.0 re-enabled (restart Windows for full effect)",
		MIDI2NotAvailableButton:             "Not Available",
		AntiPiracyTitle:                     "Track Protection Mode",
		AntiPiracyDescription:               "Batch clear or shuffle basic metadata tags for selected audio files (preserves cover, BPM, and key; backs up automatically)",
		AntiPiracyScopePlaylist:             "Playlist",
		AntiPiracyScopeFolder:               "Folder",
		AntiPiracyScopeFile:                 "Single File",
		AntiPiracyPickFileButton:            "Select Audio File",
		AntiPiracyPickFolderButton:          "Select Music Folder",
		AntiPiracySelectPlaylistPlaceholder: "Select Playlist",
		AntiPiracyV1Button:                  "v1 Clear Tags",
		AntiPiracyV2Button:                  "v2 Shuffle Tags",
		AntiPiracyRestoreButton:             "Restore Backup",
		AntiPiracyV1ConfirmTitle:            "Confirm v1 Clear Tags",
		AntiPiracyV1ConfirmMessage:          "Back up and clear basic identifying tags (title, artist, album, year, genre) for selected audio files while preserving covers, BPM, and key. Continue?",
		AntiPiracyV2ConfirmTitle:            "Confirm v2 Shuffle Tags",
		AntiPiracyV2ConfirmMessage:          "Back up and derangement-shuffle basic identifying tags across selected audio files (requires at least 2 tracks; preserves covers, BPM, and key). Continue?",
		AntiPiracyRestoreConfirmTitle:       "Confirm Restore Backup",
		AntiPiracyRestoreConfirmMessage:     "Restore the original tags for the selected scope from backup?",
		AntiPiracyV1DoneToast:               "v1 complete: cleared basic tags on %d file(s)",
		AntiPiracyV2DoneToast:               "v2 complete: shuffled basic tags on %d file(s)",
		AntiPiracyRestoreDoneToast:          "Restore complete: restored tags on %d file(s)",
		AntiPiracyBackupExistsBadge:         "Backup Available",
		AntiPiracyNoBackupBadge:             "No Backup",
		AntiPiracyNeedTwoTracksToast:        "v2 shuffle requires at least 2 supported audio files",
		AntiPiracyBackupExistsError:         "An active backup already exists for this target. Restore it before running again",
	},
}

// primaryLangToLang extracts the Windows PRIMARYLANGID (low 10 bits, 0x3FF)
// from a LANGID and maps supported UI languages.
func primaryLangToLang(langID uint16) (Lang, bool) {
	switch langID & 0x3FF {
	case 0x04:
		return ZH, true
	case 0x11:
		return JA, true
	case 0x12:
		return KO, true
	default:
		return "", false
	}
}

// ParseLang validates and normalizes a language code into a supported Lang.
func ParseLang(code string) (Lang, bool) {
	switch Lang(strings.ToLower(strings.TrimSpace(code))) {
	case ZH:
		return ZH, true
	case JA:
		return JA, true
	case KO:
		return KO, true
	case EN:
		return EN, true
	default:
		return "", false
	}
}

var detectSystemLangFunc = detectSystemLang

func DetectLang() Lang {
	if sysLang, ok := detectSystemLangFunc(); ok {
		return sysLang
	}

	lang := strings.ToLower(os.Getenv("LANG"))
	if lang == "" {
		lang = strings.ToLower(os.Getenv("LANGUAGE"))
	}

	if strings.HasPrefix(lang, "zh") {
		return ZH
	}
	if strings.HasPrefix(lang, "ja") {
		return JA
	}
	if strings.HasPrefix(lang, "ko") {
		return KO
	}

	for _, envVar := range os.Environ() {
		if strings.HasPrefix(envVar, "LC_") || strings.HasPrefix(envVar, "LANG=") {
			lower := strings.ToLower(envVar)
			if strings.Contains(lower, "zh") {
				return ZH
			}
			if strings.Contains(lower, "ja") {
				return JA
			}
			if strings.Contains(lower, "ko") {
				return KO
			}
		}
	}

	return EN
}

func Get(lang Lang) Messages {
	if m, ok := translations[lang]; ok {
		return m
	}
	return translations[EN]
}

func AvailableLangs() []Lang {
	return []Lang{ZH, JA, KO, EN}
}

func LangDisplayName(lang Lang) string {
	switch lang {
	case ZH:
		return "中文"
	case JA:
		return "日本語"
	case KO:
		return "한국어"
	case EN:
		return "English"
	default:
		return string(lang)
	}
}
