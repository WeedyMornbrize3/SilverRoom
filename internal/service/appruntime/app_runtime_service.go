// internal/service/appruntime/app_runtime_service.go
//
// SilverRoom 自身运行时长统计服务：应用启动时开一段会话、每隔 30 秒刷新心跳、退出时结算；
// DayTotals 供首页热力图按天读取。持久化与按天切分见 internal/database/app_runtime.go。

package appruntime

import (
	"context"
	"log"
	"sync"
	"time"

	"SilverRoom/internal/database"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// defaultHeartbeatInterval 是应用运行心跳的刷新间隔。
	defaultHeartbeatInterval = 30 * time.Second
	// runtimeWriteTimeout 是写库超时：退出的 shutdown 钩子不能被数据库卡住太久。
	runtimeWriteTimeout = 3 * time.Second
)

// AppRuntimeDay 是某一天的 SilverRoom 运行秒数。
type AppRuntimeDay struct {
	Day     string `json:"day"`
	Seconds int64  `json:"seconds"`
}

// AppRuntimeService 是暴露给前端的应用运行时长服务。
type AppRuntimeService struct {
	DB *database.SQLiteService

	// heartbeatInterval 是心跳间隔，测试可缩短；<=0 时使用 defaultHeartbeatInterval。
	heartbeatInterval time.Duration

	mu        sync.Mutex
	sessionID int64
	stopCh    chan struct{}
	wg        sync.WaitGroup
}

// ServiceStartup 结算上次遗留的未结束会话、开启新会话并启动心跳 goroutine。
// 注意：重复调用会先结算旧会话并停掉旧 goroutine，保持幂等；写库失败只记日志，不阻断应用启动。
func (s *AppRuntimeService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if s == nil || s.DB == nil {
		return nil
	}
	now := time.Now()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.stopSessionLocked(now)

	writeCtx, cancel := context.WithTimeout(context.Background(), runtimeWriteTimeout)
	defer cancel()
	if err := s.DB.CloseStaleAppRuntimeSessions(writeCtx); err != nil {
		log.Printf("关闭过期的应用运行会话失败: %v", err)
	}
	id, err := s.DB.StartAppRuntimeSession(writeCtx, now)
	if err != nil {
		log.Printf("开启应用运行会话失败: %v", err)
		return nil
	}
	s.sessionID = id
	s.startHeartbeatLocked(id)
	return nil
}

// ServiceShutdown 停止心跳并结算当前会话；未启动或重复调用返回 nil。
func (s *AppRuntimeService) ServiceShutdown(ctx context.Context, _ application.ServiceOptions) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopSessionLocked(time.Now())
	return nil
}

// DayTotals 返回 [from, to]（本地日期 YYYY-MM-DD，闭区间，空串不限该侧）内每天的运行秒数。
func (s *AppRuntimeService) DayTotals(ctx context.Context, from, to string) ([]AppRuntimeDay, error) {
	if s == nil || s.DB == nil {
		return []AppRuntimeDay{}, nil
	}
	rows, err := s.DB.ListAppRuntimeDays(ctx, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]AppRuntimeDay, 0, len(rows))
	for _, row := range rows {
		out = append(out, AppRuntimeDay{Day: row.Day, Seconds: row.Seconds})
	}
	return out, nil
}

// stopSessionLocked 停止心跳 goroutine 并把当前会话结算到 at。
// 注意：调用方必须持有 s.mu；心跳 goroutine 不获取 s.mu，等待它退出不会死锁。
func (s *AppRuntimeService) stopSessionLocked(at time.Time) {
	if s.stopCh != nil {
		close(s.stopCh)
		s.stopCh = nil
	}
	s.wg.Wait()
	id := s.sessionID
	s.sessionID = 0
	if id == 0 || s.DB == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), runtimeWriteTimeout)
	defer cancel()
	if err := s.DB.EndAppRuntimeSession(ctx, id, at); err != nil {
		log.Printf("结算应用运行会话失败: %v", err)
	}
}

// startHeartbeatLocked 启动心跳 goroutine；id 以参数传入，避免 goroutine 反向获取 s.mu。
func (s *AppRuntimeService) startHeartbeatLocked(id int64) {
	interval := s.heartbeatInterval
	if interval <= 0 {
		interval = defaultHeartbeatInterval
	}
	stop := make(chan struct{})
	s.stopCh = stop
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), runtimeWriteTimeout)
				if err := s.DB.TouchAppRuntimeSession(ctx, id, time.Now()); err != nil {
					log.Printf("更新应用运行心跳失败: %v", err)
				}
				cancel()
			}
		}
	}()
}
