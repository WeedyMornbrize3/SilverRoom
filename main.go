package main

import (
	"embed"
	"os"

	"SilverRoom/internal/database"
	"SilverRoom/internal/service"
	"SilverRoom/internal/service/game"
	"SilverRoom/internal/service/getMeta"
	"SilverRoom/internal/service/save"
	"SilverRoom/internal/service/scan"
	"SilverRoom/internal/service/screenshot"
	"SilverRoom/internal/service/stats"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/sqlite"
)

// Wails uses Go's `embed` package to embed the frontend files into the binary.
// Any files in the frontend/dist folder will be embedded into the binary and
// made available to the frontend.
// See https://pkg.go.dev/embed for more information.

//go:embed all:frontend/dist
var assets embed.FS

// 托盘图标：复用构建用的多尺寸 ICO，并在编译期嵌入二进制，
// 这样运行时不依赖工作目录（应用可能从 bin/ 启动）。
//
//go:embed build/windows/icon.ico
var trayIcon []byte

func init() {
	// Register a custom event whose associated data type is string.
	// This is not required, but the binding generator will pick up registered events
	// and provide a strongly typed JS/TS API for them.
	application.RegisterEvent[string]("time")
	// 截图热键事件（2026-12-22）：热键截图成功/失败时发给前端弹 toast、刷新截图列表。
	application.RegisterEvent[screenshot.SavedEvent]("screenshot-saved")
	application.RegisterEvent[screenshot.ErrorEvent]("screenshot-error")
}

// main function serves as the application's entry point. It initializes the application, creates a window,
// and starts a goroutine that emits a time-based event every second. It subsequently runs the application and
// logs any error that might occur.
func main() {
	// 自定义协议回调：浏览器跳到 silverroom://callback?code=... 时，Windows 会新起一个
	// SilverRoom 进程并把回调 URL 作为参数传进来。这里把 URL 转发给正在等待授权的实例
	// 后立即退出，不启动新窗口（也不启用全局单实例，保留同时开多个窗口 / MCP 测试的能力）。
	for _, arg := range os.Args[1:] {
		if !service.IsOAuthCallbackArg(arg) {
			continue
		}
		_ = service.ForwardOAuthCallback(arg)
		return
	}

	//注册服务
	windowService := &service.WindowService{}

	sqliteService := sqlite.NewWithConfig(&sqlite.Config{
		DBSource: "SilverRoomDB.db",
	})
	dbService := &database.SQLiteService{
		DB: sqliteService,
	}
	todoService := &service.TodoService{
		DB: dbService,
	}

	// 元数据抓取服务：调试页（/testing）用它「每次真去 DLsite 抓一遍」核对解析结果。
	// 封面图片会落到工作目录下的相对路径 covers/，并把落地位置记进游戏库。
	// 搜索结果按 DLsite 分页逐页取（每页固定 30 条，per_page 改大无效），page 参数由前端传。
	metaService := &getmeta.MetaApiService{DB: dbService}

	// 游戏库服务：作品库（/works）与游戏库（/library）用。
	// 与 metaService 的区别是**缓存优先** —— 库里有的作品不再联网。
	libraryService := &service.LibraryService{
		DB:   dbService,
		Meta: metaService,
	}

	// 本地扫描服务：游戏库「扫描添加」用 —— Steam 库里的游戏、或任意本地游戏文件夹。
	// 只读磁盘、不联网；扫到的名字交给前端去 SearchWorks 找作品。
	scanService := &scan.ScanService{}

	// 系统对话框服务：目前有「选一个游戏文件夹」与「选一个游戏程序（.exe）」两个用途。
	dialogService := &service.DialogService{}

	// 游戏启动服务：游戏库里的作品 → 本机上的游戏程序。
	// 位置就是 library_works 上的 game_path 列（与元数据同表、互不覆盖）；
	// 扫描添加入库时会顺手记录 exe 路径，手动入库的作品第一次启动时让用户选一次。
	//
	// 截图服务（2026-12-22）：F11 截图 / 作品页「截图」tab。
	// 注入到 GameService.Tracker：仅当本应用 Launch 启动的游戏在运行时才跟踪并注册 F11。
	screenshotService := &screenshot.ScreenshotService{DB: dbService}
	gameService := &game.GameService{DB: dbService, SteamNames: metaService, Tracker: screenshotService}

	// 数据分析服务（2026-11-28）：游玩时长/次数的聚合，给 /stats 报表页用。
	// 只读库、不联网：把 work_play_time（日桶）与 work_play_sessions（会话区间）
	// 合成「单日运行时长 / 名次统计 / 时段分布 / 总览」四块数据。
	statsService := &stats.StatsService{DB: dbService}

	// 存档位置服务（2026-12-21）：自动探测 / 手动管理 / 打开游戏存档文件夹。
	saveService := &save.SaveService{DB: dbService}

	// 应用设置服务（2026-12-20）：主题配置与数据源配置存 app_settings 表。
	settingsService := &service.SettingsService{DB: dbService}

	applicationServices := []application.Service{
		application.NewService(windowService),
		application.NewService(todoService),
		application.NewService(dbService),
		application.NewService(metaService),
		application.NewService(libraryService),
		application.NewService(scanService),
		application.NewService(dialogService),
		application.NewService(gameService),
		application.NewService(screenshotService),
		application.NewService(statsService),
		application.NewService(saveService),
		application.NewService(settingsService),
	}

	app := application.New(application.Options{
		Name:        "SilverRoom",
		Description: "SilverRoom 桌面客户端",
		Services:    applicationServices,
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: "SilverRoom",
		// Window sized to the golden ratio (1000 / 618 ≈ 1.618).
		Width:     1200,
		Height:    741,
		MinWidth:  900,
		MinHeight: 556,
		Frameless: true, //无边框
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(255, 255, 255),
		// 文件拖放（2026-12-17 用户第 4 条）：拖入 exe 文件 → 由游戏库页按 exe 名多源搜索添加。
		// 只有带 data-file-drop-target 属性的元素（游戏库页根节点）接受拖放，其它页面不响应。
		EnableFileDrop: true,
		URL:            "/",
	})

	windowService.Window = win

	// 把系统文件拖放事件转发给前端（2026-12-17 用户第 4 条）：
	// 前端 LibraryPage 监听 "files-dropped"，筛出 .exe 后走「选择主源 → 多源搜索 → 入库」。
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		details := event.Context().DropTargetDetails()
		application.Get().Event.Emit("files-dropped", map[string]any{
			"files":   files,
			"details": details,
		})
	})

	// 系统托盘：窗口「隐藏到后台」之后唯一的唤回入口，必须在这里创建。
	// 菜单里额外给一个明确的「退出程序」，否则隐藏后只能靠任务管理器结束。
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("SilverRoom")
	tray.AttachWindow(win)

	// 左键点击托盘的语义：**只负责唤回，不负责隐藏**。
	// 不能用 Wails 的默认 ToggleWindow —— 它在窗口已显示时会把它隐藏，
	// 那样「点托盘把小窗口叫出来」之后手滑再点一下又没了。
	// 隐藏统一走标题栏 X（或设置里的「隐藏到托盘」）。
	tray.OnClick(func() {
		if win.IsVisible() {
			return
		}
		_ = tray.PositionWindow(win, 0) // 定位到托盘图标附近，0 表示默认间距
		// Show() 对「隐藏」的窗口是唤回；对「已最小化」的窗口则不生效
		// （Windows 下最小化的窗口需要 UnMinimise），所以两步都做，幂等。
		win.Show()
		win.UnMinimise()
		win.Focus()
	})

	trayMenu := application.NewMenu()
	trayMenu.Add("显示主窗口").OnClick(func(_ *application.Context) {
		win.UnMinimise()
		win.Show().Focus()
	})
	trayMenu.AddSeparator()
	trayMenu.Add("退出程序").OnClick(func(_ *application.Context) {
		app.Quit()
	})
	tray.SetMenu(trayMenu)

	// Create a goroutine that emits an event containing the current time every second.
	// The frontend can listen to this event and update the UI accordingly.
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	// 退出前清空搜索缩略图缓存：cache/ 只是"省一次网络请求"的临时图，
	// 下次搜索会自动重下，没必要长期占盘（covers/ 是入库存档，不能碰）。
	app.OnShutdown(func() {
		if err := getmeta.ClearCacheDir(); err != nil {
			log.Printf("清理缩略图缓存失败: %v", err)
		}
	})

	// Run the application. This blocks until the application has been exited.
	err := app.Run()

	// If an error occurred while running the application, log it and exit.
	if err != nil {
		log.Fatal(err)
	}
}
