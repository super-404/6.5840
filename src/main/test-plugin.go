package main

import (
	"fmt"
	"os"
	"plugin"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: test-plugin plugin.so\n")
		os.Exit(1)
	}

	pluginPath := os.Args[1]
	fmt.Printf("尝试加载插件: %s\n", pluginPath)

	// 检查文件是否存在
	if _, err := os.Stat(pluginPath); err != nil {
		fmt.Printf("错误: 文件不存在: %v\n", err)
		os.Exit(1)
	}

	// 尝试打开插件
	p, err := plugin.Open(pluginPath)
	if err != nil {
		fmt.Printf("错误: 无法加载插件: %v\n", err)
		fmt.Printf("\n可能的原因:\n")
		fmt.Printf("1. Go 版本不匹配（插件和程序需要用相同版本的 Go 编译）\n")
		fmt.Printf("2. 架构不匹配（arm64 vs x86_64）\n")
		fmt.Printf("3. Go 1.21+ 不支持插件（插件功能已被移除）\n")
		os.Exit(1)
	}

	fmt.Println("插件加载成功！")

	// 尝试查找 Map 函数
	mapf, err := p.Lookup("Map")
	if err != nil {
		fmt.Printf("警告: 找不到 Map 函数: %v\n", err)
	} else {
		fmt.Println("找到 Map 函数")
	}

	// 尝试查找 Reduce 函数
	reducef, err := p.Lookup("Reduce")
	if err != nil {
		fmt.Printf("警告: 找不到 Reduce 函数: %v\n", err)
	} else {
		fmt.Println("找到 Reduce 函数")
	}

	if mapf != nil && reducef != nil {
		fmt.Println("\n插件测试通过！")
	}
}

