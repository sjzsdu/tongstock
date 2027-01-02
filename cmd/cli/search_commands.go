package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/websearch"
	"github.com/spf13/cobra"
)

var (
	searchLimit int
	searchJSON  bool
)

// searchCmd 在互联网上搜索
var searchCmd = &cobra.Command{
	Use:   "search <keyword>",
	Short: "联网搜索",
	Long: `在互联网上搜索，返回标题、链接和摘要。

优先用本机的 ego-browser（真实浏览器）打开搜索页；没有装 ego-browser 时
退回到直接请求搜索结果页。

示例:
  tongstock search 贵州茅台 2025年度利润分配
  tongstock search 中国人民银行 降准 --limit 5
  tongstock search 贵州茅台 分红 --json`,
	Args: cobra.MinimumNArgs(1),
	RunE: runSearch,
}

func init() {
	searchCmd.Flags().IntVarP(&searchLimit, "limit", "n", 8, "返回条数")
	searchCmd.Flags().BoolVarP(&searchJSON, "json", "j", false, "以 JSON 输出")
}

func runSearch(cmd *cobra.Command, args []string) error {
	query := strings.TrimSpace(strings.Join(args, " "))
	if query == "" {
		return fmt.Errorf("搜索关键词不能为空")
	}
	ctx, cancel := context.WithTimeout(cmd.Context(), 90*time.Second)
	defer cancel()

	results, err := websearch.New().Search(ctx, query, searchLimit)
	if err != nil {
		return err
	}
	if searchJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		return encoder.Encode(map[string]any{"query": query, "results": results})
	}
	fmt.Printf("「%s」搜到 %d 条结果:\n", query, len(results))
	for i, item := range results {
		fmt.Printf("%d. %s\n   %s\n", i+1, item.Title, item.URL)
		if item.Snippet != "" {
			fmt.Printf("   %s\n", item.Snippet)
		}
	}
	return nil
}
