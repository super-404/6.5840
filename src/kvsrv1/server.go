package kvsrv

import (
	"log"
	"sync"

	"6.5840/kvsrv1/rpc"
	"6.5840/labrpc"
	tester "6.5840/tester1"
)

const Debug = false

func DPrintf(format string, a ...interface{}) (n int, err error) {
	if Debug {
		log.Printf(format, a...)
	}
	return
}

type KVServer struct {
	mu sync.Mutex
	// Your definitions here.
	kv map[string]Kv
}
type Kv struct {
	value   string
	version rpc.Tversion
}

func MakeKVServer() *KVServer {
	kv := &KVServer{}
	kv.kv = make(map[string]Kv)
	return kv
}

// Get returns the value and version for args.Key, if args.Key
// exists. Otherwise, Get returns ErrNoKey.
func (kv *KVServer) Get(args *rpc.GetArgs, reply *rpc.GetReply) {
	// Your code here.
	kv.mu.Lock()
	defer kv.mu.Unlock()
	if _, ok := kv.kv[args.Key]; !ok {
		reply.Err = rpc.ErrNoKey
		return
	}
	reply.Value = kv.kv[args.Key].value
	reply.Version = rpc.Tversion(kv.kv[args.Key].version)
	reply.Err = rpc.OK
}

// Update the value for a key if args.Version matches the version of
// the key on the server. If versions don't match, return ErrVersion.
// If the key doesn't exist, Put installs the value if the
// args.Version is 0, and returns ErrNoKey otherwise.
func (kv *KVServer) Put(args *rpc.PutArgs, reply *rpc.PutReply) {
	kv.mu.Lock()
	defer kv.mu.Unlock()

	v, exists := kv.kv[args.Key]

	// 如果 key 不存在
	if !exists {
		if args.Version != 0 {
			reply.Err = rpc.ErrNoKey
			return
		}
		// Version 为 0，创建新 key
		kv.kv[args.Key] = Kv{value: args.Value, version: args.Version + 1}
		reply.Err = rpc.OK
		return
	}

	// key 已存在，检查版本是否匹配
	if args.Version != v.version {
		reply.Err = rpc.ErrVersion
		return
	}

	// 版本匹配，更新值
	kv.kv[args.Key] = Kv{value: args.Value, version: v.version + 1}
	reply.Err = rpc.OK
}

// You can ignore Kill() for this lab
func (kv *KVServer) Kill() {
}

// You can ignore all arguments; they are for replicated KVservers
func StartKVServer(ends []*labrpc.ClientEnd, gid tester.Tgid, srv int, persister *tester.Persister) []tester.IService {
	kv := MakeKVServer()
	return []tester.IService{kv}
}
