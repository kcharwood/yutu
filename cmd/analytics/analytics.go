// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/spf13/cobra"
)

const (
	short = "Query YouTube Analytics reports"
	long  = "Query YouTube Analytics reports for channels you own: views, watch " +
		"time, audience retention, traffic sources, demographics, geography, " +
		"devices and subscriber changes. Requires the YouTube Analytics API to " +
		"be enabled and the yt-analytics.readonly scope (run `yutu auth` again " +
		"if your token predates analytics support)."
)

var analyticsCmd = &cobra.Command{
	Use:   "analytics",
	Short: short,
	Long:  long,
	Run: func(c *cobra.Command, _ []string) {
		_ = c.Help()
	},
}

func init() {
	cmd.RootCmd.AddCommand(analyticsCmd)
}
