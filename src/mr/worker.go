package mr

import (
	"bufio"
	"fmt"
	"hash/fnv"
	"log"
	"net/rpc"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Map functions return a slice of KeyValue.
type KeyValue struct {
	Key   string
	Value string
}

// use ihash(key) % NReduce to choose the reduce
// task number for each KeyValue emitted by Map.
func ihash(key string) int {
	h := fnv.New32a()
	h.Write([]byte(key))
	return int(h.Sum32() & 0x7fffffff)
}

var workerId = os.Getpid()

// main/mrworker.go calls this function.
func Worker(mapf func(string, string) []KeyValue,
	reducef func(string, []string) string) {
	// Your worker implementation here.
	fmt.Println("Worker started, workerId:", workerId)

	for {
		// ② worker 启动 -> RPC: 给我一个任务
		taskReply := TaskReply{}
		ok := call("Coordinator.AssignTask", &TaskArgs{WorkerId: workerId}, &taskReply)

		if !ok {
			// RPC 失败，coordinator 可能已退出
			fmt.Println("Coordinator exited, worker exiting")
			break
		}

		// ③ coordinator 分配任务
		if taskReply.TaskType == "Map" {
			// ④ worker 执行 Map
			fmt.Printf("[Worker %d] 收到 Map 任务: file=%s, taskNum=%d\n",
				workerId, taskReply.FileName, taskReply.TaskNum)
			doMapTask(taskReply, mapf)
		} else if taskReply.TaskType == "Reduce" {
			// ⑥ worker 执行 Reduce
			fmt.Printf("[Worker %d] 收到 Reduce 任务: taskNum=%d\n",
				workerId, taskReply.TaskNum)
			doReduceTask(taskReply, reducef)
		} else if taskReply.TaskType == "Wait" {
			// 等待新任务 - worker 应该持续等待，直到 coordinator 返回 "Exit"
			// 不要自动退出，因为任务可能还在进行中
			time.Sleep(100 * time.Millisecond)
		} else if taskReply.TaskType == "Exit" {
			// ⑦ coordinator Done() 返回 true -> worker 退出
			fmt.Printf("[Worker %d] 所有任务完成，退出\n", workerId)
			break
		}
	}
}

// ④ worker 执行 Map（核心）
func doMapTask(taskReply TaskReply, mapf func(string, string) []KeyValue) {
	startTime := time.Now() // 记录开始时间
	file := taskReply.FileName
	mapTaskNum := taskReply.TaskNum
	nReduce := taskReply.NReduce

	fmt.Printf("[Worker %d] 开始处理 Map 任务: 读取文件 %s\n", workerId, file)

	// 读取文件内容
	contents, err := os.ReadFile(file)
	if err != nil {
		log.Printf("[Worker %d] 读取文件失败 %s: %v", workerId, file, err)
		return
	}

	fileSize := len(contents)
	fmt.Printf("[Worker %d] 文件读取完成: %s (大小: %d 字节)\n", workerId, file, fileSize)

	// ⭐ 这里才是真正的 Map
	fmt.Printf("[Worker %d] 调用 Map 函数处理文件: %s\n", workerId, file)
	kva := mapf(file, string(contents))
	fmt.Printf("[Worker %d] Map 函数返回 %d 个 key-value 对\n", workerId, len(kva))

	// 写 mr-X-Y 中间文件（X 是 map task num，Y 是 reduce task num）
	fmt.Printf("[Worker %d] 开始写入中间文件 (mapTaskNum=%d, nReduce=%d)\n",
		workerId, mapTaskNum, nReduce)
	fileCount := make(map[int]int) // 统计每个 reduce task 的文件数

	for _, kv := range kva {
		reduceTaskNum := ihash(kv.Key) % nReduce
		intermediateFile := fmt.Sprintf("mr-%d-%d", mapTaskNum, reduceTaskNum)
		fileCount[reduceTaskNum]++

		// 使用追加模式打开文件（如果文件不存在则创建）
		ofile, err := os.OpenFile(intermediateFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Printf("[Worker %d] open file error: %v", workerId, err)
			continue
		}
		fmt.Fprintf(ofile, "%s %s\n", kv.Key, kv.Value)
		ofile.Close()
	}

	fmt.Printf("[Worker %d] 中间文件写入完成: 共写入 %d 个 key-value 对，分布到 %d 个 reduce task\n",
		workerId, len(kva), len(fileCount))

	// RPC 告诉 coordinator：Map 完成
	doneReply := TaskReply{}
	call("Coordinator.TaskDone", &TaskArgs{
		WorkerId: workerId,
		TaskType: "Map",
		TaskNum:  mapTaskNum,
	}, &doneReply)

	elapsed := time.Since(startTime)
	fmt.Printf("[Worker %d] ✅ Map 任务完成: taskNum=%d, file=%s, 耗时=%v (%.2f秒)\n",
		workerId, mapTaskNum, file, elapsed, elapsed.Seconds())
}

// ⑥ worker 执行 Reduce
func doReduceTask(taskReply TaskReply, reducef func(string, []string) string) {
	startTime := time.Now() // 记录开始时间
	reduceTaskNum := taskReply.TaskNum

	fmt.Printf("[Worker %d] 开始处理 Reduce 任务 %d: 读取中间文件\n", workerId, reduceTaskNum)

	// 读取所有 mr-X-Y（Y 是当前的 reduce task num）
	intermediate := []KeyValue{}
	filesRead := 0

	// 通过文件系统查找所有匹配的中间文件，而不是假设 map task num 的范围
	// 查找所有 mr-*-Y 格式的文件
	pattern := fmt.Sprintf("mr-*-%d", reduceTaskNum)
	matches, err := filepath.Glob(pattern)
	if err != nil {
		log.Printf("[Worker %d] 查找中间文件失败: %v", workerId, err)
	} else {
		for _, intermediateFile := range matches {
			// 验证文件名格式：mr-X-Y（排除 mr-out-Y）
			baseName := filepath.Base(intermediateFile)
			if strings.HasPrefix(baseName, "mr-out-") {
				continue // 跳过输出文件
			}
			parts := strings.Split(baseName, "-")
			if len(parts) != 3 || parts[0] != "mr" {
				continue
			}

			file, err := os.Open(intermediateFile)
			if err != nil {
				log.Printf("[Worker %d] 打开中间文件失败 %s: %v", workerId, intermediateFile, err)
				continue
			}
			filesRead++

			// 读取文件内容
			scanner := bufio.NewScanner(file)
			kvCount := 0
			for scanner.Scan() {
				var key, value string
				fmt.Sscanf(scanner.Text(), "%s %s", &key, &value)
				intermediate = append(intermediate, KeyValue{key, value})
				kvCount++
			}
			file.Close()
			fmt.Printf("[Worker %d] 读取中间文件: %s (%d 个 key-value 对)\n",
				workerId, intermediateFile, kvCount)
		}
	}

	fmt.Printf("[Worker %d] 中间文件读取完成: 共读取 %d 个文件, %d 个 key-value 对\n",
		workerId, filesRead, len(intermediate))

	// 排序
	fmt.Printf("[Worker %d] 对 %d 个 key-value 对进行排序...\n", workerId, len(intermediate))
	sort.Sort(ByKey(intermediate))
	fmt.Printf("[Worker %d] 排序完成\n", workerId)

	// 在生成文件之前，先向 coordinator 询问任务状态
	// 如果任务已经被重新分配，不应该生成文件
	// statusReply := CheckTaskStatusReply{}
	// ok := call("Coordinator.CheckTaskStatus", &CheckTaskStatusArgs{
	// 	WorkerId: workerId,
	// 	TaskType: "Reduce",
	// 	TaskNum:  reduceTaskNum,
	// }, &statusReply)
	// if !ok || !statusReply.IsValid {
	// 	fmt.Printf("[Worker %d] ⚠️ 任务状态无效，任务可能已被重新分配，停止处理\n", workerId)
	// 	return
	// }

	// 调用 reducef 并写 mr-out-Y
	outputFile := fmt.Sprintf("mr-out-%d", reduceTaskNum)
	fmt.Printf("[Worker %d] 开始写入输出文件: %s\n", workerId, outputFile)
	ofile, err := os.Create(outputFile)
	if err != nil {
		log.Printf("[Worker %d] create output file error: %v", workerId, err)
		return
	}
	defer ofile.Close()

	uniqueKeys := 0
	i := 0
	for i < len(intermediate) {
		j := i + 1
		for j < len(intermediate) && intermediate[j].Key == intermediate[i].Key {
			j++
		}

		// 收集相同 key 的所有 values
		values := []string{}
		for k := i; k < j; k++ {
			values = append(values, intermediate[k].Value)
		}

		// ⭐ 这里才是真正的 Reduce
		output := reducef(intermediate[i].Key, values)
		uniqueKeys++

		// 写 mr-out-Y
		fmt.Fprintf(ofile, "%v %v\n", intermediate[i].Key, output)

		i = j
	}

	fmt.Printf("[Worker %d] 输出文件写入完成: %s (共 %d 个不同的 key)\n",
		workerId, outputFile, uniqueKeys)

	// RPC 告诉 coordinator：Reduce 完成
	doneReply := TaskReply{}
	call("Coordinator.TaskDone", &TaskArgs{
		WorkerId: workerId,
		TaskType: "Reduce",
		TaskNum:  reduceTaskNum,
	}, &doneReply)

	elapsed := time.Since(startTime)
	fmt.Printf("[Worker %d] ✅ Reduce 任务完成: taskNum=%d, 耗时=%v (%.2f秒)\n",
		workerId, reduceTaskNum, elapsed, elapsed.Seconds())
}

// 用于排序 KeyValue
type ByKey []KeyValue

func (a ByKey) Len() int           { return len(a) }
func (a ByKey) Swap(i, j int)      { a[i], a[j] = a[j], a[i] }
func (a ByKey) Less(i, j int) bool { return a[i].Key < a[j].Key }

// send an RPC request to the coordinator, wait for the response.
// usually returns true.
// returns false if something goes wrong.
func call(rpcname string, args interface{}, reply interface{}) bool {
	// c, err := rpc.DialHTTP("tcp", "127.0.0.1"+":1234")
	sockname := coordinatorSock()
	c, err := rpc.DialHTTP("unix", sockname)
	if err != nil {
		log.Fatal("dialing:", err)
	}
	defer c.Close()

	err = c.Call(rpcname, args, reply)
	if err == nil {
		return true
	}

	fmt.Println(err)
	return false
}
