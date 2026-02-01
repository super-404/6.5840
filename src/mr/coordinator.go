package mr

import (
	"fmt"
	"log"
	"net"
	"net/http"
	"net/rpc"
	"os"
	"sync"
	"time"
)

type MapTask struct {
	FileName   string
	Status     string // "pending", "assigned", "completed"
	AssignedTo int    // worker ID
	AssignedAt time.Time
}

type ReduceTask struct {
	TaskNum    int
	Status     string // "pending", "assigned", "completed"
	AssignedTo int    // worker ID
	AssignedAt time.Time
}
type Coordinator struct {
	// Your definitions here.
	mu             sync.Mutex // 保护并发访问
	nReduce        int
	mapTaskCount   int // Map 任务总数
	mapEndCount    int // 已完成的 Map 任务数
	reduceEndCount int // 已完成的 Reduce 任务数
	phase          int // 0: Map, 1: Reduce, 2: Done
	// Map 任务管理
	mapTasks map[string]*MapTask // key: 文件名, value: 任务信息

	// Reduce 任务管理
	reduceTasks map[int]*ReduceTask // key: reduce task num, value: 任务信息
}

func (c *Coordinator) TaskDone(taskArgs *TaskArgs, reply *TaskReply) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if taskArgs.TaskType == "Map" {
		// 查找对应的 Map 任务：通过 workerId 查找 assigned 状态的任务
		// 注意：对于 Map 任务，TaskNum 就是 workerId（mapTaskNum）
		var foundTask *MapTask
		var fileName string
		for file, task := range c.mapTasks {
			if task.AssignedTo == taskArgs.WorkerId && task.Status == "assigned" {
				foundTask = task
				fileName = file
				break
			}
		}
		if foundTask == nil {
			// 任务不存在或已被其他 worker 完成/重新分配，忽略（幂等性）
			return nil
		}
		// 验证所有应该存在的中间文件是否存在且完整
		// 如果 worker 完成了任务，所有应该存在的文件都应该存在
		// 注意：如果某个 reduce task 没有数据，对应的文件可能不存在，这是正常的
		// 但为了确保 worker 完成了所有应该做的工作，我们要求至少有一个文件存在
		// 并且检查所有存在的文件都是完整的（可以正常打开和读取）
		// hasAnyFile := false
		// for i := 0; i < c.nReduce; i++ {
		// 	intermediateFile := fmt.Sprintf("mr-%d-%d", taskArgs.WorkerId, i)
		// 	if _, err := os.Stat(intermediateFile); err == nil {
		// 		hasAnyFile = true
		// 		// 文件存在，尝试打开验证完整性
		// 		file, err := os.Open(intermediateFile)
		// 		if err != nil {
		// 			fmt.Printf("[Coordinator] ⚠️ Map 任务中间文件无法打开: worker %d, file %s, 错误: %v\n",
		// 				taskArgs.WorkerId, intermediateFile, err)
		// 			return nil
		// 		}
		// 		file.Close()
		// 	}
		// }
		// if !hasAnyFile {
		// 	// 没有任何中间文件，可能是 worker 崩溃了或没有数据，不标记为完成
		// 	fmt.Printf("[Coordinator] ⚠️ Map 任务没有任何中间文件，拒绝标记为完成: worker %d, file %s\n",
		// 		taskArgs.WorkerId, fileName)
		// 	return nil
		// }
		// 所有文件存在，标记任务为完成
		foundTask.Status = "completed"
		c.mapEndCount++
		fmt.Printf("[Coordinator] Map 任务完成: worker %d, file %s (进度: %d/%d)\n",
			taskArgs.WorkerId, fileName, c.mapEndCount, c.mapTaskCount)
		// 检查是否所有 Map 任务完成，切换到 Reduce 阶段
		if c.mapEndCount == c.mapTaskCount {
			c.phase = 1
			fmt.Printf("[Coordinator] ✅ 所有 Map 任务完成 (%d/%d)，切换到 Reduce 阶段\n",
				c.mapEndCount, c.mapTaskCount)
		}
	} else if taskArgs.TaskType == "Reduce" {
		// 查找对应的 Reduce 任务
		task, ok := c.reduceTasks[taskArgs.TaskNum]
		if !ok {
			return nil
		}
		if task.Status != "assigned" || task.AssignedTo != taskArgs.WorkerId {
			// 任务状态不正确，可能是重复报告或任务已被重新分配（幂等性）
			return nil
		}
		// 标记任务为完成
		task.Status = "completed"
		c.reduceEndCount++
		fmt.Printf("[Coordinator] Reduce 任务完成: worker %d, task %d (进度: %d/%d)\n",
			taskArgs.WorkerId, taskArgs.TaskNum, c.reduceEndCount, c.nReduce)
		// 检查是否所有 Reduce 任务完成
		if c.reduceEndCount == c.nReduce {
			c.phase = 2
			fmt.Printf("[Coordinator] ✅ 所有 Reduce 任务完成 (%d/%d)，工作完成\n",
				c.reduceEndCount, c.nReduce)
		}
	}
	return nil
}

// start a thread that listens for RPCs from worker.go
func (c *Coordinator) server() {
	rpc.Register(c)
	rpc.HandleHTTP()
	//l, e := net.Listen("tcp", ":1234")
	sockname := coordinatorSock()
	os.Remove(sockname)
	l, e := net.Listen("unix", sockname)
	if e != nil {
		log.Fatal("listen error:", e)
	}
	go http.Serve(l, nil)
}

// main/mrcoordinator.go calls Done() periodically to find out
// if the entire job has finished.
func (c *Coordinator) Done() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.phase == 2 // Phase = Done
}
func (c *Coordinator) assignMapTask(taskArgs *TaskArgs, reply *TaskReply) error {
	// 查找一个 pending 状态的 Map 任务
	var task *MapTask
	var fileName string
	for file, t := range c.mapTasks {
		if t.Status == "pending" {
			task = t
			fileName = file
			break
		}
	}

	if task == nil {
		// 没有更多 Map 任务
		reply.TaskType = "Wait"
		fmt.Printf("[Coordinator] Map 任务已全部分配完成，等待 worker 完成 (已完成: %d/%d)\n", c.mapEndCount, c.mapTaskCount)
		return nil
	}

	// 分配任务
	task.Status = "assigned"
	task.AssignedTo = taskArgs.WorkerId
	task.AssignedAt = time.Now()

	reply.TaskType = "Map"
	reply.FileName = fileName
	reply.TaskNum = taskArgs.WorkerId
	reply.NReduce = c.nReduce
	fmt.Printf("[Coordinator] 分配 Map 任务: worker %d, file %s (剩余: %d, 已完成: %d/%d)\n",
		taskArgs.WorkerId, fileName, c.getPendingMapTaskCount(), c.mapEndCount, c.mapTaskCount)
	return nil
}

func (c *Coordinator) assignReduceTask(taskArgs *TaskArgs, reply *TaskReply) error {
	// 查找一个 pending 状态的 Reduce 任务
	var task *ReduceTask
	var taskNum int = -1
	for num, t := range c.reduceTasks {
		if t.Status == "pending" {
			task = t
			taskNum = num
			break
		}
	}

	if task == nil {
		// 没有更多 Reduce 任务
		reply.TaskType = "Wait"
		fmt.Printf("[Coordinator] Reduce 任务已全部分配完成，等待 worker 完成 (已完成: %d/%d)\n", c.reduceEndCount, c.nReduce)
		return nil
	}

	// 分配任务
	task.Status = "assigned"
	task.AssignedTo = taskArgs.WorkerId
	task.AssignedAt = time.Now()

	reply.TaskType = "Reduce"
	reply.TaskNum = taskNum
	reply.NReduce = c.nReduce
	remaining := c.nReduce - c.reduceEndCount
	fmt.Printf("[Coordinator] 分配 Reduce 任务: worker %d, task %d (剩余: %d, 已完成: %d/%d)\n",
		taskArgs.WorkerId, taskNum, remaining-1, c.reduceEndCount, c.nReduce)
	return nil
}

func (c *Coordinator) AssignTask(taskArgs *TaskArgs, reply *TaskReply) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	switch c.phase {
	case 0:
		// Map 阶段
		if c.getPendingMapTaskCount() > 0 {
			// 还有 Map 任务，分配一个
			return c.assignMapTask(taskArgs, reply)
		}
		// 没有更多 Map 任务，等待所有 Map 完成
		if c.mapEndCount == c.mapTaskCount {
			c.phase = 1
			fmt.Printf("所有 Map 任务完成，切换到 Reduce 阶段\n")
			// 继续分配 Reduce 任务
			if c.getPendingReduceTaskCount() > 0 {
				return c.assignReduceTask(taskArgs, reply)
			}
		} else {
			reply.TaskType = "Wait"
			return nil
		}
	case 1:
		// Reduce 阶段
		if c.getPendingReduceTaskCount() > 0 {
			return c.assignReduceTask(taskArgs, reply)
		}
		// 没有更多 pending 任务，检查是否所有任务都完成了
		if c.reduceEndCount == c.nReduce {
			// 所有 Reduce 任务已完成
			c.phase = 2
			fmt.Printf("[Coordinator] ✅ 所有 Reduce 任务完成 (%d/%d)，工作完成\n",
				c.reduceEndCount, c.nReduce)
			reply.TaskType = "Exit"
			return nil
		}
		// 还有任务正在处理中（assigned 状态），等待完成
		fmt.Printf("[Coordinator] Reduce 任务已全部分配完成，等待 worker 完成 (已完成: %d/%d)\n",
			c.reduceEndCount, c.nReduce)
		reply.TaskType = "Wait"
		return nil
	default:
		// Phase = Done
		reply.TaskType = "Exit"
		return nil
	}
	return nil
}

// 获取 pending 状态的 Map 任务数量
func (c *Coordinator) getPendingMapTaskCount() int {
	count := 0
	for _, task := range c.mapTasks {
		if task.Status == "pending" {
			count++
		}
	}
	return count
}

// 获取 pending 状态的 Reduce 任务数量
func (c *Coordinator) getPendingReduceTaskCount() int {
	count := 0
	for _, task := range c.reduceTasks {
		if task.Status == "pending" {
			count++
		}
	}
	return count
}

// 超时检测：定期检查任务是否超时，如果超时则重新分配
func (c *Coordinator) checkTimeouts() {
	const mapTasktimeout = 20 * time.Second
	const reduceTasktimeout = 10 * time.Second // Reduce 任务超时时间，需要大于 early_exit.go 中的最大睡眠时间（3秒）
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		<-ticker.C
		c.mu.Lock()

		// 检查 Map 任务超时
		for fileName, task := range c.mapTasks {
			if task.Status == "assigned" {
				if !task.AssignedAt.IsZero() && time.Since(task.AssignedAt) > mapTasktimeout {
					fmt.Printf("[Coordinator] ⚠️ Map 任务超时: file %s, worker %d, 重新分配\n",
						fileName, task.AssignedTo)
					task.Status = "pending"
					task.AssignedTo = -1
					task.AssignedAt = time.Time{}

				}
			}
		}
		// 检查 Reduce 任务超时
		for taskNum, task := range c.reduceTasks {
			if task.Status == "assigned" {
				if !task.AssignedAt.IsZero() && time.Since(task.AssignedAt) > reduceTasktimeout {
					fmt.Printf("[Coordinator] ⚠️ Reduce 任务超时: task %d, worker %d, 重新分配\n",
						taskNum, task.AssignedTo)
					task.Status = "pending"
					task.AssignedTo = -1
					task.AssignedAt = time.Time{}
				}
			}
		}
		c.mu.Unlock()
	}
}

// 清理 Map 任务的不完整中间文件
// mapTaskNum 是 workerId（因为当前实现中 Map 任务的 TaskNum 就是 workerId）
// func (c *Coordinator) cleanupMapTaskFiles(fileName string, mapTaskNum int) {
// 	for i := 0; i < c.nReduce; i++ {
// 		intermediateFile := fmt.Sprintf("mr-%d-%d", mapTaskNum, i)
// 		err := os.Remove(intermediateFile)
// 		if err == nil {
// 			fmt.Printf("[Coordinator] 清理中间文件: %s\n", intermediateFile)
// 		}
// 	}
// }

// // 清理 Reduce 任务的不完整输出文件
// func (c *Coordinator) cleanupReduceTaskFiles(reduceTaskNum int) {
// 	outputFile := fmt.Sprintf("mr-out-%d", reduceTaskNum)
// 	err := os.Remove(outputFile)
// 	if err == nil {
// 		fmt.Printf("[Coordinator] 清理输出文件: %s\n", outputFile)
// 	}
// }

// create a Coordinator.
// main/mrcoordinator.go calls this function.
// nReduce is the number of reduce tasks to use.
func MakeCoordinator(files []string, nReduce int) *Coordinator {
	c := Coordinator{}
	c.nReduce = nReduce
	c.phase = 0 // Phase = Map
	// c.fileList.list = list.New() // 初始化 SafeList 的 list 字段
	c.mapTasks = make(map[string]*MapTask)
	c.reduceTasks = make(map[int]*ReduceTask)

	fmt.Println("Coordinator started")
	if len(files) == 0 {
		fmt.Println("No files to process")
		c.mapTaskCount = 0
		// 初始化 Reduce 任务
		for i := 0; i < nReduce; i++ {
			c.reduceTasks[i] = &ReduceTask{
				TaskNum:    i,
				Status:     "pending",
				AssignedTo: -1,
				AssignedAt: time.Time{},
			}
		}
		c.server()
		go c.checkTimeouts() // 启动超时检测
		return &c
	}

	// 初始化 Map 任务
	for _, file := range files {
		fmt.Println("File: ", file)
		c.mapTasks[file] = &MapTask{
			FileName:   file,
			Status:     "pending",
			AssignedTo: -1,
			AssignedAt: time.Time{},
		}
	}
	// 初始化 Reduce 任务
	for i := 0; i < nReduce; i++ {
		c.reduceTasks[i] = &ReduceTask{
			TaskNum:    i,
			Status:     "pending",
			AssignedTo: -1,
			AssignedAt: time.Time{},
		}
	}
	c.mapTaskCount = len(files) // Map 任务总数 = 文件数

	fmt.Printf("初始化完成: %d 个 Map 任务, %d 个 Reduce 任务, Phase = Map\n", c.mapTaskCount, c.nReduce)

	c.server()
	go c.checkTimeouts() // 启动超时检测
	return &c
}
