package kvsrv

import (
	"6.5840/kvsrv1/rpc"
	kvtest "6.5840/kvtest1"
	tester "6.5840/tester1"
)

type Clerk struct {
	clnt   *tester.Clnt
	server string
}

func MakeClerk(clnt *tester.Clnt, server string) kvtest.IKVClerk {
	ck := &Clerk{clnt: clnt, server: server}
	// You may add code here.
	return ck
}

// Get fetches the current value and version for a key.  It returns
// ErrNoKey if the key does not exist. It keeps trying forever in the
// face of all other errors.
//
// You can send an RPC with code like this:
// ok := ck.clnt.Call(ck.server, "KVServer.Get", &args, &reply)
//
// The types of args and reply (including whether they are pointers)
// must match the declared types of the RPC handler function's
// arguments. Additionally, reply must be passed as a pointer.
func (ck *Clerk) Get(key string) (string, rpc.Tversion, rpc.Err) {
	args := rpc.GetArgs{Key: key}
	for {
		reply := rpc.GetReply{} // 每次循环创建新的 reply，避免重用变量
		ok := ck.clnt.Call(ck.server, "KVServer.Get", &args, &reply)
		if !ok {
			// RPC 调用失败，继续重试
			continue
		}
		// RPC 调用成功，检查回复
		if reply.Err == rpc.ErrNoKey {
			// key 不存在，返回错误
			return "", 0, rpc.ErrNoKey
		}
		if reply.Err == rpc.OK {
			// 成功，返回结果
			return reply.Value, reply.Version, reply.Err
		}
		// 其他错误，继续重试
	}
}

// Put updates key with value only if the version in the
// request matches the version of the key at the server.  If the
// versions numbers don't match, the server should return
// ErrVersion.  If Put receives an ErrVersion on its first RPC, Put
// should return ErrVersion, since the Put was definitely not
// performed at the server. If the server returns ErrVersion on a
// resend RPC, then Put must return ErrMaybe to the application, since
// its earlier RPC might have been processed by the server successfully
// but the response was lost, and the Clerk doesn't know if
// the Put was performed or not.
//
// You can send an RPC with code like this:
// ok := ck.clnt.Call(ck.server, "KVServer.Put", &args, &reply)
//
// The types of args and reply (including whether they are pointers)
// must match the declared types of the RPC handler function's
// arguments. Additionally, reply must be passed as a pointer.
func (ck *Clerk) Put(key, value string, version rpc.Tversion) rpc.Err {
	args := rpc.PutArgs{Key: key, Value: value, Version: version}
	isFirstCall := true
	hasSentRequest := false
	for {
		reply := rpc.PutReply{} // 每次循环创建新的 reply，避免重用变量
		ok := ck.clnt.Call(ck.server, "KVServer.Put", &args, &reply)
		if !ok {
			// RPC 调用失败，继续重试（不改变 isFirstCall，因为不知道服务器是否收到）
			hasSentRequest = true
			continue
		}

		// RPC 调用成功，收到服务器回复
		// 第一次成功收到回复后，后续都是重试
		wasFirstCall := isFirstCall
		isFirstCall = false

		// 检查回复
		switch reply.Err {
		case rpc.OK:
			// 成功，直接返回
			return rpc.OK
		case rpc.ErrNoKey:
			// key 不存在，返回错误
			return rpc.ErrNoKey
		case rpc.ErrVersion:
			// 版本不匹配
			if wasFirstCall && !hasSentRequest {
				// 第一次调用返回 ErrVersion，确定没有执行
				return rpc.ErrVersion
			}
			// 重试时返回 ErrVersion，不确定之前的请求是否成功
			return rpc.ErrMaybe
		default:
			// 其他错误，继续重试
			continue
		}
	}
}
