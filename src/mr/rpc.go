package mr

//
// RPC definitions.
//
// remember to capitalize all names.
//

import (
	"os"
	"strconv"
)

//
// example to show how to declare the arguments
// and reply for an RPC.
//

type ExampleArgs struct {
	X int
}

type ExampleReply struct {
	Y int
}
type TaskArgs struct {
	WorkerId int
	TaskType string // "Map" or "Reduce" - 用于 TaskDone
	TaskNum  int    // Map/Reduce 任务编号 - 用于 TaskDone
}
type TaskReply struct {
	TaskType string // "Map" or "Reduce" or "Wait" or "Exit"
	FileName string // 只在 Map 任务时有
	TaskNum  int    // Map/Reduce 任务编号
	NReduce  int    // 总 Reduce 数量
}

// CheckTaskStatusArgs 用于检查任务状态
type CheckTaskStatusArgs struct {
	WorkerId int
	TaskType string // "Map" or "Reduce"
	TaskNum  int    // Map/Reduce 任务编号
	FileName string // Map 任务的文件名（可选）
}

// CheckTaskStatusReply 返回任务状态
type CheckTaskStatusReply struct {
	IsValid bool // true 表示任务仍然有效，worker 可以继续处理
}

// Add your RPC definitions here.

// Cook up a unique-ish UNIX-domain socket name
// in /var/tmp, for the coordinator.
// Can't use the current directory since
// Athena AFS doesn't support UNIX-domain sockets.
func coordinatorSock() string {
	s := "/var/tmp/5840-mr-"
	s += strconv.Itoa(os.Getuid())
	return s
}
