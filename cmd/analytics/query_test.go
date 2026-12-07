// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"math"
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

func TestQuery_FlagsReachBuild(t *testing.T) {
	var opts queryOpts
	c := &cobra.Command{}
	opts.bindFlags(c)
	err := c.ParseFlags([]string{
		"--startDate", "2026-11-01", "--endDate", "2026-11-30",
		"--metrics", "views,estimatedMinutesWatched",
		"--dimensions", "video", "--sort", "-views", "-n", "10",
		"--filters", "country==US", "-c", "UC123", "-o", "json",
		"--includeHistoricalChannelData",
	})
	if err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	got := opts.build()
	if got.StartDate != "2026-11-01" || got.EndDate != "2026-11-30" {
		t.Errorf("dates = %q..%q", got.StartDate, got.EndDate)
	}
	if want := []string{"views", "estimatedMinutesWatched"}; !slices.Equal(got.Metrics, want) {
		t.Errorf("Metrics = %q, want %q", got.Metrics, want)
	}
	if !slices.Equal(got.Dimensions, []string{"video"}) || !slices.Equal(got.Sort, []string{"-views"}) {
		t.Errorf("Dimensions = %q, Sort = %q", got.Dimensions, got.Sort)
	}
	if got.MaxResults != 10 || got.Filters != "country==US" || got.ChannelId != "UC123" {
		t.Errorf("MaxResults = %d, Filters = %q, ChannelId = %q", got.MaxResults, got.Filters, got.ChannelId)
	}
	if got.Output != "json" || !got.IncludeHistoricalChannelData {
		t.Errorf("Output = %q, historical = %v", got.Output, got.IncludeHistoricalChannelData)
	}
}

func TestQuery_Defaults(t *testing.T) {
	var opts queryOpts
	c := &cobra.Command{}
	opts.bindFlags(c)
	if err := c.ParseFlags(nil); err != nil {
		t.Fatalf("parse flags: %v", err)
	}
	got := opts.build()
	if got.Metrics != nil || got.Dimensions != nil || got.StartDate != "" {
		t.Errorf("unset flags should stay empty: %+v", got)
	}
	if got.MaxResults != math.MaxInt64 {
		t.Errorf("MaxResults = %d, want no limit", got.MaxResults)
	}
	if got.Output != "table" {
		t.Errorf("Output = %q, want table", got.Output)
	}
}
