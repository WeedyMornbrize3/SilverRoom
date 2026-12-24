// frontend/src/services/todoService.impl.ts
// 实现文件：声明见 ./todoService.ts。
// TODO 前端封装，对应后端 TodoService：列表 / 创建 / 更新 / 删除 / 排序；不再有 toggleComplete / getStats（后端接口仍在，只是前端不用了）。

import { TodoService } from '../../bindings/SilverRoom/internal/service'
import type {
    Todo,
    CreateTodoDTO,
    UpdateTodoDTO
} from '../../bindings/SilverRoom/internal/model'
import type { TodoApi } from './todoService'
import { emitHostEvent } from '../extensions/plugin/events'

// 辅助函数：确保返回值不为 null
function ensure<T>(value: T | null, message: string): T {
    if (value === null || value === undefined) {
        throw new Error(message)
    }
    return value
}

export const todoApi: TodoApi = {
    async getAll(): Promise<Todo[]> {
        return (await TodoService.GetAll()) ?? []
    },

    async getByID(id: number): Promise<Todo> {
        return ensure(await TodoService.GetByID(id), `TODO ${id} 不存在`)
    },

    async create(dto: CreateTodoDTO): Promise<Todo> {
        const todo = ensure(await TodoService.Create(dto), '创建 TODO 失败')
        emitHostEvent('todo.changed', { ids: [todo.id] })
        return todo
    },

    async update(id: number, dto: UpdateTodoDTO): Promise<Todo> {
        const todo = ensure(await TodoService.Update(id, dto), `更新 TODO ${id} 失败`)
        emitHostEvent('todo.changed', { ids: [id] })
        return todo
    },

    async delete(id: number): Promise<void> {
        await TodoService.Delete(id)
        emitHostEvent('todo.changed', { ids: [id] })
    },

    /** 批量删除（一次 SQL）。后端对空数组直接返回，这里也做一次短路。 */
    async deleteMany(ids: number[]): Promise<void> {
        if (ids.length === 0) return
        await TodoService.DeleteByIDs(ids)
        emitHostEvent('todo.changed', { ids })
    },

    /**
     * 按 ids 顺序重写自定义排序（后端写入 sort_order = 0,1,2...）。
     * ids 是完整的全局顺序（筛选状态下的局部顺序由 TodoList 映射回全局后传入）。
     */
    async reorder(ids: number[]): Promise<void> {
        if (ids.length === 0) return
        await TodoService.Reorder(ids)
        emitHostEvent('todo.changed', { ids })
    },
}
