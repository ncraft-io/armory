package dispatch

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Metrics emits a complete node_exporter textfile snapshot. No per-item labels.
func Metrics(db *gorm.DB, out io.Writer) error {
	status, err := Inspect(db)
	if err != nil {
		return err
	}
	var buf strings.Builder
	now := time.Now()
	for _, s := range status {
		for _, value := range []struct {
			name string
			n    int64
		}{{"pending", s.Pending}, {"ready", s.Ready}, {"stopped", s.Stopped}} {
			fmt.Fprintf(&buf, "armory_iam_delivery_%s{queue=%q} %d\n", value.name, s.Queue, value.n)
		}
	}
	for _, q := range slices.Concat(queues, []queue{exitSummary}) {
		var first []time.Time
		if err := q.rows(db).Order(q.created).Limit(1).Pluck(q.created, &first).Error; err != nil {
			return err
		}
		var age int64
		if len(first) > 0 {
			age = max(0, int64(now.Sub(first[0]).Seconds()))
		}
		fmt.Fprintf(&buf, "armory_iam_delivery_oldest_seconds{queue=%q} %d\n", q.name, age)
	}
	fmt.Fprintf(&buf, "armory_iam_delivery_collected_seconds %d\n", now.Unix())
	_, err = io.WriteString(out, buf.String())
	return err
}
