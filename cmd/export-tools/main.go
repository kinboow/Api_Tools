//go:build ignore

package main

import (
	"encoding/csv"
	"fmt"
	"os"

	"mcp-platform/internal/localtools"
)

func main() {
	specs, err := localtools.LoadSpecsWithOptions("API文档归档/API文档归档", localtools.LoadSpecsOptions{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载工具失败: %v\n", err)
		os.Exit(1)
	}

	f, err := os.Create("docs/接口列表.csv")
	if err != nil {
		fmt.Fprintf(os.Stderr, "创建文件失败: %v\n", err)
		os.Exit(1)
	}
	defer f.Close()

	// Write UTF-8 BOM for Excel compatibility
	f.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(f)
	defer w.Flush()

	w.Write([]string{"工具名称", "标题", "请求方法", "请求地址", "平台", "文档路径"})

	for _, spec := range specs {
		w.Write([]string{
			spec.Name,
			spec.Title,
			spec.Method,
			spec.Endpoint,
			spec.Provider,
			spec.DocPath,
		})
	}
	fmt.Printf("已导出 %d 个接口到 docs/接口列表.csv\n", len(specs))
}
