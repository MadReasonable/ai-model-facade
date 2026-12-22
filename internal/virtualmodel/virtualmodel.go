// Package virtualmodel holds the virtual model types. Each type has its own
// schema, validator and handler; an entry picks one with `type`.
package virtualmodel

import (
	"context"
	"fmt"
	"io"
	"log/slog"

	"github.com/MadReasonable/ai-model-facade/internal/backend"
	"github.com/MadReasonable/ai-model-facade/internal/config"
	"github.com/MadReasonable/ai-model-facade/internal/pipeline"
)

// Result describes a handled request. Target, Checked and Reason are filled
// as far as the request got, including when Chat returns an error.
type Result struct {
	Target  string // concrete backend model ID, or alias
	AliasOf string // the base model when Target is an alias
	Backend string // the winner's backend, when it isn't the virtual model's own
	Checked []string
	Reason  string
	Chat    backend.ChatResult
	// Dropped names the client's fields a translation left out.
	Dropped []string
	// Estimated means the response's count is the gateway's estimate, not the
	// backend's own.
	Estimated bool
}

// Current is what a request would be routed to right now. Model is empty
// when nothing would be.
type Current struct {
	Model   string
	AliasOf string
	Backend string // set when it isn't the virtual model's own
	Reason  string
}

// CandidateStatus is one candidate's state now. Match is the model the
// candidate resolves to when that differs from Model: a pattern's match.
// Winner marks the candidate a request made now would go to.
type CandidateStatus struct {
	Model      string
	Backend    string
	LoadIfNone bool
	State      string
	Match      string
	AliasOf    string
	Winner     bool
}

// Inspection is a facade's routing now, with every candidate's state.
type Inspection struct {
	Current    *Current // nil if no backend's state could be read
	Candidates []CandidateStatus
}

type Handler interface {
	Description() string
	// Tags are the facade's tags for the model lists, such as reasoning;
	// nil if it has none.
	Tags() []string
	// Access says who may ask for the facade. The gateway checks it before
	// the handler sees a request, and leaves the facade out of the model
	// lists of anyone it doesn't allow.
	Access() config.Access
	// Current predicts the routing of a request client makes now, without
	// making one, among the candidates on backends client may use.
	Current(ctx context.Context, client backend.Client) (Current, error)
	// Inspect is Current with the state of every candidate client may use,
	// and leaves out the rest. A non-nil error means Current is nil;
	// Candidates are still filled.
	Inspect(ctx context.Context, client backend.Client) (Inspection, error)
	Chat(ctx context.Context, protocol backend.Protocol, body []byte, client backend.Client) (Result, error)
	// CountTokens counts a Messages body's input tokens on the model a chat
	// would use now, so it may load the same model a chat would.
	CountTokens(ctx context.Context, body []byte, client backend.Client) (Result, error)
	// Serves reports whether the facade takes requests in protocol, which its
	// protocols list can narrow.
	Serves(protocol backend.Protocol) bool
	// OutputCap is the most max_tokens may be for every model the facade can
	// select, from its backends' lists at startup: the smallest output cap
	// among them, so a request sent with it is refused by none. ok is false
	// when no list gives one.
	OutputCap() (limit int64, ok bool)
	// Describe prints the entry's resolved configuration for the check command.
	Describe(w io.Writer)
}

// Env is what types need from the rest of the config while building.
type Env struct {
	Backends map[string]backend.Backend
	// Access holds, by backend name, who may use each backend. A candidate
	// on a backend a caller may not use is skipped for that caller.
	Access map[string]config.Access
	// Catalogs holds each backend's listed models, fetched once at startup. A
	// backend that couldn't be listed has an Unavailable catalog, already
	// warned about.
	Catalogs map[string]*backend.Catalog
	// Check runs a check against model lists now, or, if a backend it needs
	// couldn't be listed, once that backend answers. Its warnings are problems
	// that depend on a backend being up and current, such as a candidate ID
	// it doesn't list: serve starts anyway, check fails.
	Check func(backend.ListingCheck)
	// Pipeline runs a request after selection, the same for every facade
	// type.
	Pipeline *pipeline.Pipeline
	Log      *slog.Logger
}

// Build validates an entry and returns its handler.
func Build(entry config.Entry, env Env) (Handler, error) {
	switch entry.Type {
	case "", "candidates":
		return newCandidates(entry, env)
	}
	return nil, fmt.Errorf("unknown type '%s'", entry.Type)
}

// Schemas returns the schema of an entry of each facade type, by the type
// that selects it, for GET /amf/schema. An entry with no type is a
// candidates entry.
func Schemas() config.Properties {
	c := config.SchemaOf(candidatesConfig{})
	c.Property("candidates").Items = config.SchemaOf(candidateConfig{})
	return config.Properties{{Name: "candidates", Schema: c}}
}

// Check checks what a facade entry can get wrong by itself, without the
// backends it names: unknown keys, wrong types, and values that are wrong
// whatever else the config holds. Build checks the rest.
func Check(entry config.Entry) error {
	switch entry.Type {
	case "", "candidates":
		return checkCandidates(entry)
	}
	return fmt.Errorf("unknown type '%s'", entry.Type)
}
