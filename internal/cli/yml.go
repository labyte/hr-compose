package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"hr.compose/internal/config"
)

// ymlCmd 显示当前生效编排文件的路径与原文。与 init 同属"不读配置"的例外命令：
// 不做 Load 校验（yml 写坏了也能查看原文便于排查，校验是 config 命令的职责），
// 不构造 engine、不调 systemctl、无需 root。
var ymlCmd = &cobra.Command{
	Use:   "yml",
	Short: "显示当前生效编排文件的路径与原文（不做校验）",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		path, err := config.ResolvePath(cfgFile)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("读取编排文件 %s: %w", path, err)
		}
		content := "# ===== 编排文件: " + path + " =====\n" + string(b)
		// 原文末尾无换行时补一个，避免 shell 提示符粘在最后一行
		if len(b) > 0 && b[len(b)-1] != '\n' {
			content += "\n"
		}
		_, err = io.WriteString(cmd.OutOrStdout(), content)
		return err
	},
}
