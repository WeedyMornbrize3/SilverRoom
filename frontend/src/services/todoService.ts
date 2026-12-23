// frontend/src/services/todoService.ts
// 声明文件：类型 + TodoApi 接口 + 再导出，实现见 ./todoService.impl.ts。

import type {
    Todo,
    CreateTodoDTO,
    UpdateTodoDTO
} from '../../bindings/SilverRoom/internal/model'

/** TODO 接口（对应后端 TodoService） */
export interface TodoApi {
    /** 列出全部 TODO */
    getAll(): Promise<Todo[]>

    /** 按 ID 取一条 TODO */
    getByID(id: number): Promise<Todo>

    /** 创建 TODO */
    create(dto: CreateTodoDTO): Promise<Todo>

    /** 更新 TODO */
    update(id: number, dto: UpdateTodoDTO): Promise<Todo>

    /** 删除一条 TODO */
    delete(id: number): Promise<void>

    /** 批量删除（一次 SQL）。后端对空数组直接返回，这里也做一次短路。 */
    deleteMany(ids: number[]): Promise<void>

    /** 按 ids 顺序重写自定义排序（后端写入 sort_order = 0,1,2...）。 */
    reorder(ids: number[]): Promise<void>
}

export { todoApi } from './todoService.impl'
