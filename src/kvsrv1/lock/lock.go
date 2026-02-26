package lock

import (
	"log"
	"os"
    "math/rand"
    "time"
	"6.5840/kvsrv1/rpc"
	kvtest "6.5840/kvtest1"
)

var logger *log.Logger

func init() {
	// 打开或创建日志文件
	logFile, err := os.OpenFile("lock.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		// 如果无法创建日志文件，使用标准错误输出
		logger = log.New(os.Stderr, "", log.LstdFlags)
		logger.Printf("Failed to open log file: %v, using stderr", err)
		return
	}
	// 创建自定义 logger，只输出到文件
	logger = log.New(logFile, "", log.LstdFlags)
}

type Lock struct {
	// IKVClerk is a go interface for k/v clerks: the interface hides
	// the specific Clerk type of ck but promises that ck supports
	// Put and Get.  The tester passes the clerk in when calling
	// MakeLock().
	ck kvtest.IKVClerk
	// You may add code here
	lockname string
	id       string
}
func init() {
    rand.Seed(time.Now().UnixNano())
}

// 基本随机字符串
func RandomString(n int) string {
    const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
    b := make([]byte, n)
    for i := range b {
        b[i] = letters[rand.Intn(len(letters))]
    }
    return string(b)
}


func MakeLock(ck kvtest.IKVClerk, l string) *Lock {
	return &Lock{ck: ck, lockname: l, id: RandomString(10)}
}

func (lk *Lock) Acquire() {
	for {
		value, version, _ := lk.ck.Get(lk.lockname)
		if(value!=""&&value!=lk.id){
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if lk.ck.Put(lk.lockname, lk.id, version) == rpc.OK {
			return
		}
	}
}

func (lk *Lock) Release() {
	for {
		value, version, _ := lk.ck.Get(lk.lockname)
		
		if value!="" && value != lk.id {
			time.Sleep(100 * time.Millisecond)
			continue
		}
	
		if lk.ck.Put(lk.lockname, "", version) == rpc.OK {
			return
		}
	}
}
