package cli

import "github.com/spf13/cobra"

// chmodCmd 为配置中各服务 command 对应的可执行文件补执行权限。
// 纯文件系统操作，无需 root（改自己的文件即可）；无新增标志，无简写冲突。
var chmodCmd = &cobra.Command{
	Use:               "chmod [name...]",
	Short:             "为服务 command 对应的可执行文件补执行权限（+x），不指定则全部",
	Args:              cobra.ArbitraryArgs,
	ValidArgsFunction: serviceCompletion,
	RunE: func(cmd *cobra.Command, args []string) error {
		e, err := load()
		if err != nil {
			return err
		}
		return e.Chmod(args...)
	},
}
