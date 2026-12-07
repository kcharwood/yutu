// Copyright 2026 eat-pray-ai & OpenWaygate
// SPDX-License-Identifier: Apache-2.0

package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eat-pray-ai/yutu/pkg/common"
	"google.golang.org/api/option"
	"google.golang.org/api/youtubeanalytics/v2"
)

const reportJSON = `{
	"kind": "youtubeAnalytics#resultTable",
	"columnHeaders": [
		{"name": "video", "columnType": "DIMENSION", "dataType": "STRING"},
		{"name": "views", "columnType": "METRIC", "dataType": "INTEGER"},
		{"name": "averageViewPercentage", "columnType": "METRIC", "dataType": "FLOAT"}
	],
	"rows": [
		["vid-1", 1234, 41.5],
		["vid-2", 56, 63.25]
	]
}`

func newTestAnalyticsService(
	t *testing.T, handler http.Handler,
) *youtubeanalytics.Service {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	svc, err := youtubeanalytics.NewService(
		t.Context(),
		option.WithEndpoint(ts.URL),
		option.WithHTTPClient(ts.Client()),
		option.WithAPIKey("test-key"),
	)
	if err != nil {
		t.Fatalf("failed to create analytics service: %v", err)
	}
	return svc
}

// capture records the query of the last request and replies with body.
func capture(t *testing.T, got *url.Values, status int, body string) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.Method)
		}
		if !strings.HasSuffix(r.URL.Path, "/v2/reports") {
			t.Errorf("path = %s, want .../v2/reports", r.URL.Path)
		}
		*got = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func fixNow(t *testing.T) {
	t.Helper()
	orig := now
	now = func() time.Time { return time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = orig })
}

func TestNewAnalytics(t *testing.T) {
	tests := []struct {
		name string
		opts []Option
		want IAnalytics
	}{
		{
			name: "with all options",
			opts: []Option{
				WithStartDate("2026-01-01"),
				WithEndDate("2026-01-31"),
				WithMetrics([]string{"views"}),
				WithDimensions([]string{"day"}),
				WithFilters("video==abc"),
				WithSort([]string{"-views"}),
				WithCurrency("EUR"),
				WithStartIndex(11),
				WithIncludeHistoricalChannelData(true),
				WithChannelId("UC123"),
				WithMaxResults(10),
				WithOutput("json"),
				WithOBOCO("owner"),
			},
			want: &Analytics{
				Fields: common.Fields{
					ChannelId: "UC123", MaxResults: 10, Output: "json",
					OBOCO: "owner",
				},
				StartDate:                    "2026-01-01",
				EndDate:                      "2026-01-31",
				Metrics:                      []string{"views"},
				Dimensions:                   []string{"day"},
				Filters:                      "video==abc",
				Sort:                         []string{"-views"},
				Currency:                     "EUR",
				StartIndex:                   11,
				IncludeHistoricalChannelData: true,
			},
		},
		{
			name: "with no options",
			want: &Analytics{Fields: common.Fields{}},
		},
		{
			name: "with zero max results",
			opts: []Option{WithMaxResults(0)},
			want: &Analytics{Fields: common.Fields{MaxResults: math.MaxInt64}},
		},
		{
			name: "with negative max results",
			opts: []Option{WithMaxResults(-5)},
			want: &Analytics{Fields: common.Fields{MaxResults: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewAnalytics(tt.opts...); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("NewAnalytics() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAnalytics_Get_Defaults(t *testing.T) {
	fixNow(t)
	var q url.Values
	svc := newTestAnalyticsService(t, capture(t, &q, http.StatusOK, reportJSON))

	a := NewAnalytics(WithAnalyticsService(svc), WithMaxResults(0))
	if _, err := a.Get(); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	want := map[string]string{
		"ids":       "channel==MINE",
		"startDate": "2026-11-09",
		"endDate":   "2026-12-07",
		"metrics":   strings.Join(DefaultMetrics, ","),
	}
	for k, v := range want {
		if got := q.Get(k); got != v {
			t.Errorf("query %s = %q, want %q", k, got, v)
		}
	}
	for _, k := range []string{
		"dimensions", "filters", "sort", "maxResults", "startIndex", "currency",
		"includeHistoricalChannelData",
	} {
		if q.Has(k) {
			t.Errorf("query %s set to %q, want unset", k, q.Get(k))
		}
	}
}

func TestAnalytics_Get_AllParams(t *testing.T) {
	var q url.Values
	svc := newTestAnalyticsService(t, capture(t, &q, http.StatusOK, reportJSON))

	a := NewAnalytics(
		WithAnalyticsService(svc),
		WithChannelId("UC123"),
		WithStartDate("2026-01-01"),
		WithEndDate("2026-01-31"),
		WithMetrics([]string{"views", "estimatedMinutesWatched"}),
		WithDimensions([]string{"video"}),
		WithFilters("country==US"),
		WithSort([]string{"-views"}),
		WithMaxResults(10),
		WithStartIndex(2),
		WithCurrency("EUR"),
		WithIncludeHistoricalChannelData(true),
	)
	if _, err := a.Get(); err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	want := map[string]string{
		"ids":                          "channel==UC123",
		"startDate":                    "2026-01-01",
		"endDate":                      "2026-01-31",
		"metrics":                      "views,estimatedMinutesWatched",
		"dimensions":                   "video",
		"filters":                      "country==US",
		"sort":                         "-views",
		"maxResults":                   "10",
		"startIndex":                   "2",
		"currency":                     "EUR",
		"includeHistoricalChannelData": "true",
	}
	for k, v := range want {
		if got := q.Get(k); got != v {
			t.Errorf("query %s = %q, want %q", k, got, v)
		}
	}
}

func TestAnalytics_Ids(t *testing.T) {
	tests := []struct {
		name string
		opts []Option
		want string
	}{
		{"default is mine", nil, "channel==MINE"},
		{"explicit MINE", []Option{WithChannelId("MINE")}, "channel==MINE"},
		{"channel id", []Option{WithChannelId("UCabc")}, "channel==UCabc"},
		{
			"content owner wins",
			[]Option{WithChannelId("UCabc"), WithOBOCO("owner")},
			"contentOwner==owner",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := NewAnalytics(tt.opts...).(*Analytics)
			if got := a.ids(); got != tt.want {
				t.Errorf("ids() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAnalytics_Get_Errors(t *testing.T) {
	t.Run("forbidden adds re-auth hint", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(
			t, &q, http.StatusForbidden,
			`{"error":{"code":403,"message":"Insufficient Permission"}}`,
		))
		_, err := NewAnalytics(WithAnalyticsService(svc)).Get()
		if !errors.Is(err, errQueryAnalytics) || !errors.Is(err, errForbiddenHint) {
			t.Errorf("Get() error = %v, want query error with re-auth hint", err)
		}
	})

	t.Run("bad request has no hint", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(
			t, &q, http.StatusBadRequest,
			`{"error":{"code":400,"message":"Unknown identifier (foo)"}}`,
		))
		_, err := NewAnalytics(WithAnalyticsService(svc)).Get()
		if !errors.Is(err, errQueryAnalytics) {
			t.Errorf("Get() error = %v, want query error", err)
		}
		if errors.Is(err, errForbiddenHint) {
			t.Errorf("Get() error = %v, want no re-auth hint", err)
		}
	})

	t.Run("service provider error", func(t *testing.T) {
		orig := common.DefaultAnalyticsServiceProvider
		t.Cleanup(func() { common.SetDefaultAnalyticsServiceProvider(orig) })
		wantErr := errors.New("no credentials")
		common.SetDefaultAnalyticsServiceProvider(
			func(context.Context) (*youtubeanalytics.Service, error) {
				return nil, wantErr
			},
		)
		_, err := NewAnalytics().Get()
		if !errors.Is(err, wantErr) {
			t.Errorf("Get() error = %v, want %v", err, wantErr)
		}
	})
}

func TestAnalytics_EnsureService_UsesProviderWithContext(t *testing.T) {
	type key struct{}
	ctx := context.WithValue(t.Context(), key{}, "user")
	wantSvc := &youtubeanalytics.Service{}

	orig := common.DefaultAnalyticsServiceProvider
	t.Cleanup(func() { common.SetDefaultAnalyticsServiceProvider(orig) })
	common.SetDefaultAnalyticsServiceProvider(
		func(got context.Context) (*youtubeanalytics.Service, error) {
			if got.Value(key{}) != "user" {
				t.Errorf("provider got context without caller value")
			}
			return wantSvc, nil
		},
	)

	a := NewAnalytics().(*Analytics)
	a.SetContext(ctx)
	if err := a.EnsureService(); err != nil {
		t.Fatalf("EnsureService() error = %v", err)
	}
	if a.AnalyticsService != wantSvc {
		t.Error("EnsureService() did not assign provider service")
	}

	common.SetDefaultAnalyticsServiceProvider(nil)
	if common.DefaultAnalyticsServiceProvider == nil {
		t.Error("SetDefaultAnalyticsServiceProvider(nil) left provider nil")
	}
}

func TestAnalytics_Query(t *testing.T) {
	t.Run("json records keyed by column", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(t, &q, http.StatusOK, reportJSON))
		var buf bytes.Buffer
		err := NewAnalytics(WithAnalyticsService(svc), WithOutput("json")).Query(&buf)
		if err != nil {
			t.Fatalf("Query() error = %v", err)
		}
		var got []map[string]any
		if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
			t.Fatalf("output is not JSON: %v\n%s", err, buf.String())
		}
		if len(got) != 2 || got[0]["video"] != "vid-1" ||
			got[0]["views"] != float64(1234) || got[1]["averageViewPercentage"] != 63.25 {
			t.Errorf("Query() json = %v", got)
		}
		if strings.Contains(buf.String(), "1234.0") || strings.Contains(buf.String(), "e+") {
			t.Errorf("counts should print as integers: %s", buf.String())
		}
	})

	t.Run("yaml", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(t, &q, http.StatusOK, reportJSON))
		var buf bytes.Buffer
		err := NewAnalytics(WithAnalyticsService(svc), WithOutput("yaml")).Query(&buf)
		if err != nil {
			t.Fatalf("Query() error = %v", err)
		}
		if !strings.Contains(buf.String(), "video: vid-1") {
			t.Errorf("Query() yaml = %s", buf.String())
		}
	})

	t.Run("table", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(t, &q, http.StatusOK, reportJSON))
		var buf bytes.Buffer
		err := NewAnalytics(WithAnalyticsService(svc), WithOutput("table")).Query(&buf)
		if err != nil {
			t.Fatalf("Query() error = %v", err)
		}
		out := buf.String()
		for _, want := range []string{"VIDEO", "VIEWS", "vid-1", "1234", "41.5"} {
			if !strings.Contains(strings.ToUpper(out), strings.ToUpper(want)) {
				t.Errorf("table missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("empty report", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(
			t, &q, http.StatusOK,
			`{"columnHeaders":[{"name":"views"}],"rows":[]}`,
		))
		var buf bytes.Buffer
		err := NewAnalytics(WithAnalyticsService(svc), WithOutput("json")).Query(&buf)
		if err != nil {
			t.Fatalf("Query() error = %v", err)
		}
		if strings.TrimSpace(buf.String()) != "[]" {
			t.Errorf("Query() empty json = %q, want []", buf.String())
		}
	})

	t.Run("error passes through", func(t *testing.T) {
		var q url.Values
		svc := newTestAnalyticsService(t, capture(
			t, &q, http.StatusInternalServerError, `{"error":{"code":500}}`,
		))
		err := NewAnalytics(WithAnalyticsService(svc)).Query(&bytes.Buffer{})
		if !errors.Is(err, errQueryAnalytics) {
			t.Errorf("Query() error = %v, want query error", err)
		}
	})
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		in   any
		want any
	}{
		{float64(1234), int64(1234)},
		{41.5, 41.5},
		{"US", "US"},
		{float64(0), int64(0)},
	}
	for _, tt := range tests {
		if got := normalize(tt.in); got != tt.want {
			t.Errorf("normalize(%v) = %#v, want %#v", tt.in, got, tt.want)
		}
	}
}
