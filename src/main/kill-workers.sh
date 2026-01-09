#!/bin/bash

# 杀掉所有 mrworker 和 mrcoordinator 进程

echo "正在查找 mrworker 和 mrcoordinator 进程..."

# 查找并显示进程
pids=$(pgrep -f "mrworker|mrcoordinator" 2>/dev/null)

if [ -z "$pids" ]; then
    echo "没有找到运行中的 mrworker 或 mrcoordinator 进程"
    exit 0
fi

echo "找到以下进程："
ps -p $pids -o pid,command 2>/dev/null || echo "$pids"

# 询问确认
read -p "是否要终止这些进程？(y/n) " -n 1 -r
echo
if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo "$pids" | xargs kill 2>/dev/null
    sleep 1
    # 如果还有进程，强制杀掉
    remaining=$(pgrep -f "mrworker|mrcoordinator" 2>/dev/null)
    if [ -n "$remaining" ]; then
        echo "强制终止剩余进程..."
        echo "$remaining" | xargs kill -9 2>/dev/null
    fi
    echo "清理完成"
else
    echo "已取消"
fi

