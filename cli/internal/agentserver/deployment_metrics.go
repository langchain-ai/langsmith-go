package agentserver

// Port of langgraph_cli/deployment_metrics.py: the host backend's chart
// response reshaped into compact JSON for a command line.

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// metricsTimestamp is datetime.fromisoformat on a timestamp, in UTC. A
// timestamp without an offset is taken as UTC.
func metricsTimestamp(value string) (time.Time, error) {
	text := strings.Replace(value, "Z", "+00:00", 1)
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999Z07:00", "2006-01-02 15:04:05.999999999Z07:00",
		"2006-01-02T15:04Z07:00",
		"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999",
		"2006-01-02T15:04", "2006-01-02",
	} {
		if parsed, err := time.Parse(layout, text); err == nil {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("Invalid isoformat string: %s", pyRepr(value))
}

// metricsISO is datetime.isoformat() for a UTC time, with "Z" for the
// offset: microseconds appear only when there are any.
func metricsISO(t time.Time) string {
	t = t.UTC().Truncate(time.Microsecond)
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05") + "Z"
	}
	return t.Format("2006-01-02T15:04:05.000000") + "Z"
}

func metricsUnit(title string, metric any) any {
	if strings.Contains(title, "%") {
		return "percent"
	}
	switch metric {
	case "restart_count", "replica_count", "worker_count", "lg_run_count", "run_count":
		return "count"
	}
	return nil
}

// metricsNumber is a JSON number as a float, and whether value is one.
func metricsNumber(value any) (float64, bool) {
	switch value := value.(type) {
	case Int:
		f, err := strconv.ParseFloat(string(value), 64)
		return f, err == nil
	case Float:
		return float64(value), true
	}
	return 0, false
}

// metricsRound is round(value, 3): an integer stays as it is, a float is
// rounded to three decimals.
func metricsRound(value any) any {
	if f, ok := value.(Float); ok {
		rounded, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'f', 3, 64), 64)
		return Float(rounded)
	}
	return value
}

type metricsPoint struct {
	at    time.Time
	value any
}

func metricsList(value any) []any {
	list, _ := value.([]any)
	return list
}

func metricsString(object *Object, key string) (string, error) {
	text, ok := object.Value(key).(string)
	if !ok {
		return "", fmt.Errorf("the metrics response has a chart entry without a %q", key)
	}
	return text, nil
}

// compactDeploymentMetrics reshapes the response's charts into sections of
// series statistics, with each series' points unless summary is set.
// step_seconds is the most common spacing between a series' points.
func compactDeploymentMetrics(response *Object, deploymentID, startTime, endTime string, summary bool) (*Object, error) {
	sections := NewObject()
	spacings := map[float64]int{}
	var sourceSections []any
	if pyTruthy(response.Value("charts")) {
		sourceSections = append(sourceSections, response)
	}
	sourceSections = append(sourceSections, metricsList(response.Value("sub_sections"))...)

	for _, entry := range sourceSections {
		section, ok := entry.(*Object)
		if !ok {
			return nil, fmt.Errorf("the metrics response has a section that is not an object")
		}
		charts := NewObject()
		for _, entry := range metricsList(section.Value("charts")) {
			chart, ok := entry.(*Object)
			if !ok {
				return nil, fmt.Errorf("the metrics response has a chart that is not an object")
			}
			bySeries := map[string][]metricsPoint{}
			for _, entry := range metricsList(chart.Value("data")) {
				point, ok := entry.(*Object)
				if !ok {
					return nil, fmt.Errorf("the metrics response has a data point that is not an object")
				}
				stamp, err := metricsString(point, "timestamp")
				if err != nil {
					return nil, err
				}
				at, err := metricsTimestamp(stamp)
				if err != nil {
					return nil, err
				}
				value := point.Value("value")
				if f, ok := metricsNumber(value); ok && (math.IsNaN(f) || math.IsInf(f, 0)) {
					value = nil
				}
				seriesID := pyStr(point.Value("series_id"))
				bySeries[seriesID] = append(bySeries[seriesID], metricsPoint{at, value})
			}
			chartTitle, err := metricsString(chart, "title")
			if err != nil {
				return nil, err
			}
			seriesOutput := NewObject()
			for _, entry := range metricsList(chart.Value("series")) {
				series, ok := entry.(*Object)
				if !ok {
					return nil, fmt.Errorf("the metrics response has a series that is not an object")
				}
				name, err := metricsString(series, "name")
				if err != nil {
					return nil, err
				}
				points := bySeries[pyStr(series.Value("id"))]
				sort.SliceStable(points, func(i, j int) bool { return points[i].at.Before(points[j].at) })
				var times []time.Time
				for _, point := range points {
					if len(times) == 0 || !times[len(times)-1].Equal(point.at) {
						times = append(times, point.at)
					}
				}
				for i := 1; i < len(times); i++ {
					spacings[float64(times[i].Sub(times[i-1]).Microseconds())/1e6]++
				}
				var values []any
				for _, point := range points {
					if point.value != nil {
						values = append(values, point.value)
					}
				}
				metric := series.Value("project_metric")
				stats := NewObject()
				stats.Set("metric", metric)
				stats.Set("unit", metricsUnit(chartTitle, metric))
				var latest, lowest, highest, average any
				if len(values) > 0 {
					latest = metricsRound(values[len(values)-1])
					low, high, sum := values[0], values[0], 0.0
					for _, value := range values {
						f, _ := metricsNumber(value)
						if lf, _ := metricsNumber(low); f < lf {
							low = value
						}
						if hf, _ := metricsNumber(high); f > hf {
							high = value
						}
						sum += f
					}
					lowest, highest = metricsRound(low), metricsRound(high)
					average = metricsRound(Float(sum / float64(len(values))))
				}
				stats.Set("latest", latest)
				stats.Set("min", lowest)
				stats.Set("max", highest)
				stats.Set("avg", average)
				if !summary {
					out := make([]any, len(points))
					for i, point := range points {
						var value any
						if point.value != nil {
							value = metricsRound(point.value)
						}
						out[i] = []any{metricsISO(point.at), value}
					}
					stats.Set("points", out)
				}
				seriesOutput.Set(name, stats)
			}
			if seriesOutput.Len() == 0 {
				seriesOutput.Set("_empty", true)
			}
			charts.Set(chartTitle, seriesOutput)
		}
		if charts.Len() == 0 {
			charts.Set("_empty", true)
		}
		title, err := metricsString(section, "title")
		if err != nil {
			return nil, err
		}
		sections.Set(title, charts)
	}
	if sections.Len() == 0 {
		sections.Set("_empty", true)
	}

	var step any
	if len(spacings) > 0 {
		best, bestCount := 0.0, -1
		for gap, count := range spacings {
			if count > bestCount || (count == bestCount && gap < best) {
				best, bestCount = gap, count
			}
		}
		if best == math.Trunc(best) {
			step = Int(strconv.FormatInt(int64(best), 10))
		} else {
			step = Float(best)
		}
	}
	result := NewObject()
	result.Set("deployment_id", deploymentID)
	result.Set("start_time", startTime)
	result.Set("end_time", endTime)
	result.Set("step_seconds", step)
	result.Set("sections", sections)
	return result, nil
}
