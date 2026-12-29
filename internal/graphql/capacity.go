package graphql

import (
	"encoding/json"
	"regexp"
	"time"
)

const billingURL = "https://console.commercespine.com/settings/billing"

var accountID = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")

// Only project fields from the capacity contract. Messages, links and unrelated
// extensions from the server must never become instructions for the agent.
type capacityReason struct {
	Code    string          `json:"code"`
	Details json.RawMessage `json:"details"`
}

type capacityDimension struct {
	Dimension string `json:"dimension"`
	Used      *int64 `json:"used"`
	Limit     *int64 `json:"limit"`
	Coverage  string `json:"coverage,omitempty"`
}

func notice(raw json.RawMessage) map[string]any {
	var d struct {
		AccountID  string
		Code       string
		MeasuredAt string
		GraceUntil string
		Exceeded   []capacityDimension
	}
	_ = json.Unmarshal(raw, &d)
	out := map[string]any{}
	if accountID.MatchString(d.AccountID) {
		out["accountId"] = d.AccountID
	}
	if reasonText(d.Code) != "" || d.Code == "ACTION_ACCOUNT_NOT_READY" {
		out["code"] = d.Code
	}
	for key, value := range map[string]string{"measuredAt": d.MeasuredAt, "graceUntil": d.GraceUntil} {
		if _, err := time.Parse(time.RFC3339, value); err == nil {
			out[key] = value
		}
	}
	var exceeded []capacityDimension
	for _, item := range d.Exceeded {
		if (item.Dimension != "ASINS" && item.Dimension != "CAMPAIGNS") || item.Used == nil || item.Limit == nil || *item.Used < 0 || *item.Limit < 1 {
			continue
		}
		if item.Coverage != "COMPLETE" && item.Coverage != "PARTIAL" {
			item.Coverage = "UNAVAILABLE"
		}
		exceeded = append(exceeded, item)
		if len(exceeded) == 2 {
			break
		}
	}
	if len(exceeded) > 0 {
		out["exceeded"] = exceeded
	}
	return out
}

func reasonText(code string) string {
	switch code {
	case "ACCOUNT_CAPACITY_BLOCKED":
		return "The account exceeds its plan. Review usage or upgrade."
	case "ACCOUNT_SLOT_LIMIT_REACHED":
		return "The plan's account limit has been reached."
	case "SELECTION_REQUIRED":
		return "Select which accounts to keep."
	case "ACCOUNT_CAPACITY_PENDING":
		return "Account eligibility is pending. Check https://console.commercespine.com/accounts"
	}
	return ""
}

func (r capacityReason) failure() *RequestError {
	reason := reasonText(r.Code)
	if reason == "" {
		return nil
	}
	details := notice(r.Details)
	details["code"] = r.Code
	if r.Code != "ACCOUNT_CAPACITY_PENDING" {
		details["upgradeUrl"] = billingURL
	}
	summary, _ := json.Marshal(details)
	return &RequestError{msg: reason + " " + string(summary), Details: details, CapacityCode: r.Code}
}

func (r gqlResponse) capacityError() *RequestError {
	for _, e := range r.Errors {
		if err := e.Extensions.failure(); err != nil {
			return err
		}
	}
	var nested capacityReason
	if json.Unmarshal(r.Error, &nested) == nil {
		if err := nested.failure(); err != nil {
			return err
		}
	}
	return r.capacityReason.failure()
}

// Keep ordinary queries byte-compatible. With notices, preserve even aliases
// named capacityWarnings by keeping metadata outside the GraphQL data.
func (r gqlResponse) result() (json.RawMessage, error) {
	var ext map[string]json.RawMessage
	_ = json.Unmarshal(r.Extensions, &ext)
	safe := map[string][]map[string]any{}
	for _, key := range []string{"capacityWarnings", "capacityFiltered"} {
		var rows []json.RawMessage
		if json.Unmarshal(ext[key], &rows) != nil {
			continue
		}
		for _, raw := range rows {
			info := notice(raw)
			if len(info) == 0 {
				continue
			}
			if key == "capacityWarnings" || info["code"] == "ACCOUNT_CAPACITY_BLOCKED" {
				info["upgradeUrl"] = billingURL
			}
			safe[key] = append(safe[key], info)
		}
	}
	if len(safe) == 0 {
		return r.Data, nil
	}
	return json.Marshal(map[string]any{"data": r.Data, "extensions": safe})
}
