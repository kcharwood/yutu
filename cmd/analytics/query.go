// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"encoding/json/jsontext"
	"io"

	cobramcp "github.com/eat-pray-ai/cobra-mcp"
	"github.com/eat-pray-ai/yutu/cmd"
	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/analytics"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
)

const (
	queryTool  = "analytics-query"
	queryShort = "Query a YouTube Analytics report"
	queryLong  = "Query a YouTube Analytics report (reports.query) for a channel " +
		"you own. Returns one row per combination of dimensions with the " +
		"requested metrics. Defaults: the signed-in channel, the last 28 days, " +
		"and the metrics views, estimatedMinutesWatched, averageViewDuration, " +
		"subscribersGained.\n\n" +
		"Common reports:\n" +
		"- Daily trend: dimensions=day, sort=day\n" +
		"- Top videos: dimensions=video, sort=-views, max_results=10 " +
		"(max_results is required with the video dimension)\n" +
		"- One video: filters=video==VIDEO_ID\n" +
		"- Audience retention: dimensions=elapsedVideoTimeRatio, " +
		"metrics=audienceWatchRatio,relativeRetentionPerformance, " +
		"filters=video==VIDEO_ID\n" +
		"- Traffic sources: dimensions=insightTrafficSourceType, sort=-views\n" +
		"- YouTube search terms: dimensions=insightTrafficSourceDetail, " +
		"filters=insightTrafficSourceType==YT_SEARCH, sort=-views, max_results=25\n" +
		"- Demographics: dimensions=ageGroup,gender, metrics=viewerPercentage\n" +
		"- Geography: dimensions=country, sort=-views\n" +
		"- Devices: dimensions=deviceType\n" +
		"- Engagement: metrics=likes,comments,shares,subscribersGained," +
		"subscribersLost,averageViewPercentage\n" +
		"See https://developers.google.com/youtube/analytics/channel_reports " +
		"for every valid dimension and metric combination."
	queryExample = `  # Channel totals for the last 28 days
  yutu analytics query
  # Daily views and watch time for November
  yutu analytics query --startDate 2026-11-01 --endDate 2026-11-30 --dimensions day --sort day
  # Top 10 videos by views this year
  yutu analytics query --startDate 2026-01-01 --dimensions video --sort -views --maxResults 10
  # Audience retention curve for one video
  yutu analytics query --dimensions elapsedVideoTimeRatio --metrics audienceWatchRatio --filters video==VIDEO_ID
  # Traffic sources as JSON
  yutu analytics query --dimensions insightTrafficSourceType --sort -views --output json`

	startDateUsage  = "Start date (YYYY-MM-DD), default 28 days ago"
	endDateUsage    = "End date (YYYY-MM-DD), default today"
	metricsUsage    = "Comma separated metrics, e.g. views,estimatedMinutesWatched"
	dimensionsUsage = "Comma separated dimensions, e.g. day, video, country"
	filtersUsage    = "Filters, e.g. video==VIDEO_ID or country==US;video==ID1,ID2"
	sortUsage       = "Comma separated sort order; prefix with - for descending"
	currencyUsage   = "Currency for revenue metrics (ISO 4217), default USD"
	startIdxUsage   = "1-based index of the first row to return, for paging"
	historicalUsage = "Include data from before channels were linked to a content owner"
	channelIdUsage  = "Channel ID to report on, default MINE (the signed-in channel)"
	queryMRUsage    = "Maximum number of rows, 0 for no limit (required with the video dimension)"
)

var queryInSchema = &jsonschema.Schema{
	Type:     "object",
	Required: []string{},
	Properties: map[string]*jsonschema.Schema{
		"start_date": {Type: "string", Description: startDateUsage},
		"end_date":   {Type: "string", Description: endDateUsage},
		"metrics": {
			Type: "array", Items: &jsonschema.Schema{Type: "string"},
			Description: metricsUsage,
		},
		"dimensions": {
			Type: "array", Items: &jsonschema.Schema{Type: "string"},
			Description: dimensionsUsage,
		},
		"filters": {Type: "string", Description: filtersUsage},
		"sort": {
			Type: "array", Items: &jsonschema.Schema{Type: "string"},
			Description: sortUsage,
		},
		"max_results": {
			Type: "number", Description: queryMRUsage,
			Minimum: new(float64(0)),
		},
		"start_index": {
			Type: "number", Description: startIdxUsage,
			Minimum: new(float64(0)),
		},
		"currency": {Type: "string", Description: currencyUsage},
		"include_historical_channel_data": {
			Type: "boolean", Description: historicalUsage,
		},
		"channel_id":                 {Type: "string", Description: channelIdUsage},
		"on_behalf_of_content_owner": {Type: "string", Description: pkg.OBOCOUsage},
		"output": {
			Type: "string", Enum: []any{"json", "yaml", "table"},
			Description: pkg.TableUsage, Default: jsontext.Value(`"json"`),
		},
	},
}

func init() {
	mcp.AddTool(
		cmd.Server, &mcp.Tool{
			Name: queryTool, Title: queryShort, Description: queryLong,
			InputSchema: queryInSchema, Annotations: &mcp.ToolAnnotations{
				DestructiveHint: new(false),
				IdempotentHint:  true,
				OpenWorldHint:   new(true),
				ReadOnlyHint:    true,
			},
		}, cobramcp.GenToolHandler(
			queryTool, func(input analytics.Analytics, writer io.Writer) error {
				if input.Output == "" {
					input.Output = "json"
				}
				return input.Query(writer)
			},
		),
	)
	analyticsCmd.AddCommand(newQueryCmd())
}

type queryOpts struct {
	startDate  string
	endDate    string
	metrics    []string
	dimensions []string
	filters    string
	sort       []string
	maxResults int64
	startIndex int64
	currency   string
	historical bool
	channelId  string
	oboco      string
	output     string
}

func (o *queryOpts) bindFlags(c *cobra.Command) {
	c.Flags().StringVar(&o.startDate, "startDate", "", startDateUsage)
	c.Flags().StringVar(&o.endDate, "endDate", "", endDateUsage)
	c.Flags().StringSliceVar(&o.metrics, "metrics", nil, metricsUsage)
	c.Flags().StringSliceVar(&o.dimensions, "dimensions", nil, dimensionsUsage)
	c.Flags().StringVar(&o.filters, "filters", "", filtersUsage)
	c.Flags().StringSliceVar(&o.sort, "sort", nil, sortUsage)
	c.Flags().Int64VarP(&o.maxResults, "maxResults", "n", 0, queryMRUsage)
	c.Flags().Int64Var(&o.startIndex, "startIndex", 0, startIdxUsage)
	c.Flags().StringVar(&o.currency, "currency", "", currencyUsage)
	c.Flags().BoolVar(
		&o.historical, "includeHistoricalChannelData", false, historicalUsage,
	)
	c.Flags().StringVarP(&o.channelId, "channelId", "c", "", channelIdUsage)
	c.Flags().StringVarP(
		&o.oboco, "onBehalfOfContentOwner", "b", "", pkg.OBOCOUsage,
	)
	c.Flags().StringVarP(&o.output, "output", "o", "table", pkg.TableUsage)
}

func (o *queryOpts) build() *analytics.Analytics {
	return analytics.NewAnalytics(
		analytics.WithStartDate(o.startDate),
		analytics.WithEndDate(o.endDate),
		analytics.WithMetrics(o.metrics),
		analytics.WithDimensions(o.dimensions),
		analytics.WithFilters(o.filters),
		analytics.WithSort(o.sort),
		analytics.WithMaxResults(o.maxResults),
		analytics.WithStartIndex(o.startIndex),
		analytics.WithCurrency(o.currency),
		analytics.WithIncludeHistoricalChannelData(o.historical),
		analytics.WithChannelId(o.channelId),
		analytics.WithOBOCO(o.oboco),
		analytics.WithOutput(o.output),
	).(*analytics.Analytics)
}

func newQueryCmd() *cobra.Command {
	var opts queryOpts

	c := &cobra.Command{
		Use:     "query",
		Short:   queryShort,
		Long:    queryLong,
		Example: queryExample,
		RunE: func(c *cobra.Command, _ []string) error {
			return opts.build().Query(c.OutOrStdout())
		},
	}

	opts.bindFlags(c)
	return c
}
