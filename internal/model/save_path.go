// internal/model/save_path.go
package model

import "time"

// SavePath 是「一个作品的一条存档路径候选」（表 work_save_paths）。
//
// 为什么是独立表而不是 library_works 的一列：
//   - 一个游戏可能有多处存档（本地 _Data / Documents / AppData / 公司名目录…），
//     用户还需要标记默认、手动增删；单列存不下多候选。
//   - 与 game_path 同样的生命周期：作品删掉时一起删，改 source/work_id 时一起迁移。
//
// Kind 取值：local / unity / godot / appdata / documents / mygames / manual（见 service/save）。
// Exists 不进库：每次列出时现场 os.Stat 判断，避免把"文件夹被删了"这种状态存成脏数据。
type SavePath struct {
	ID        int64     `json:"id"`
	Source    string    `json:"source"`
	WorkID    string    `json:"workId"`
	Path      string    `json:"path"`
	Kind      string    `json:"kind"`
	Label     string    `json:"label"`
	IsDefault bool      `json:"isDefault"`
	Exists    bool      `json:"exists"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
