// internal/model/collection.go
//
// 收藏库与首页陈列架的数据模型：收藏库名称 / 视图设置 / 成员键、首页陈列架（绑定收藏库或全部作品）。
// 关联：internal/database/collection_repo.go（读写）、internal/service/library_collection.go（编排）。

package model

// LibraryCollection 是一个手动收藏库；WorkKeys 是成员键列表（格式 source:workId）。
// SortKey / SortOrder 是排序方式，DisplayForm 是陈列形式（grid | shelf），Collapsed 是该库陈列架的折叠状态。
type LibraryCollection struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	SortKey     string   `json:"sortKey"`
	SortOrder   string   `json:"sortOrder"`
	DisplayForm string   `json:"displayForm"`
	Collapsed   bool     `json:"collapsed"`
	WorkKeys    []string `json:"workKeys"`
	CreatedAt   string   `json:"createdAt,omitempty"`
}

// LibraryHomeShelf 是首页陈列架视图里的一个架子；CollectionID 为 0 表示「我的游戏」（全部作品）。
type LibraryHomeShelf struct {
	ID           int64  `json:"id"`
	CollectionID int64  `json:"collectionId"`
	SortKey      string `json:"sortKey"`
	SortOrder    string `json:"sortOrder"`
	Collapsed    bool   `json:"collapsed"`
	Position     int    `json:"position"`
}

// LibraryHomeView 是首页自己的视图设置：显示形式、网格排序，以及「所有游戏」视图的排序。
type LibraryHomeView struct {
	DisplayForm  string `json:"displayForm"`
	SortKey      string `json:"sortKey"`
	SortOrder    string `json:"sortOrder"`
	AllSortKey   string `json:"allSortKey"`
	AllSortOrder string `json:"allSortOrder"`
}
