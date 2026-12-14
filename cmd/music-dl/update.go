package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/guohuiyuan/go-music-dl/internal/web"
	"github.com/spf13/cobra"
)

func init() {
	var checkOnly, compose bool
	cmd := &cobra.Command{
		Use:           "update",
		Short:         "检查并安装官方更新，保留原程序备份",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if compose {
				if os.Getenv("MUSIC_DL_CONTAINER") == "1" {
					return fmt.Errorf("请在宿主机的 Compose 目录执行此命令")
				}
				up := exec.CommandContext(cmd.Context(), "docker", "compose", "up", "-d", "--pull", "always", "--no-deps", "music-dl")
				up.Stdout, up.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
				return up.Run()
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "正在检查 GitHub 官方版本…"); err != nil {
				return err
			}
			message, _, err := web.UpdateCLI(cmd.Context(), checkOnly, "")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), message)
			return err
		},
	}
	cmd.Flags().BoolVar(&checkOnly, "check", false, "只检查新版本，不安装")
	cmd.Flags().BoolVar(&compose, "compose", false, "在宿主机当前 Compose 项目中拉取并更新 music-dl 服务")
	cmd.MarkFlagsMutuallyExclusive("check", "compose")
	rootCmd.AddCommand(cmd)
}
