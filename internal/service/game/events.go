// internal/service/game/events.go
//
// 游戏生命周期事件（Wails 事件）：前端收到后转发给插件事件总线（game.launched / game.exited）。

package game

import "github.com/wailsapp/wails/v3/pkg/application"

const (
	// EventGameLaunched 是游戏启动成功的事件名。
	EventGameLaunched = "game-launched"
	// EventGameExited 是游戏会话结算（进程退出）的事件名。
	EventGameExited = "game-exited"
)

// GameLaunchedEvent 是 game-launched 事件的数据。
type GameLaunchedEvent struct {
	Source string `json:"source"`
	WorkID string `json:"workId"`
}

// GameExitedEvent 是 game-exited 事件的数据。
type GameExitedEvent struct {
	Source  string `json:"source"`
	WorkID  string `json:"workId"`
	Seconds int64  `json:"seconds"`
}

// emitGameEvent 发送 Wails 事件；单测环境 application.Get() 可能为 nil，必须判空。
func emitGameEvent(name string, payload any) {
	app := application.Get()
	if app == nil {
		return
	}
	app.Event.Emit(name, payload)
}

// emitGameLaunched 通知前端游戏已启动。
func (s *GameService) emitGameLaunched(source, workID string) {
	emitGameEvent(EventGameLaunched, GameLaunchedEvent{Source: source, WorkID: workID})
}

// emitGameExited 通知前端一次游戏会话已结算。
func (s *GameService) emitGameExited(source, workID string, seconds int64) {
	emitGameEvent(EventGameExited, GameExitedEvent{Source: source, WorkID: workID, Seconds: seconds})
}
