package debuglog

import (
	"encoding/json"
	"os"
	"time"
)

const (
	logPath   = "/home/aryaniyaps/ai-projects/agentic-uber/.cursor/debug-d0e7ef.log"
	sessionID = "d0e7ef"
)

func Emit(runID, hypothesisID, location, message string, data map[string]any) {
	entry := map[string]any{
		"sessionId":    sessionID,
		"runId":        runID,
		"hypothesisId": hypothesisID,
		"location":     location,
		"message":      message,
		"data":         data,
		"timestamp":    time.Now().UnixMilli(),
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.Write(append(b, '\n'))
}
