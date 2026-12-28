package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/guohuiyuan/go-music-dl/internal/web"
	"github.com/spf13/cobra"
)

func resolveComposeUpdateArgs(projectFlag string) ([]string, error) {
	project := strings.TrimSpace(projectFlag)
	if project != "" {
		validated, err := web.ValidateComposeProjectName(project)
		if err != nil {
			return nil, err
		}
		return web.ComposeUpdateArgs(validated), nil
	}
	return web.ComposeUpdateArgs(web.ConfiguredComposeProjectName()), nil
}

func init() {
	var checkOnly, compose bool
	var composeProject string
	cmd := &cobra.Command{
		Use:           "update",
		Short:         "检查并安装官方更新，保留原程序备份",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(composeProject) != "" && !compose {
				return fmt.Errorf("--project 仅可与 --compose 一起使用")
			}
			if compose {
				if os.Getenv("MUSIC_DL_CONTAINER") == "1" {
					project := web.ConfiguredComposeProjectName()
					if project != "" {
						return fmt.Errorf("请在宿主机的 Compose 目录执行 %s", web.ComposeUpdateCommand(project))
					}
					return fmt.Errorf("请在宿主机的 Compose 目录执行 %s（若项目名与目录名不一致，请加 -p <项目名>）", web.ComposeUpdateCommand(""))
				}
				dockerArgs, err := resolveComposeUpdateArgs(composeProject)
				if err != nil {
					return err
				}
				up := exec.CommandContext(cmd.Context(), "docker", dockerArgs...)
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
	cmd.Flags().StringVarP(&composeProject, "project", "p", "", "指定 Docker Compose 项目名（配合 --compose 使用，默认读取 COMPOSE_PROJECT_NAME）")
	cmd.MarkFlagsMutuallyExclusive("check", "compose")
	rootCmd.AddCommand(cmd)
}
