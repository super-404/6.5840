#!/bin/bash

# 调试 worker 的脚本
# 使用方法: 
#   ./debug-worker.sh [plugin.so]           # 调试源代码
#   ./debug-worker.sh --exec [plugin.so]    # 调试编译好的可执行文件

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
cd "$SCRIPT_DIR"

# 检查 dlv 是否安装
if ! command -v dlv &> /dev/null; then
    echo "错误: dlv 调试器未安装"
    echo ""
    echo "请安装 Delve 调试器："
    echo "  方法 1: go install github.com/go-delve/delve/cmd/dlv@latest"
    echo "  方法 2: brew install delve  (macOS)"
    echo ""
    echo "或者使用其他调试方法："
    echo "  - 使用打印语句: 在代码中添加 fmt.Printf"
    echo "  - 使用 VS Code/Cursor 的内置调试器"
    echo "  - 直接运行: go run mrworker.go ../mrapps/wc.so"
    exit 1
fi

USE_EXEC=false
if [ "$1" == "--exec" ]; then
    USE_EXEC=true
    shift
fi

PLUGIN=${1:-"../mrapps/wc.so"}

# 转换为绝对路径
if [[ ! "$PLUGIN" = /* ]]; then
    # 处理相对路径，转换为绝对路径
    if [[ "$PLUGIN" = ../* ]]; then
        # 处理 ../ 开头的路径
        PLUGIN_ABS=$(cd "$SCRIPT_DIR/$PLUGIN" 2>/dev/null && pwd)
        if [ -n "$PLUGIN_ABS" ]; then
            PLUGIN="$PLUGIN_ABS"
        else
            # 如果路径不存在，尝试构建绝对路径
            PLUGIN_DIR=$(cd "$SCRIPT_DIR/$(dirname "$PLUGIN")" 2>/dev/null && pwd)
            if [ -n "$PLUGIN_DIR" ]; then
                PLUGIN="$PLUGIN_DIR/$(basename "$PLUGIN")"
            else
                PLUGIN="$SCRIPT_DIR/$PLUGIN"
            fi
        fi
    else
        PLUGIN="$SCRIPT_DIR/$PLUGIN"
    fi
fi

# 最终确保是绝对路径
if [[ ! "$PLUGIN" = /* ]]; then
    PLUGIN=$(cd "$(dirname "$PLUGIN")" && pwd)/$(basename "$PLUGIN")
fi

# 检查插件文件是否存在
if [ ! -f "$PLUGIN" ]; then
    echo "错误: 插件文件不存在: $PLUGIN"
    exit 1
fi

echo "开始调试 worker..."
echo "工作目录: $SCRIPT_DIR"
echo "插件文件: $PLUGIN"
if [ "$USE_EXEC" = true ]; then
    echo "模式: 调试编译好的可执行文件 (mrworker)"
else
    echo "模式: 调试源代码 (mrworker.go)"
fi
echo ""
echo "Delve 调试器命令："
echo "  (dlv) break main.main          # 在 main 函数设置断点"
echo "  (dlv) break mr.Worker          # 在 Worker 函数设置断点"
echo "  (dlv) break mr.CallGetFiles    # 在 CallGetFiles 函数设置断点"
echo "  (dlv) continue                 # 继续执行 (c)"
echo "  (dlv) next                     # 下一行 (n)"
echo "  (dlv) step                     # 进入函数 (s)"
echo "  (dlv) print <var>              # 打印变量 (p)"
echo "  (dlv) locals                   # 显示局部变量"
echo "  (dlv) args                     # 显示函数参数"
echo "  (dlv) list                     # 显示当前代码"
echo "  (dlv) stack                    # 显示调用栈"
echo "  (dlv) quit                     # 退出 (q)"
echo ""

if [ "$USE_EXEC" = true ]; then
    # 调试编译好的可执行文件
    if [ ! -f "$SCRIPT_DIR/mrworker" ]; then
        echo "错误: 可执行文件不存在: $SCRIPT_DIR/mrworker"
        echo "请先编译: go build mrworker.go"
        exit 1
    fi
    echo "执行命令: dlv exec --check-go-version=false -- $SCRIPT_DIR/mrworker $PLUGIN"
    dlv exec --check-go-version=false -- "$SCRIPT_DIR/mrworker" "$PLUGIN"
else
    # 调试源代码
    # dlv 调试时，插件路径应该使用相对路径（相对于工作目录）
    # 或者确保使用绝对路径
    echo "执行命令: dlv debug --check-go-version=false -- mrworker.go $PLUGIN"
    echo "工作目录: $SCRIPT_DIR"
    echo ""
    
    # 直接使用绝对路径（已验证插件可以正常加载）
    dlv debug --check-go-version=false -- mrworker.go "$PLUGIN"
fi

