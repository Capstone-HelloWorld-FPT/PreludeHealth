package chat

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	aisdk "github.com/grafana/ai-sdk"
	"github.com/grafana/ai-sdk/provider"

	"preludehealth/backend/internal/features/guidelines"
)

// citation matches `[k2f9c]`, `[k2f9c, k81b3]` and bare numbers: a model that makes up its own must not pass.
var citation = regexp.MustCompile(`\s*\[(?:k[0-9a-f]{4}|\d+)(?:\s*,\s*(?:k[0-9a-f]{4}|\d+))*\]`)

// support tells the page, once the reply is over, whether it was finished and cites passages it found, and only those.
func support() func(aisdk.TextStreamPart) json.RawMessage {
	var reply strings.Builder
	var found []string
	return func(part aisdk.TextStreamPart) json.RawMessage {
		switch part := part.(type) {
		case aisdk.StreamTextDelta:
			reply.WriteString(part.Text)
		case aisdk.StreamToolResult:
			var passages []guidelines.Passage
			if json.Unmarshal(part.Output, &passages) == nil {
				for _, passage := range passages {
					found = append(found, passage.ID)
				}
			}
		case aisdk.StreamFinish:
			finished := part.FinishReason.Unified == provider.FinishReasonStop
			return json.RawMessage(`{"supported":` + strconv.FormatBool(finished && citesOnly(reply.String(), found)) + `}`)
		}
		return nil
	}
}

func citesOnly(reply string, found []string) bool {
	citations := citation.FindAllString(reply, -1)
	for _, cited := range citations {
		for id := range strings.SplitSeq(strings.Trim(strings.TrimSpace(cited), "[]"), ",") {
			if !slices.Contains(found, strings.TrimSpace(id)) {
				return false
			}
		}
	}
	return len(citations) > 0
}
