package outline

import (
	"github.com/anirudh-janga/market-predictions/internal/app"
	"github.com/anirudh-janga/market-predictions/internal/tree"
)

// Agent is a program that can do a job by itself.
type Agent struct {
	Name    string
	Missing string // why it cannot be started; empty if it can
}

// Agents is the id of the top item, and of the item in each company, that lists agents.
const Agents = "agents"

// skill is a job for an agent, as the plugin names it.
type skill struct{ id, title, about string }

func sharedSkills() []skill {
	return []skill{
		{"daily-refresh", "Daily update", "Updates all data, looks for missing prices, and reports what changed for the companies you follow."},
		{"explain-evidence", "Explain the evidence", "Explains how well the models did on history, and what the grades mean."},
	}
}

func companySkills() []skill {
	return []skill{
		{"research-company", "Research this company", "Fetches the data that is missing, stores it, and runs the models on it. Then reads filings and news, and keeps its own opinion beside the forecast."},
		{"analyse-company", "Analyse this company", "Runs the analysis and calculations, reads the company's filings, and keeps what it finds as notes with their source."},
	}
}

func (s State) agents(skills []skill) item {
	out := item{id: Agents, title: "Ask an agent"}
	for _, a := range s.Agents {
		one := item{id: a.Name, title: a.Name, status: tree.Ready}
		if a.Missing != "" {
			one.status, one.notes = tree.Empty, []string{a.Missing}
		}
		for _, k := range skills {
			detail := []string{k.about, "", "Press r to start " + a.Name + " in a new tmux window. You see the command first.", "What it stores appears here by itself."}
			if a.Missing != "" {
				detail = []string{k.about, "", "Not possible here · " + a.Missing}
			}
			one.children = append(one.children, item{id: k.id, title: k.title, detail: append(detail, "", app.Notice)})
		}
		out.children = append(out.children, one)
	}
	return out
}

// Job is what an item asks an agent to do.
type Job struct{ Agent, Skill, Ticker string } // the ticker is empty unless it is about a company

// AgentJob returns the job of the item at a path, if it is one.
func AgentJob(p tree.Path) (Job, bool) {
	n := len(p)
	if n < 3 || p[n-3] != Agents {
		return Job{}, false
	}
	job := Job{Agent: p[n-2], Skill: p[n-1]}
	if subject, ok := Subject(p); ok {
		job.Ticker = subject
	}
	return job, true
}

// AmongAgents reports whether a path is that of the agents, or of something below them.
func AmongAgents(p tree.Path) bool {
	return len(p) > 0 && p[0] == Agents || len(p) > 2 && p[2] == Agents
}

// AgentsFor returns the path of the agents for the company that a path is about, or for
// everything.
func AgentsFor(p tree.Path) tree.Path {
	if subject, ok := Subject(p); ok && subject != Market {
		return tree.Path{Companies, subject, Agents}
	}
	return tree.Path{Agents}
}
