package aisession

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Permission says what a tool may do. The assistant asks for a tool and
// the permission decides whether the call runs right away, waits for the
// user, or is refused outright.
type Permission string

const (
	// PermRead only reads: nothing changes.
	PermRead Permission = "read"
	// PermWrite changes the user's own lists — the watchlist, the daily
	// review, a stock pool. It runs without asking, because it is what
	// the user asked the assistant to do.
	PermWrite Permission = "write"
	// PermDestructive removes what the user owns: a stock leaves the
	// watchlist, a pool is deleted. It waits for the user's word.
	PermDestructive Permission = "destructive"
)

// Tool is one action the assistant may take in the app.
//
// The tool carries its own schema, so the model is told exactly what it
// may pass; and its own permission, so the caller's policy decides what
// happens with it. The handler is the caller's: this package never writes
// to the app itself.
type Tool struct {
	// Name is the name the model calls.
	Name string `json:"name"`
	// Title is the short name of the action the user sees, e.g. "加入自选股".
	Title string `json:"title"`
	// Description tells the model what the tool does and when to use it.
	Description string `json:"description"`
	// Parameters is the JSON Schema of the tool's arguments.
	Parameters json.RawMessage `json:"parameters"`
	// Permission says what the call may do.
	Permission Permission `json:"permission"`
	// Handler runs the action.
	Handler Handler `json:"-"`
}

// Handler runs one tool call and says what it did.
//
// The result is the sentence the model reads and the user sees; the
// structured data is what the model reasons over. An error means the call
// failed: the assistant says so and tries something else.
type Handler func(ctx Context, args map[string]any) (Result, error)

// Context is what a handler is given: the caller's context, the session
// the call happens in, and the arguments the model sent.
type Context struct {
	// Ctx is the caller's context; a cancelled one stops the call.
	Ctx context.Context
	// SessionID is the session the call belongs to.
	SessionID string
	// Args are the arguments the model sent, decoded.
	Args map[string]any
}

// Result is what a tool call produced.
type Result struct {
	// Summary is the sentence the model reads and the user sees.
	Summary string `json:"summary"`
	// Data is what the model reasons over.
	Data any `json:"data,omitempty"`
}

// Catalog is the set of tools an assistant may call, in the order the
// model is told about them.
type Catalog struct {
	tools map[string]Tool
	order []string
}

// NewCatalog makes an empty catalog.
func NewCatalog() *Catalog {
	return &Catalog{tools: map[string]Tool{}}
}

// Register adds a tool. A tool with no name, no handler or an unknown
// permission is refused: the catalog only ever holds tools that can run.
func (c *Catalog) Register(tool Tool) error {
	name := strings.TrimSpace(tool.Name)
	if name == "" {
		return fmt.Errorf("tool name is required")
	}
	if tool.Handler == nil {
		return fmt.Errorf("tool %s has no handler", name)
	}
	switch tool.Permission {
	case PermRead, PermWrite, PermDestructive:
	default:
		return fmt.Errorf("tool %s has an unknown permission %q", name, tool.Permission)
	}
	if len(tool.Parameters) == 0 {
		tool.Parameters = json.RawMessage(`{"type":"object","properties":{}}`)
	}
	tool.Name = name
	if _, exists := c.tools[name]; !exists {
		c.order = append(c.order, name)
	}
	c.tools[name] = tool
	return nil
}

// Get returns the tool with the given name.
func (c *Catalog) Get(name string) (Tool, bool) {
	tool, ok := c.tools[strings.TrimSpace(name)]
	return tool, ok
}

// List returns the tools of the catalog, in the order they were
// registered.
func (c *Catalog) List() []Tool {
	out := make([]Tool, 0, len(c.order))
	for _, name := range c.order {
		out = append(out, c.tools[name])
	}
	return out
}

// Names returns the names of the tools, sorted: the order they are told
// about does not change what they do.
func (c *Catalog) Names() []string {
	out := make([]string, 0, len(c.tools))
	for name := range c.tools {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// argString reads a string argument.
func argString(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	switch v := args[key].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case json.Number:
		return strings.TrimSpace(v.String())
	case bool:
		if v {
			return "true"
		}
		return "false"
	}
	return ""
}

// argFloat reads a number argument.
func argFloat(args map[string]any, key string) (float64, bool) {
	if args == nil {
		return 0, false
	}
	switch v := args[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// argStringList reads a list of strings. A single string is read as a
// list of one: the model often sends "600519,600520" as one string.
func argStringList(args map[string]any, key string) []string {
	if args == nil {
		return nil
	}
	switch v := args[key].(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(v))
		for _, s := range v {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		parts := strings.Split(s, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	}
	return nil
}

// argBool reads a boolean argument.
func argBool(args map[string]any, key string) (bool, bool) {
	if args == nil {
		return false, false
	}
	switch v := args[key].(type) {
	case bool:
		return v, true
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "yes", "1":
			return true, true
		case "false", "no", "0":
			return false, true
		}
	case float64:
		return v != 0, true
	}
	return false, false
}
