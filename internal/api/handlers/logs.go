package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/klog/v2"

	"github.com/ude-p/kalp/api/v1alpha1"
	"github.com/ude-p/kalp/internal/shared"
)

const (
	defaultLogTail  = 200
	maxLogTail      = 1000
	defaultLogSince = time.Hour
)

type logRecord struct {
	Timestamp string            `json:"timestamp"`
	Stream    string            `json:"stream,omitempty"`
	Line      string            `json:"line"`
	Labels    map[string]string `json:"labels,omitempty"`
	BuildID   string            `json:"buildId,omitempty"`
}

func (h *Handler) Logs(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	query := r.URL.Query()
	component := query.Get("component")
	if component == "" {
		component = "workload"
	}
	if component != "workload" && component != "build" {
		http.Error(w, "component must be workload or build", http.StatusBadRequest)
		return
	}

	now := time.Now()
	start, err := parseLogSince(query.Get("since"), now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tail, err := parseLogTail(query.Get("tail"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	app := &v1alpha1.Application{}
	if err := h.reader.Get(r.Context(), types.NamespacedName{Namespace: namespace, Name: name}, app); err != nil {
		if apierrors.IsNotFound(err) {
			http.Error(w, "application not found", http.StatusNotFound)
			return
		}
		klog.ErrorS(err, "get application", "namespace", namespace, "application", name)
		http.Error(w, "get application", http.StatusInternalServerError)
		return
	}

	labelFilters := []string{
		fmt.Sprintf("namespace=%s", strconv.Quote(namespace)),
		fmt.Sprintf("application=%s", strconv.Quote(name)),
		fmt.Sprintf("component=%s", strconv.Quote(component)),
	}
	var buildID string
	if component == "workload" {
		if workload := query.Get("workload"); workload != "" {
			labelFilters = append(labelFilters, fmt.Sprintf("workload=%s", strconv.Quote(workload)))
		}
	} else {
		build := query.Get("build")
		if build == "" || build == "latest" {
			if app.Status.BuildHash == "" {
				http.Error(w, "no successful build", http.StatusNotFound)
				return
			}
			buildID = shared.BuildID(app.Status.BuildHash)
		} else {
			buildID = build
			if len(buildID) > 16 {
				buildID = shared.BuildID(buildID)
			}
		}
	}

	logql := "{" + strings.Join(labelFilters, ", ") + "}"
	if buildID != "" {
		logql += " | build_id=" + strconv.Quote(buildID)
	}

	entries, err := h.loki.QueryRange(r.Context(), logql, start, now, tail)
	if err != nil {
		klog.ErrorS(err, "query loki logs", "namespace", namespace, "application", name)
		http.Error(w, "query logs", http.StatusBadGateway)
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	encoder := json.NewEncoder(w)
	for _, entry := range entries {
		stream, line := normalizeLogLine(entry.Line)
		labels := make(map[string]string, len(entry.Labels))
		for key, value := range entry.Labels {
			if value != "" {
				labels[key] = value
			}
		}
		if err := encoder.Encode(logRecord{
			Timestamp: entry.Timestamp.Format(time.RFC3339Nano),
			Stream:    stream,
			Line:      line,
			Labels:    labels,
			BuildID:   buildID,
		}); err != nil {
			klog.ErrorS(err, "write log response", "namespace", namespace, "application", name)
			return
		}
	}
}

func parseLogSince(value string, now time.Time) (time.Time, error) {
	if value == "" {
		return now.Add(-defaultLogSince), nil
	}
	if duration, err := time.ParseDuration(value); err == nil {
		if duration <= 0 {
			return time.Time{}, fmt.Errorf("since must be positive")
		}
		return now.Add(-duration), nil
	}
	if timestamp, err := time.Parse(time.RFC3339, value); err == nil {
		return timestamp, nil
	}
	return time.Time{}, fmt.Errorf("invalid since value")
}

func parseLogTail(value string) (int, error) {
	if value == "" {
		return defaultLogTail, nil
	}
	limit, err := strconv.Atoi(value)
	if err != nil || limit <= 0 {
		return 0, fmt.Errorf("invalid tail value")
	}
	if limit > maxLogTail {
		limit = maxLogTail
	}
	return limit, nil
}

func normalizeLogLine(raw string) (string, string) {
	var record struct {
		Log    string `json:"log"`
		Stream string `json:"stream"`
	}
	if err := json.Unmarshal([]byte(raw), &record); err == nil && record.Log != "" {
		return record.Stream, record.Log
	}
	return "", raw
}
