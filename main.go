package main

import (
	"context"
	"embed"
	"os"

	"SilverRoom/internal/applog"
	"SilverRoom/internal/database"
	"SilverRoom/internal/service"
	"SilverRoom/internal/service/appruntime"
	"SilverRoom/internal/service/game"
	"SilverRoom/internal/service/getMeta"
	pluginservice "SilverRoom/internal/service/plugin"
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

// 前端构建产物嵌入二进制，由 Wails 资源处理器提供。

//go:embed all:frontend/dist
var assets embed.FS

// 托盘图标：复用构建用 ICO，编译期嵌入二进制（运行时不依赖工作目录）。
//
//go:embed build/windows/icon.ico
var trayIcon []byte

func init() {
	// 注册前端可监听的事件；绑定生成器为注册事件生成强类型 API。
	application.RegisterEvent[string]("time")
	// 截图热键事件：成功/失败时通知前端弹 toast、刷新截图列表。
	application.RegisterEvent[screenshot.SavedEvent]("screenshot-saved")
	application.RegisterEvent[screenshot.ErrorEvent]("screenshot-error")
	// 游戏生命周期事件：前端转发给插件事件总线（game.launched / game.exited）。
	application.RegisterEvent[game.GameLaunchedEvent](game.EventGameLaunched)
	application.RegisterEvent[game.GameExitedEvent](game.EventGameExited)
}

// main 是应用入口：注册服务、创建窗口与托盘并运行应用。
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

	// 注册服务
	windowService := &service.WindowService{}

	sqliteService := sqlite.NewWithConfig(&sqlite.Config{
		DBSource: "SilverRoomDB.db",
	})
	dbService := &database.SQLiteService{
		DB: sqliteService,
	}
	// 日志与代理设置尽早读取：之后的抓取与写库都会用到。
	startupCtx := context.Background()
	logService := &service.LogService{DB: dbService}
	if logCfg, err := logService.GetConfig(startupCtx); err == nil {
		applog.Configure(applog.Config{Enabled: logCfg.Enabled, Level: logCfg.Level, Retention: logCfg.Retention})
	}
	log.SetOutput(applog.StandardWriter())
	log.SetFlags(0)
	getmeta.LoadProxyConfig(startupCtx, dbService)
	applog.Info("app", "应用启动，代理模式=%s", getmeta.CurrentProxyConfig().Mode)
	todoService := &service.TodoService{
		DB: dbService,
	}

	// 元数据抓取服务：按来源抓取/搜索作品元数据；封面落到工作目录 covers/。
	metaService := &getmeta.MetaApiService{DB: dbService}

	// 游戏库服务：缓存优先，库里有的作品不再联网。
	libraryService := &service.LibraryService{
		DB:   dbService,
		Meta: metaService,
	}

	// 本地扫描服务：只读磁盘、不联网；扫到的名称交给前端搜索作品。
	scanService := &scan.ScanService{}

	// 系统对话框服务：选择游戏文件夹或游戏程序（.exe）。
	dialogService := &service.DialogService{}

	// 游戏启动服务：启动并监控本机游戏程序；位置存放在 library_works.game_path。
	// 截图服务：F11 截图与作品页截图列表；仅跟踪本应用启动的游戏。
	screenshotService := &screenshot.ScreenshotService{DB: dbService}
	gameService := &game.GameService{DB: dbService, SteamNames: metaService, Tracker: screenshotService}

	// 数据分析服务：只读本地库，聚合游玩时长、次数、时段分布等报表数据。
	statsService := &stats.StatsService{DB: dbService}

	// 存档位置服务：自动探测、手动管理与打开存档目录。
	saveService := &save.SaveService{DB: dbService}

	// 应用设置服务：主题与数据源配置存 app_settings 表。
	settingsService := &service.SettingsService{DB: dbService}

	// 应用运行时长服务：启动时开会话、定时写心跳，首页热力图按天读取。
	appRuntimeService := &appruntime.AppRuntimeService{DB: dbService}
	// 插件服务：扫描插件目录、启停与权限状态、plugin-data 存储与代理 HTTP。
	pluginService := &pluginservice.PluginService{DB: dbService}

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
		application.NewService(appRuntimeService),
		application.NewService(pluginService),
		application.NewService(logService),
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
		// 窗口尺寸按黄金比例（1000 / 618 ≈ 1.618）。
		Width:     1200,
		Height:    741,
		MinWidth:  900,
		MinHeight: 556,
		Frameless: true, // 无边框
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(255, 255, 255),
		// 文件拖放：仅带 data-file-drop-target 属性的元素接受拖放（游戏库页根节点）。
		EnableFileDrop: true,
		URL:            "/",
	})

	windowService.Window = win

	// 把系统文件拖放事件转发给前端（LibraryPage 监听 files-dropped）。
	win.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		files := event.Context().DroppedFiles()
		details := event.Context().DropTargetDetails()
		application.Get().Event.Emit("files-dropped", map[string]any{
			"files":   files,
			"details": details,
		})
	})

	// 系统托盘：窗口隐藏到后台后的唤回入口，菜单提供「退出程序」。
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("SilverRoom")
	tray.AttachWindow(win)

	// 左键点击托盘只唤回不隐藏；隐藏统一走标题栏 X 或设置里的「隐藏到托盘」。
	tray.OnClick(func() {
		if win.IsVisible() {
			return
		}
		_ = tray.PositionWindow(win, 0) // 定位到托盘图标附近，0 表示默认间距
		// Show 对隐藏窗口是唤回，最小化的窗口需要 UnMinimise；两步都做，幂等。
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

	// 每秒广播一次当前时间事件（Wails 示例事件）。
	go func() {
		for {
			now := time.Now().Format(time.RFC1123)
			app.Event.Emit("time", now)
			time.Sleep(time.Second)
		}
	}()

	// 退出前清空搜索缩略图缓存 cache/（covers/ 是入库存档，不动）。
	app.OnShutdown(func() {
		if err := getmeta.ClearCacheDir(); err != nil {
			log.Printf("清理缩略图缓存失败: %v", err)
		}
		applog.Info("app", "应用退出")
		if applog.CurrentConfig().Retention == applog.RetentionExit {
			applog.RemoveAllOnExit()
		} else {
			applog.Close()
		}
	})

	// 阻塞运行应用，直到退出。
	err := app.Run()

	// 运行出错时记录日志并退出。
	if err != nil {
		log.Fatal(err)
	}
}
