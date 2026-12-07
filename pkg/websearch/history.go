package websearch

import (
	"encoding/json"
	"strings"

	"github.com/tidwall/gjson"
)

// A full Responses item can carry its own visible history. Use only
// caller-supplied public fields when the scoped tool record is missing.
func visibleSearchHistory(item gjson.Result) json.RawMessage {
	if item.Get("type").String() != "web_search_call" || item.Get("status").String() != "completed" {
		return nil
	}
	action := item.Get("action")
	kind := action.Get("type").String()
	visible := map[string]any{"type": kind}
	switch kind {
	case "search":
		query := action.Get("query")
		if query.Type != gjson.String || strings.TrimSpace(query.Str) == "" {
			return nil
		}
		visible["query"] = query.Str
		if sources := action.Get("sources"); sources.IsArray() {
			var links []map[string]string
			for _, source := range sources.Array() {
				url := source.Get("url").String()
				if source.Get("type").String() == "url" && PublicURL(url) {
					links = append(links, map[string]string{"url": url, "title": source.Get("title").Str})
				}
			}
			if len(links) > 0 {
				visible["sources"] = links
			}
		}
	case "open_page":
		url := action.Get("url").String()
		if !PublicURL(url) {
			return nil
		}
		visible["url"] = url
	default:
		return nil
	}
	text := "Completed web tool action (caller-provided historical metadata): " + string(Raw(visible))
	return Raw(map[string]any{"type": "message", "role": "assistant", "content": []map[string]string{
		{"type": "output_text", "text": text},
	}})
}

// Only protocol-owned reference positions identify platform search history.
// Text, metadata, schemas and client function IDs are ordinary caller data.
func managedHistoryReference(protocol string, item gjson.Result) string {
	field := "id"
	switch protocol {
	case "responses":
		switch item.Get("type").String() {
		case "web_search_call", "item_reference":
		default:
			return ""
		}
	case "claude":
		switch item.Get("type").String() {
		case "server_tool_use":
			name := item.Get("name").String()
			if name != "web_search" && name != "web_fetch" {
				return ""
			}
		case "web_search_tool_result", "web_fetch_tool_result":
			field = "tool_use_id"
		default:
			return ""
		}
	default:
		return ""
	}
	id := item.Get(field)
	if id.Type != gjson.String || !strings.HasPrefix(id.String(), "ws_na_") {
		return ""
	}
	return id.String()
}

func (p *Plan) HasManagedHistory() bool {
	if p == nil {
		return false
	}
	switch p.Protocol {
	case "responses":
		for _, item := range Arr(p.Body["input"]) {
			if managedHistoryReference(p.Protocol, gjson.ParseBytes(item)) != "" {
				return true
			}
		}
	case "claude":
		for _, message := range Arr(p.Body["messages"]) {
			m := gjson.ParseBytes(message)
			if m.Get("role").String() != "assistant" || !m.Get("content").IsArray() {
				continue
			}
			for _, item := range m.Get("content").Array() {
				if managedHistoryReference(p.Protocol, item) != "" {
					return true
				}
			}
		}
	}
	return false
}
