package app

import (
	"log"

	"github.com/egoist/mygo"

	"devtools/core/insights"
)

// InsightProgress tells the pages that the generation of an insight started or
// ended. A page that comes later asks Insights.Running or RunningAll.
var InsightProgress = mygo.NewEvent[insights.InsightProgress]("InsightProgress")

// ReportInsightProgress sends the change to every app window; untrusted pages
// get no broadcast. It does not block.
func ReportInsightProgress(p insights.InsightProgress) {
	if err := InsightProgress.Broadcast(p); err != nil {
		log.Printf("reporting the progress of an insight: %v", err)
	}
}
