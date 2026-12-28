package agent

import (
	"bytes"
	"encoding/json"
)

// steps says in a few words what the agent does while it uses a tool.
var steps = map[string]string{
	"WebSearch":              "searching the web",
	"WebFetch":               "reading a web page",
	tool("refresh_data"):     "downloading data",
	tool("list_notes"):       "reading earlier notes",
	tool("run_calculations"): "running the calculations",
	tool("analyse_company"):  "reading the prediction",
	tool("add_note"):         "keeping a finding",
	tool("add_opinion"):      "writing its opinion",
}

// events reads what Claude Code reports, one JSON object to a line.
type events struct {
	watch       func(doing string)
	giveUp      func() // ends the run
	line        []byte // the start of a line whose end has not come
	unreachable bool   // the agent has none of the program's tools
	last        *event // the result, once there is one
}

// event is what is used of a line. Kinds that are not known here are ignored.
type event struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Servers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`
	Message json.RawMessage `json:"message"` // an object in some kinds and text in others
	IsError bool            `json:"is_error"`
	Result  string          `json:"result"`
}

func (e *event) reason() string {
	if e.Result != "" {
		return e.Result
	}
	return e.Subtype
}

// Write takes output as it comes, in pieces of any size.
func (e *events) Write(p []byte) (int, error) {
	e.line = append(e.line, p...)
	for {
		line, rest, whole := bytes.Cut(e.line, []byte("\n"))
		if !whole {
			return len(p), nil
		}
		e.line = rest
		var next event
		if json.Unmarshal(line, &next) == nil {
			e.handle(next)
		}
	}
}

func (e *events) handle(next event) {
	switch next.Type {
	case "system":
		for _, s := range next.Servers {
			if s.Name == server && s.Status == "failed" {
				e.unreachable = true
				e.giveUp()
			}
		}
	case "assistant":
		e.tell(next.Message)
	case "result":
		e.last = &next
	}
}

func (e *events) tell(message json.RawMessage) {
	var said struct {
		Content []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"content"`
	}
	if json.Unmarshal(message, &said) != nil {
		return
	}
	for _, c := range said.Content {
		if doing := steps[c.Name]; c.Type == "tool_use" && doing != "" {
			e.watch(doing)
		}
	}
}
