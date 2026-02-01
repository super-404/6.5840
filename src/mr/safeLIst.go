package mr

import (
	"container/list"
	"sync"
)

// 并发安全链表封装
type SafeList[T any] struct {
	mu   sync.RWMutex
	list *(list.List)
}

func (sl SafeList[T]) Len() int {
	sl.mu.RLock()
	defer sl.mu.RUnlock()
	return sl.list.Len()
}

func NewSafeList[T any]() *SafeList[T] {
	return &SafeList[T]{list: list.New()}
}

// 在尾部插入元素
func (sl *SafeList[T]) PushBack(value T) *list.Element {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	return sl.list.PushBack(value)
}

// 获取头部元素
func (sl *SafeList[T]) Front() *list.Element {
	sl.mu.RLock()
	defer sl.mu.RUnlock()
	return sl.list.Front()
}

// 删除指定元素
func (sl *SafeList[T]) Remove(e *list.Element) T {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	// 注意：list.List.Remove 返回被删除元素的值，类型为 interface{}
	return sl.list.Remove(e).(T)
}

// 在 SafeList 中添加
func (sl *SafeList[T]) PopFront() (T, bool) {
	sl.mu.Lock()
	defer sl.mu.Unlock()
	e := sl.list.Front()
	if e == nil {
		var zero T
		return zero, false
	}
	return sl.list.Remove(e).(T), true
}

// 遍历链表（在遍历过程中，链表被读锁保护）
func (sl *SafeList[T]) Range(f func(value T) bool) {
	sl.mu.RLock()
	defer sl.mu.RUnlock()
	for e := sl.list.Front(); e != nil; e = e.Next() {
		// 如果回调函数返回false，则停止遍历
		if !f(e.Value.(T)) {
			break
		}
	}
}
