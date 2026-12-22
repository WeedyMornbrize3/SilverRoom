// internal/service/game/play_time.go
//
// 游戏游玩时长的计时与结算（2026-11-27 用户要求）。
//
// 用户原话：
//
//	「model 添加 quitGameTimeStamp，初始值为添加时间，复用 TODO 时间判定逻辑，
//	  根据 quitGameTimeStamp 记录时间判定上次启动时间；并在启动时临时记录 quitGameTimeStamp，
//	  在退出游戏时和新的 quitGameTimeStamp 进行差值运算，记录本次游玩时间；
//	  当天的游玩时间由初始 quitGameTimeStamp 判定，如果新的 quitGameTimeStamp 不再是当天，
//	  则把超出当日的游玩时间记录到明天。注意 quitGameTimeStamp 目前只用来在启动所在卡片
//	  显示上一次启动时间和运行总时长。」
//
// 落地口径（与 database.GamePlayStats 一一对应）：
//   - quit_game_time_stamp：计时起点。启动时写成启动时间（"启动时临时记录"），
//     退出时写成真正的退出时间；两个值相减就是本次游玩时长；
//   - last_launch_at：上一次启动时间（启动时写、退出后保留，动作栏显示它）；
//   - play_time_total_seconds：累计运行总时长；
//   - work_play_time：按天分桶。跨午夜时按**本地日历日**切开，超出当天的部分记到第二天。
//
// 会话怎么判定结束：复用「运行状态」那套进程检测（exe 路径 / PID）。
// 启动后起一个 5 秒一次的 watcher，进程消失了就按最后一次看到的时间结算 —— 不依赖前端页面还开着。
// 2026-12-21 用户口径：
//   - 只统计通过本应用 Launch 启动的会话；外部启动的进程不显示运行中、不创建会话、不计时；
//   - Steam 方式需要本地 exe 当监控对象（找不到时由前端提醒用户手动选择）；
//   - 没有活动会话时不做任何后台进程扫描（#75）；首次看到进程时用进程创建时间校准起点。
package game

import (
	"context"
	"log"
	"strings"
	"time"

	"SilverRoom/internal/database"
	"SilverRoom/internal/model"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	// playPollInterval 是会话进程检测间隔（与前端状态轮询同频就够用）。
	playPollInterval = 5 * time.Second
	// playStartGrace 是「启动后还没看到进程」的宽限：Steam 拉起游戏、首次解包、
	// 更新补丁都可能要一阵子，宽限内没看到进程不算"已经退出"。
	playStartGrace = 15 * time.Minute
	// playSessionCap 是单次会话计入的上限：游戏挂着过夜不该无限累计。
	playSessionCap = 24 * time.Hour
	// playWriteTimeout 是结算/记录时间戳时给数据库的超时。
	playWriteTimeout = 5 * time.Second
	// processCreationTolerance 是「进程创建时间早于启动请求多少秒仍算本次启动」的容差。
	// 超过它说明进程在本次点击之前就存在（外部启动 / 已有实例），按用户 2026-12-21
	// 的口径「外部启动完全不接管」丢弃会话。
	processCreationTolerance = 2 * time.Second
)

// playSession 是一次正在进行的游戏会话的计时状态（只存在内存里）。
//
// 应用正常退出时由 ServiceShutdown 结算；应用被直接杀掉时，库里会留下
// quit_game_time_stamp == last_launch_at 的特征，下次 Status 看到游戏还在跑就按
// 那个时间恢复计时（见 recoverPlaySession）。
type playSession struct {
	key      string
	source   string
	workID   string
	title    string    // 作品标题（library_works.name，查不到时为 workID）；上报截图服务用
	started  time.Time // = 启动时写进 quit_game_time_stamp 的值，本次时长的起算点
	lastSeen time.Time // 最近一次观测到进程在跑的时间；退出时以它作为终点结算
	path     string    // 用于进程检测的 exe 绝对路径（可能为空）
	pid      uint32    // exe 方式启动时已知的 PID（0 = 靠扫描找）
	seen     bool      // 是否已经观察到进程在跑（Steam 拉起慢，没见到之前不算退出）
}

// playSessionKey 归一化成「来源|编号」，与库里的定位口径一致。
func playSessionKey(source, workID string) string {
	return source + "|" + workID
}

// formatStatusTime 把时间写成给前端的 RFC3339 字符串；零值写空串（"从没启动过"）。
func formatStatusTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}

// ===== 对外入口（由 game_service.go 的 Launch / Status / 关闭钩子调用）=====

// beginPlaySession 开始给一次刚启动的游戏计时：
//   - 把 quit_game_time_stamp 与 last_launch_at 都写成启动时间（用户说的"启动时临时记录"）；
//   - 在内存里记下本次会话；
//   - 有可检测的程序时起 watcher，进程消失就自动结算。
func (s *GameService) beginPlaySession(source, workID string, start time.Time, path string, pid uint32) {
	if s.DB == nil {
		return
	}
	src := sourceOrDefault(source)
	workID = strings.ToUpper(strings.TrimSpace(workID))
	if workID == "" {
		return
	}
	key := playSessionKey(src, workID)

	// 同一作品又启动了一次（上一段还没结算）：先把上一段按"这次启动的时间"结算掉，
	// 避免两段叠在一起；重复点击 / Steam 无进程检测时都可能走到这里。
	if prev, ok := s.takePlaySession(key); ok {
		s.untrackTrackedGame(prev.source, prev.workID)
		s.settlePlaySession(prev, start)
	}

	ctx, cancel := context.WithTimeout(context.Background(), playWriteTimeout)
	defer cancel()
	if err := s.DB.MarkGameLaunched(ctx, src, workID, start); err != nil {
		log.Printf("记录游戏启动时间失败: %v", err)
	}
	title := s.lookupLibraryWorkTitle(src, workID)

	s.mu.Lock()
	if s.playSessions == nil {
		s.playSessions = make(map[string]*playSession)
	}
	s.playSessions[key] = &playSession{
		key:      key,
		source:   src,
		workID:   workID,
		title:    title,
		started:  start,
		lastSeen: start,
		path:     path,
		pid:      pid,
		// exe 方式下进程是我们亲手拉起来的，直接算"已见到"；
		// Steam 方式要等扫描看到游戏进程再开始算，避免把 Steam 启动失败算成游玩。
		seen: pid != 0,
	}
	s.mu.Unlock()

	// exe 方式启动时 PID 已知：立刻上报截图服务（游戏窗口稍后才出现，捕获时按 PID 找窗口）；
	// Steam 方式 pid == 0，等 watcher 首次观测到进程再上报。
	if pid != 0 {
		s.reportTrackedSession(key)
	}
	if strings.TrimSpace(path) != "" {
		go s.watchPlaySession(key)
	}
}

// recoverPlaySession 处理「应用重启时游戏还在跑」：库里 quit 还停在启动时间
// （与 lastLaunchAt 相同）说明上一次会话没来得及结算，就用那个时间接着计时。
// 只对确实检测到在运行的游戏调用。
func (s *GameService) recoverPlaySession(source, workID string, stats database.GamePlayStats, path string, pid uint32) {
	if s.DB == nil || stats.LastLaunchAt.IsZero() || stats.QuitGameTimeStamp.IsZero() {
		return
	}
	// 正常结算过的记录 quit > lastLaunch（退出时间晚于启动时间）；
	// 完全相等 = 启动后就没改过这一格，即"上次没结算"。
	if !stats.QuitGameTimeStamp.Equal(stats.LastLaunchAt) {
		return
	}
	src := sourceOrDefault(source)
	workID = strings.ToUpper(strings.TrimSpace(workID))
	if workID == "" {
		return
	}
	key := playSessionKey(src, workID)
	title := s.lookupLibraryWorkTitle(src, workID)

	s.mu.Lock()
	if s.playSessions == nil {
		s.playSessions = make(map[string]*playSession)
	}
	if _, exists := s.playSessions[key]; exists {
		s.mu.Unlock()
		return
	}
	s.playSessions[key] = &playSession{
		key:      key,
		source:   src,
		workID:   workID,
		title:    title,
		started:  stats.LastLaunchAt,
		lastSeen: time.Now(),
		path:     path,
		pid:      pid,
		// 已经确认在运行（调用方刚检测过），可以直接按"见到进程"处理
		seen: true,
	}
	s.mu.Unlock()

	if pid != 0 {
		s.reportTrackedSession(key)
	}
	if strings.TrimSpace(path) != "" {
		go s.watchPlaySession(key)
	}
}

// activePlaySeconds 返回当前会话已经跑了多少秒（Status 里把实时进度加到总时长上）。
func (s *GameService) activePlaySeconds(source, workID string) int64 {
	sess, ok := s.peekPlaySession(playSessionKey(sourceOrDefault(source), strings.ToUpper(strings.TrimSpace(workID))))
	if !ok || !sess.seen {
		return 0
	}
	elapsed := time.Since(sess.started)
	if elapsed <= 0 {
		return 0
	}
	if elapsed > playSessionCap {
		elapsed = playSessionCap
	}
	return int64(elapsed.Seconds())
}

// ServiceShutdown 让 Wails 在应用退出时结算所有还没结束的会话。
// 不这么做的话，退出前玩的这一段会丢（下次只能看到启动时间）。
func (s *GameService) ServiceShutdown(ctx context.Context, options application.ServiceOptions) error {
	now := time.Now()
	s.mu.Lock()
	keys := make([]string, 0, len(s.playSessions))
	for key := range s.playSessions {
		keys = append(keys, key)
	}
	s.mu.Unlock()

	for _, key := range keys {
		if sess, ok := s.takePlaySession(key); ok {
			s.untrackTrackedGame(sess.source, sess.workID)
			// 还没看到过进程（Steam 启动失败 / 应用退出时游戏还没起来）：
			// 没有可结算的游玩时间，直接丢弃，别把等待时间写进库。
			if !sess.seen {
				continue
			}
			s.settlePlaySession(sess, now)
		}
	}
	// 清空截图服务的运行跟踪（其内部会注销 F11 全局热键）。
	if s.Tracker != nil {
		s.Tracker.ClearTrackedGames()
	}
	return nil
}

// ===== 内部实现 =====

// peekPlaySession 返回会话快照（拷贝）：调用方在锁外读字段是安全的。
func (s *GameService) peekPlaySession(key string) (playSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.playSessions[key]
	if !ok {
		return playSession{}, false
	}
	return *sess, true
}

// takePlaySession 把会话从内存里取走（只有取到的那一方能结算它）。
func (s *GameService) takePlaySession(key string) (*playSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.playSessions[key]
	if ok {
		delete(s.playSessions, key)
	}
	return sess, ok
}

// watchPlaySession 是每次会话一个的进程看门狗：每 5 秒观测一次；
// 看到进程 → 记下（并用进程创建时间校准起点）；进程消失 → 按最后一次看到的时间结算。
// 没有可检测的程序（Steam 方式且没记本地 exe）直接退出 —— 外部启动不接管，
// 也不靠猜时间结算。没有活动会话时不存在任何后台扫描（用户 2026-12-21 #75 口径）。
func (s *GameService) watchPlaySession(key string) {
	ticker := time.NewTicker(playPollInterval)
	defer ticker.Stop()

	for now := range ticker.C {
		obs := s.observePlaySession(key, now)
		if !obs.active {
			return
		}
	}
}

// playObservation 是一次会话观测的结果。
type playObservation struct {
	active  bool   // 观测后会话是否仍在进行
	running bool   // 本次观测是否看到进程在跑
	pid     uint32 // 看到进程时的 PID
}

// observePlaySession 观测一次会话（watchPlaySession 的 5 秒 tick 与 Status 轮询共用）：
//
//   - 进程在跑：首次看到时用进程创建时间校准起点（Steam 拉起耗时不算游玩）；
//     若进程创建时间早于本次启动请求（外部已有进程），说明启动请求只是聚焦了已有实例，
//     按口径不接管 → 丢弃会话；随后更新 lastSeen；
//   - 进程不在且之前见过：按 lastSeen 结算并移除会话；
//   - 进程一直没出现且超过 playStartGrace：启动没成功 → 丢弃会话（不计时长）；
//   - 没有可检测 exe（path 为空）：保持活动但永远不算 running/时长（正常启动流程
//     不会在没有 exe 时创建会话；这里只作为防御）。
//
// 注意：只有本应用通过 Launch 创建的会话才会进这里，外部启动的进程不会创建会话。
func (s *GameService) observePlaySession(key string, now time.Time) playObservation {
	sess, ok := s.peekPlaySession(key)
	if !ok {
		return playObservation{}
	}
	if strings.TrimSpace(sess.path) == "" {
		return playObservation{active: true}
	}

	var running bool
	var pid uint32
	if sess.pid != 0 {
		pid = sess.pid
		running = processAlive(pid, sess.path)
	} else {
		running, pid = s.isRunning(sess.path)
	}

	if running {
		if !sess.seen {
			started := sess.started
			if created, ok := processStartTime(pid); ok {
				if created.Before(sess.started.Add(-processCreationTolerance)) {
					// 进程在本次启动请求之前就存在：外部启动的已有实例，不接管。
					s.dropPlaySession(key)
					return playObservation{}
				}
				// 进程真正启动的时间晚于启动请求（Steam 拉起耗时）：从进程创建开始计时。
				if created.After(started) && !created.After(now) {
					started = created
				}
			}
			s.markPlaySessionSeen(key, pid, started, now)
		} else {
			s.touchPlaySession(key, pid, now)
		}
		// 上报截图服务（幂等刷新 PID / 最近观测时间）；必须在释放 s.mu 之后调用。
		s.reportTrackedSession(key)
		return playObservation{active: true, running: true, pid: pid}
	}

	if sess.seen {
		// 进程已经退出：按最后一次观测到它还在运行的时间结算（不超过 now）。
		quitAt := sess.lastSeen
		if quitAt.IsZero() || quitAt.Before(sess.started) {
			quitAt = sess.started
		}
		if quitAt.After(now) {
			quitAt = now
		}
		if taken, ok := s.takePlaySession(key); ok {
			s.untrackTrackedGame(taken.source, taken.workID)
			s.settlePlaySession(taken, quitAt)
		}
		return playObservation{}
	}

	if now.Sub(sess.started) >= playStartGrace {
		// 宽限期内一直没看到进程：启动没成功 / 被取消，不计时长直接丢弃。
		s.dropPlaySession(key)
		return playObservation{}
	}
	return playObservation{active: true}
}

// markPlaySessionSeen 首次看到进程时写入 PID、校准后的起点与最近观测时间。
func (s *GameService) markPlaySessionSeen(key string, pid uint32, started, seenAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.playSessions[key]; ok {
		sess.seen = true
		sess.pid = pid
		sess.started = started
		sess.lastSeen = seenAt
	}
}

// touchPlaySession 刷新「最近一次看到进程在跑」的时间与 PID。
func (s *GameService) touchPlaySession(key string, pid uint32, seenAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess, ok := s.playSessions[key]; ok {
		sess.pid = pid
		sess.lastSeen = seenAt
	}
}

// dropPlaySession 丢弃一个会话且不写任何游玩记录（外部进程 / 启动失败）。
func (s *GameService) dropPlaySession(key string) {
	if sess, ok := s.takePlaySession(key); ok {
		s.untrackTrackedGame(sess.source, sess.workID)
		s.forgetRunning(sess.path)
	}
}

// reportTrackedSession 把会话当前的运行信息上报给截图服务（Tracker 为 nil 时跳过）。
// 必须在释放 s.mu 之后调用：Tracker 实现可能注册全局热键 / 触发其它锁。
func (s *GameService) reportTrackedSession(key string) {
	if s.Tracker == nil {
		return
	}
	sess, ok := s.peekPlaySession(key)
	if !ok || sess.pid == 0 {
		return
	}
	title := strings.TrimSpace(sess.title)
	if title == "" {
		title = sess.workID
	}
	s.Tracker.TrackRunningGame(sess.source, sess.workID, title, sess.pid, sess.path)
}

// untrackTrackedGame 通知截图服务某个作品的会话已结束/被丢弃。
func (s *GameService) untrackTrackedGame(source, workID string) {
	if s.Tracker == nil {
		return
	}
	s.Tracker.UntrackRunningGame(source, workID)
}

// lookupLibraryWorkTitle 从 library_works.name 取作品标题；查不到 / 出错时回退 workID。
func (s *GameService) lookupLibraryWorkTitle(source, workID string) string {
	title := ""
	if s.DB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if row, err := s.DB.FindLibraryWork(ctx, source, workID); err == nil && row != nil {
			title = strings.TrimSpace(row.Name)
		}
	}
	if title == "" {
		title = workID
	}
	return title
}

// settlePlaySession 把会话写进库：新的退出时间 + 本次秒数 + 按天日桶。
//
// 起止时间都用会话自己记的起点（不重新读库）：应用中途被杀、库里
// quit 被其它路径改写都不会把本次时长算错。
func (s *GameService) settlePlaySession(sess *playSession, quitAt time.Time) {
	if sess == nil || s.DB == nil {
		return
	}
	if quitAt.Before(sess.started) {
		quitAt = sess.started
	}
	// 单次会话封顶：挂着不退出也不该无限累计
	if quitAt.Sub(sess.started) > playSessionCap {
		quitAt = sess.started.Add(playSessionCap)
	}
	seconds := int64(quitAt.Sub(sess.started).Seconds())
	if seconds < 0 {
		seconds = 0
	}
	days := splitPlayDays(sess.started, quitAt)

	ctx, cancel := context.WithTimeout(context.Background(), playWriteTimeout)
	defer cancel()
	// 传 startedAt 是为了让数据库额外落一行 work_play_sessions（数据分析页要区间）：
	// 有起止时间才算得出「玩了几次 / 几点在玩」。日桶与总时长仍按 seconds 记。
	if err := s.DB.RecordGameSessionSpan(ctx, sess.source, sess.workID, sess.started, quitAt, seconds, days); err != nil {
		log.Printf("记录游玩时长失败（%s/%s）: %v", sess.source, sess.workID, err)
	}
}

// splitPlayDays 把一次会话按**本地日历日**切成日桶。//
// 用户要求「如果新的 quitGameTimeStamp 不再是当天，则把超出当日的游玩时间记录到明天」：
// 23:40 玩到次日 00:20 = 当天 20 分钟 + 明天 20 分钟。用日历日而不是"24 小时窗口"，
// 因为"第二天"在界面上就是一个日期，日桶必须能落到具体日期上。
func splitPlayDays(start, end time.Time) []model.PlayTimeDay {
	if !end.After(start) {
		return nil
	}
	days := make([]model.PlayTimeDay, 0, 2)
	cursor := start
	for cursor.Before(end) {
		midnight := time.Date(cursor.Year(), cursor.Month(), cursor.Day(), 0, 0, 0, 0, cursor.Location()).AddDate(0, 0, 1)
		segmentEnd := end
		if midnight.Before(end) {
			segmentEnd = midnight
		}
		seconds := int64(segmentEnd.Sub(cursor).Seconds())
		if seconds > 0 {
			days = append(days, model.PlayTimeDay{Day: cursor.Format("2006-01-02"), Seconds: seconds})
		}
		if !segmentEnd.After(cursor) {
			break
		}
		cursor = segmentEnd
	}
	return days
}
