// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/eat-pray-ai/yutu/pkg"
	"github.com/eat-pray-ai/yutu/pkg/common"
	"github.com/eat-pray-ai/yutu/pkg/utils"
	"github.com/jedib0t/go-pretty/v6/table"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/youtubeanalytics/v2"
)

const dateLayout = "2006-01-02"

var (
	errQueryAnalytics = errors.New("failed to query YouTube Analytics")
	errForbiddenHint  = errors.New(
		"access denied: run `yutu auth` again to grant the YouTube Analytics " +
			"scope (tokens cached before analytics support lack it), and make " +
			"sure the channel belongs to the signed-in account",
	)

	// DefaultMetrics is used when no metrics are requested.
	DefaultMetrics = []string{
		"views", "estimatedMinutesWatched", "averageViewDuration",
		"subscribersGained",
	}

	// now is replaceable in tests.
	now = time.Now
)

type Analytics struct {
	common.Fields
	AnalyticsService *youtubeanalytics.Service `yaml:"-" json:"-"`

	StartDate                    string   `yaml:"start_date" json:"start_date,omitempty"`
	EndDate                      string   `yaml:"end_date" json:"end_date,omitempty"`
	Metrics                      []string `yaml:"metrics" json:"metrics,omitempty"`
	Dimensions                   []string `yaml:"dimensions" json:"dimensions,omitempty"`
	Filters                      string   `yaml:"filters" json:"filters,omitempty"`
	Sort                         []string `yaml:"sort" json:"sort,omitempty"`
	Currency                     string   `yaml:"currency" json:"currency,omitempty"`
	StartIndex                   int64    `yaml:"start_index" json:"start_index,omitzero"`
	IncludeHistoricalChannelData bool     `yaml:"include_historical_channel_data" json:"include_historical_channel_data,omitempty"`
}

type IAnalytics interface {
	Get() (*youtubeanalytics.QueryResponse, error)
	Query(io.Writer) error
}

type Option func(*Analytics)

func NewAnalytics(opts ...Option) IAnalytics {
	a := &Analytics{Fields: common.Fields{}}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// EnsureService shadows common.Fields.EnsureService: reports come from the
// YouTube Analytics API, not the YouTube Data API.
func (a *Analytics) EnsureService() error {
	if a.AnalyticsService != nil {
		return nil
	}

	ctx := a.Ctx
	if ctx == nil {
		ctx = context.Background()
	}

	svc, err := common.DefaultAnalyticsServiceProvider(ctx)
	if err != nil {
		return err
	}
	a.AnalyticsService = svc
	return nil
}

// ids returns the reports.query `ids` value: the content owner when
// on_behalf_of_content_owner is set, otherwise the channel (default: mine).
func (a *Analytics) ids() string {
	if a.OBOCO != "" {
		return "contentOwner==" + a.OBOCO
	}
	if a.ChannelId != "" && a.ChannelId != "MINE" {
		return "channel==" + a.ChannelId
	}
	return "channel==MINE"
}

func (a *Analytics) dates() (string, string) {
	end := a.EndDate
	if end == "" {
		end = now().Format(dateLayout)
	}
	start := a.StartDate
	if start == "" {
		start = now().AddDate(0, 0, -28).Format(dateLayout)
	}
	return start, end
}

func (a *Analytics) Get() (*youtubeanalytics.QueryResponse, error) {
	if err := a.EnsureService(); err != nil {
		return nil, err
	}

	metrics := a.Metrics
	if len(metrics) == 0 {
		metrics = DefaultMetrics
	}
	start, end := a.dates()

	call := a.AnalyticsService.Reports.Query().
		Ids(a.ids()).
		StartDate(start).
		EndDate(end).
		Metrics(strings.Join(metrics, ","))
	if len(a.Dimensions) > 0 {
		call = call.Dimensions(strings.Join(a.Dimensions, ","))
	}
	if a.Filters != "" {
		call = call.Filters(a.Filters)
	}
	if len(a.Sort) > 0 {
		call = call.Sort(strings.Join(a.Sort, ","))
	}
	if a.MaxResults > 0 && a.MaxResults != math.MaxInt64 {
		call = call.MaxResults(a.MaxResults)
	}
	if a.StartIndex > 0 {
		call = call.StartIndex(a.StartIndex)
	}
	if a.Currency != "" {
		call = call.Currency(a.Currency)
	}
	if a.IncludeHistoricalChannelData {
		call = call.IncludeHistoricalChannelData(true)
	}
	if a.Ctx != nil {
		call = call.Context(a.Ctx)
	}

	res, err := call.Do()
	if err != nil {
		var gErr *googleapi.Error
		if errors.As(err, &gErr) && gErr.Code == http.StatusForbidden {
			return nil, errors.Join(errQueryAnalytics, err, errForbiddenHint)
		}
		return nil, errors.Join(errQueryAnalytics, err)
	}
	return res, nil
}

func (a *Analytics) Query(writer io.Writer) error {
	res, err := a.Get()
	if err != nil {
		return err
	}

	headers := make([]string, len(res.ColumnHeaders))
	for i, h := range res.ColumnHeaders {
		headers[i] = h.Name
	}

	switch a.Output {
	case "json", "yaml":
		records := make([]map[string]any, 0, len(res.Rows))
		for _, row := range res.Rows {
			rec := make(map[string]any, len(headers))
			for i, v := range row {
				if i < len(headers) {
					rec[headers[i]] = normalize(v)
				}
			}
			records = append(records, rec)
		}
		if a.Output == "json" {
			return utils.PrintJSON(records, writer)
		}
		return utils.PrintYAML(records, writer)
	default:
		tb := table.NewWriter()
		tb.SetStyle(pkg.TableStyle)
		header := make(table.Row, len(headers))
		for i, h := range headers {
			header[i] = h
		}
		tb.AppendHeader(header)
		for _, row := range res.Rows {
			r := make(table.Row, len(row))
			for i, v := range row {
				r[i] = formatCell(normalize(v))
			}
			tb.AppendRow(r)
		}
		_, err := fmt.Fprint(writer, tb.Render())
		return err
	}
}

// normalize turns whole-number floats (JSON decodes every number as float64)
// back into integers so counts print as 1234, not 1234.0 or 1.234e+03.
func normalize(v any) any {
	f, ok := v.(float64)
	if !ok {
		return v
	}
	if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
		return int64(f)
	}
	return f
}

func formatCell(v any) string {
	if f, ok := v.(float64); ok {
		return fmt.Sprintf("%.4g", f)
	}
	return fmt.Sprint(v)
}

func WithStartDate(date string) Option {
	return func(a *Analytics) {
		a.StartDate = date
	}
}

func WithEndDate(date string) Option {
	return func(a *Analytics) {
		a.EndDate = date
	}
}

func WithMetrics(metrics []string) Option {
	return func(a *Analytics) {
		a.Metrics = metrics
	}
}

func WithDimensions(dimensions []string) Option {
	return func(a *Analytics) {
		a.Dimensions = dimensions
	}
}

func WithFilters(filters string) Option {
	return func(a *Analytics) {
		a.Filters = filters
	}
}

func WithSort(sort []string) Option {
	return func(a *Analytics) {
		a.Sort = sort
	}
}

func WithCurrency(currency string) Option {
	return func(a *Analytics) {
		a.Currency = currency
	}
}

func WithStartIndex(startIndex int64) Option {
	return func(a *Analytics) {
		a.StartIndex = startIndex
	}
}

func WithIncludeHistoricalChannelData(include bool) Option {
	return func(a *Analytics) {
		a.IncludeHistoricalChannelData = include
	}
}

func WithAnalyticsService(svc *youtubeanalytics.Service) Option {
	return func(a *Analytics) {
		a.AnalyticsService = svc
	}
}

var (
	WithOutput     = common.WithOutput[*Analytics]
	WithChannelId  = common.WithChannelId[*Analytics]
	WithMaxResults = common.WithMaxResults[*Analytics]
	WithContext    = common.WithContext[*Analytics]

	WithOBOCO = common.WithOBOCO[*Analytics]
)
