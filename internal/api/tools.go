package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/1112145/open-mdm/internal/auth"
	"github.com/1112145/open-mdm/internal/match"
	"github.com/1112145/open-mdm/internal/model"
	"github.com/1112145/open-mdm/internal/store"
)

const (
	// ChatGPT shows with this tool which account is connected.
	profileTool = "get_my_profile"
	// Assistants cut off or refuse answers that are much longer than a page.
	page = 50
)

type nothing struct{}

// tools are everything that assistants can do. None of them loads, deletes,
// exports or erases records, changes models or manages people, keys and
// webhooks. Labelling pairs for the quality report is missing too, because it
// measures the rules against the judgement of a person.
func (h *server) tools() *mcp.Server {
	b := newToolbox()
	h.recordTools(b)
	h.qualityTools(b)
	h.loadTools(b)
	h.stewardTools(b)
	h.adminTools(b)
	return b.mcp
}

// domain returns a model, or the names to choose from.
func (h *server) domain(ctx context.Context, name string) (*model.Model, error) {
	m, err := h.store.Model(ctx, name)
	if !errors.Is(err, store.ErrNotFound) {
		return m, err
	}
	models, err := h.store.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(models))
	for i, m := range models {
		names[i] = m.Name
	}
	return nil, problem(fmt.Sprintf("There is no domain %q. The domains are: %s.", name, strings.Join(names, ", ")))
}

func (h *server) recordURL(id string) string { return h.site + "/#/golden/" + id }

// title is the name of a record, or its first value in a domain without names.
func title(m *model.Model, attributes map[string]string) string {
	if n := attributes["name"]; n != "" {
		return n
	}
	for _, a := range m.Attributes {
		if v := attributes[a.Name]; v != "" {
			return v
		}
	}
	return "(no values)"
}

// record is a golden record in a list.
type record struct {
	ID         string            `json:"id"`
	Attributes map[string]string `json:"attributes"`
	Version    int               `json:"version"`
	Sources    int               `json:"source_count"`
	UpdatedAt  time.Time         `json:"updated_at"`
	URL        string            `json:"url"`
}

func (h *server) records(found []store.Golden) []record {
	out := make([]record, len(found))
	for i, g := range found {
		out[i] = record{g.ID, g.Attributes, g.Version, g.Sources, g.UpdatedAt, h.recordURL(g.ID)}
	}
	return out
}

func (h *server) recordTools(b *toolbox) {
	add(b, tool{name: profileTool, title: "Get my profile", role: auth.Viewer,
		about: "Returns the name and email address of the person whose Open MDM account is connected."},
		func(_ context.Context, v *visitor, _ nothing) (any, error) {
			return map[string]string{"id": strconv.FormatInt(v.ID, 10), "name": v.Name, "email": v.Email}, nil
		})

	type attribute struct {
		Name     string       `json:"name"`
		Label    string       `json:"label"`
		Labels   model.Labels `json:"labels,omitempty"`
		Required bool         `json:"required,omitempty"`
		Lookup   bool         `json:"lookup"`
		Chosen   string       `json:"value_chosen_by"`
		Format   string       `json:"format,omitempty"`
		Allowed  []string     `json:"allowed,omitempty"`
		CodeList string       `json:"code_list,omitempty"`
	}
	type domain struct {
		Name           string       `json:"name"`
		Label          string       `json:"label"`
		Labels         model.Labels `json:"labels,omitempty"`
		Attributes     []attribute  `json:"attributes"`
		SourcePriority []string     `json:"source_priority"`
		Method         string       `json:"matching_method"`
		Rules          []model.Rule `json:"matching_rules"`
		Auto           float64      `json:"merges_from_score"`
		Review         float64      `json:"asks_from_score"`
		Links          []model.Link `json:"links,omitempty"`
		URL            string       `json:"url"`
	}
	add(b, tool{name: "list_domains", title: "List domains", role: auth.Viewer,
		about: "Lists the domains, such as customer and supplier, with their attributes, the order in which sources are trusted and the rules by which records match. The other tools need the name of a domain. lookup_record works with the attributes that have lookup. value_chosen_by says how the golden value is chosen between sources."},
		func(ctx context.Context, _ *visitor, _ nothing) (any, error) {
			models, err := h.store.ListModels(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]domain, len(models))
			for i, m := range models {
				d := domain{Name: m.Name, Label: m.Label, Labels: m.Labels, SourcePriority: m.SourcePriority, Links: m.Links,
					Method: cmp.Or(m.Matching.Method, "weighted"), Rules: m.Matching.Rules, Auto: m.Matching.AutoThreshold, Review: m.Matching.ReviewThreshold,
					URL: h.site + "/#/d/" + m.Name}
				if s := m.Matching.Statistical; d.Method == "statistical" && s != nil {
					d.Auto, d.Review = s.Auto, s.Review
				}
				for _, a := range m.Attributes {
					d.Attributes = append(d.Attributes, attribute{a.Name, a.Label, a.Labels, a.Required, slices.Contains(m.Matching.Blocking, a.Name),
						a.Survivorship, a.Format, a.Allowed, a.CodeList})
				}
				out[i] = d
			}
			return map[string]any{"domains": out}, nil
		})

	type result struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	// search and fetch have the names and the answers that ChatGPT expects of a
	// source for its research.
	add(b, tool{name: "search", title: "Search golden records", role: auth.Viewer,
		about: "Finds golden records in every domain that contain all of the words in any of their values. It returns at most 20 records of each domain. Read one with fetch. To go through all records of one domain, use list_records. For an exact email address, phone number or source id, use lookup_record."},
		func(ctx context.Context, _ *visitor, in struct {
			Query string `json:"query" jsonschema:"Words to look for, such as a name. Accents, capital letters and the order do not matter. Write a phone number as it is in the record."`
		}) (any, error) {
			results := []result{}
			if match.Fold(in.Query) == "" {
				return map[string]any{"results": results}, nil
			}
			models, err := h.store.ListModels(ctx)
			if err != nil {
				return nil, err
			}
			for _, m := range models {
				found, err := h.store.ListGolden(ctx, m.Name, in.Query, "", 20)
				if err != nil {
					return nil, err
				}
				for _, g := range found {
					results = append(results, result{g.ID, m.Label + ": " + title(m.Model, g.Attributes), h.recordURL(g.ID)})
				}
			}
			return map[string]any{"results": results}, nil
		})

	add(b, tool{name: "fetch", title: "Read a golden record", role: auth.Viewer,
		about: "Returns everything about one golden record as text: each golden value and the source it comes from, the source records behind it with the values that were not used and why, corrections by people, links to other records and the history. The id of a record that was merged into another leads to the one that remains."},
		func(ctx context.Context, _ *visitor, in struct {
			ID string `json:"id" jsonschema:"The id of a golden record."`
		}) (any, error) {
			if !uuidPattern.MatchString(in.ID) {
				return nil, store.ErrNotFound
			}
			g, err := h.store.GetGolden(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			m, err := h.store.Model(ctx, g.EntityType)
			if err != nil {
				return nil, err
			}
			return struct {
				result
				Text     string            `json:"text"`
				Metadata map[string]string `json:"metadata"`
			}{result{g.ID, m.Label + ": " + title(m, g.Attributes), h.recordURL(g.ID)}, describe(m, g), map[string]string{"domain": g.EntityType,
				"version": strconv.Itoa(g.Version), "updated_at": g.UpdatedAt.Format(time.RFC3339), "source_count": strconv.Itoa(g.Sources)}}, nil
		})

	add(b, tool{name: "list_records", title: "List golden records", role: auth.Viewer,
		about: "Lists the golden records of one domain with their values, 50 at a time. With query, only those that contain all of the words."},
		func(ctx context.Context, _ *visitor, in struct {
			Domain string `json:"domain" jsonschema:"The name of a domain from list_domains."`
			Query  string `json:"query,omitempty" jsonschema:"Words to look for. Accents and capital letters do not matter."`
			Next   string `json:"next,omitempty" jsonschema:"The next value of the previous answer, to get the records after it. Leave it out at first."`
		}) (any, error) {
			if _, err := h.domain(ctx, in.Domain); err != nil {
				return nil, err
			}
			if in.Next != "" && !uuidPattern.MatchString(in.Next) {
				return nil, problem("next has to be the next value of the previous answer.")
			}
			found, err := h.store.ListGolden(ctx, in.Domain, in.Query, in.Next, page)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"records": h.records(found)}
			if len(found) == page {
				out["next"] = found[page-1].ID
			}
			return out, nil
		})

	add(b, tool{name: "lookup_record", title: "Look up a golden record", role: auth.Viewer,
		about: "Finds the golden record of a source record, or those with exactly this value. Give either source and source_id, or attribute and value. Values are compared after cleaning, so 090 123 4567 and +84901234567 are the same phone number."},
		func(ctx context.Context, _ *visitor, in struct {
			Domain    string `json:"domain" jsonschema:"The name of a domain from list_domains."`
			Source    string `json:"source,omitempty" jsonschema:"The name of a source system, such as crm."`
			SourceID  string `json:"source_id,omitempty" jsonschema:"The id of the record in that system."`
			Attribute string `json:"attribute,omitempty" jsonschema:"An attribute that has lookup in list_domains, such as email."`
			Value     string `json:"value,omitempty" jsonschema:"The value to find."`
		}) (any, error) {
			if _, err := h.domain(ctx, in.Domain); err != nil {
				return nil, err
			}
			if bySource := in.Source != "" && in.SourceID != ""; bySource == (in.Attribute != "" && in.Value != "") {
				return nil, problem("Give either source and source_id, or attribute and value.")
			}
			found, err := h.store.Lookup(ctx, in.Domain, in.Source, in.SourceID, in.Attribute, in.Value)
			if err != nil {
				return nil, err
			}
			return map[string]any{"records": h.records(found)}, nil
		})
}

// plain keeps a value on one line, so that it cannot look like another part of
// the description.
var plain = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\u2028", " ", "\u2029", " ").Replace

// describe writes a golden record as text. Long lists are cut, because the rest
// is on the page of the record.
func describe(m *model.Model, g *store.GoldenDetail) string {
	const most = 40
	var b strings.Builder
	rest := func(n int, what string) {
		if n > most {
			fmt.Fprintf(&b, "… and %d more %s on the page of the record\n", n-most, what)
		}
	}
	name := func(r store.SourceRecord) string { return plain(r.Source + " " + r.SourceID) }
	from := map[int64]string{}
	for _, r := range g.Records {
		from[r.ID] = name(r)
	}
	corrected := map[string]store.Correction{}
	for _, c := range g.Corrections {
		corrected[c.Attribute] = c
	}

	b.WriteString("Golden values\n")
	for _, a := range m.Attributes {
		v, ok := g.Attributes[a.Name]
		if !ok {
			continue
		}
		origin := "from " + from[g.Provenance[a.Name]]
		if c, ok := corrected[a.Name]; ok {
			origin = "corrected by " + plain(c.Actor) + " on " + c.CreatedAt.Format(time.DateOnly)
		}
		fmt.Fprintf(&b, "- %s: %s (%s)\n", a.Name, plain(v), origin)
	}

	b.WriteString("\nSource records\n")
	for _, r := range g.Records[:min(len(g.Records), most)] {
		fmt.Fprintf(&b, "- %s, source_record_id %d, updated %s\n", name(r), r.ID, r.UpdatedAt.Format(time.RFC3339))
		for _, a := range slices.Sorted(maps.Keys(r.Attributes)) {
			fmt.Fprintf(&b, "  - %s: %s", a, plain(r.Attributes[a]))
			if why := r.Issues[a]; why != "" {
				fmt.Fprintf(&b, " (not used: %s)", why)
			}
			b.WriteByte('\n')
		}
	}
	rest(len(g.Records), "source records")

	if len(g.Links) > 0 {
		b.WriteString("\nLinks\n")
		for _, l := range g.Links[:min(len(g.Links), most)] {
			target := plain(l.Source+" "+l.SourceID) + ", not loaded yet"
			if l.GoldenID != "" {
				target = plain(l.Name) + ", id " + l.GoldenID
			}
			direction := "this record"
			if l.Incoming {
				direction = "to this record"
			}
			fmt.Fprintf(&b, "- %s (%s): %s %s\n", l.Type, direction, l.EntityType, target)
		}
		rest(len(g.Links), "links")
	}

	b.WriteString("\nHistory, newest first\n")
	for _, c := range g.History[:min(len(g.History), most)] {
		fmt.Fprintf(&b, "- version %d, %s: %s, by %s\n", c.Version, c.ChangedAt.Format(time.RFC3339), plain(c.Reason), plain(c.Actor))
	}
	rest(len(g.History), "versions")
	return b.String()
}

func (h *server) qualityTools(b *toolbox) {
	type side struct {
		ID         int64             `json:"source_record_id"`
		Source     string            `json:"source"`
		SourceID   string            `json:"source_id"`
		Attributes map[string]string `json:"attributes"`
		Issues     map[string]string `json:"not_used,omitempty"`
		UpdatedAt  time.Time         `json:"updated_at"`
	}
	type pair struct {
		ID    int64        `json:"pair_id"`
		Score float64      `json:"score"`
		A     side         `json:"a"`
		B     side         `json:"b"`
		Parts []match.Part `json:"parts"`
	}
	sideOf := func(r store.SourceRecord) side {
		return side{r.ID, r.Source, r.SourceID, r.Attributes, r.Issues, r.UpdatedAt}
	}
	add(b, tool{name: "list_duplicates", title: "List possible duplicates", role: auth.Viewer,
		about: "Lists pairs of source records that may be the same thing and wait for a person to decide, most alike first. parts says for each attribute how alike the values are, from 0 to 1, and what this adds to the score. An attribute without a usable value on both sides is missing there."},
		func(ctx context.Context, _ *visitor, in struct {
			Domain string `json:"domain" jsonschema:"The name of a domain from list_domains."`
			Limit  int    `json:"limit,omitempty" jsonschema:"How many pairs, up to 50. 20 without it."`
		}) (any, error) {
			if _, err := h.domain(ctx, in.Domain); err != nil {
				return nil, err
			}
			limit := min(max(cmp.Or(in.Limit, 20), 1), page)
			found, err := h.store.ListReviews(ctx, in.Domain, limit+1)
			if err != nil {
				return nil, err
			}
			pairs := []pair{}
			for _, r := range found[:min(len(found), limit)] {
				pairs = append(pairs, pair{r.ID, r.Score, sideOf(r.A), sideOf(r.B), r.Parts})
			}
			return map[string]any{"pairs": pairs, "more": len(found) > limit, "url": h.site + "/#/d/" + in.Domain + "/reviews"}, nil
		})

	add(b, tool{name: "get_quality", title: "Get match quality", role: auth.Viewer,
		about: "Says how well the matching rules of a domain agree with the pairs that people have labelled. All shares go from 0 to 1. auto_precision is how many automatic merges are right, auto_recall how many true pairs merge by themselves, found how many merge or wait for a person, and review_share how many of all compared pairs wait for a person. With few labelled pairs the numbers mean little."},
		func(ctx context.Context, _ *visitor, in struct {
			Domain string `json:"domain" jsonschema:"The name of a domain from list_domains."`
		}) (any, error) {
			if _, err := h.domain(ctx, in.Domain); err != nil {
				return nil, err
			}
			q, err := h.store.Quality(ctx, in.Domain, nil)
			if err != nil {
				return nil, err
			}
			return struct {
				store.Quality
				Note string `json:"note,omitempty"`
				URL  string `json:"url"`
			}{q.Current, q.Note, h.site + "/#/d/" + in.Domain + "/quality"}, nil
		})

	type summary struct {
		Name     string `json:"name"`
		Label    string `json:"label"`
		Codes    int    `json:"codes"`
		Mappings int    `json:"mappings"`
		Unmapped int    `json:"unmapped"`
	}
	add(b, tool{name: "get_reference_data", title: "Get reference data", role: auth.Viewer,
		about: "Without list, returns the code lists, such as provinces, and how many codes each has. With list, returns its standard codes, how the codes of each source are mapped to them, and the codes of sources that have no mapping yet, with the number of records."},
		func(ctx context.Context, _ *visitor, in struct {
			List string `json:"list,omitempty" jsonschema:"The name of a code list."`
		}) (any, error) {
			if in.List != "" {
				return h.codeList(ctx, in.List)
			}
			lists, err := h.store.CodeLists(ctx)
			out := make([]summary, len(lists))
			for i, l := range lists {
				out[i] = summary{l.Name, l.Label, len(l.Codes), len(l.Mappings), len(l.Unmapped)}
			}
			return map[string]any{"lists": out, "url": h.site + "/#/codes"}, err
		})
}

func (h *server) codeList(ctx context.Context, name string) (*store.CodeList, error) {
	lists, err := h.store.CodeLists(ctx)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(lists))
	for i := range lists {
		if names[i] = lists[i].Name; names[i] == name {
			return &lists[i], nil
		}
	}
	if len(names) == 0 {
		return nil, problem("There are no code lists yet.")
	}
	return nil, problem(fmt.Sprintf("There is no code list %q. The lists are: %s.", name, strings.Join(names, ", ")))
}

func (h *server) loadTools(b *toolbox) {
	add(b, tool{name: "list_jobs", title: "List loads and other jobs", role: auth.Steward,
		about: "Lists the 50 newest loads of data, and runs of the matching after a change of the rules. bad is the number of refused rows; read them with list_refused_rows."},
		func(ctx context.Context, _ *visitor, _ nothing) (any, error) {
			jobs, err := h.store.ListJobs(ctx, page)
			return map[string]any{"jobs": append([]store.Job{}, jobs...), "url": h.site + "/#/jobs"}, err
		})

	type row struct {
		Line       int64             `json:"line"`
		Problem    string            `json:"problem"`
		Source     string            `json:"source"`
		SourceID   string            `json:"source_id"`
		Attributes map[string]string `json:"attributes"`
	}
	add(b, tool{name: "list_refused_rows", title: "List refused rows of a load", role: auth.Steward,
		about: "Lists the rows of a load that could not be stored and what is wrong with each, 50 at a time. They are deleted after 7 days."},
		func(ctx context.Context, _ *visitor, in struct {
			JobID int64 `json:"job_id" jsonschema:"The id of a job from list_jobs."`
			Next  int64 `json:"next,omitempty" jsonschema:"The next value of the previous answer, to get the rows after it. Leave it out at first."`
		}) (any, error) {
			if _, err := h.store.GetJob(ctx, in.JobID); err != nil {
				return nil, err
			}
			// Lines count from 1.
			found, err := h.store.BadRows(ctx, in.JobID, in.Next, page)
			if err != nil {
				return nil, err
			}
			rows := []row{}
			for _, r := range found {
				rows = append(rows, row{r.Line, r.Error, r.Record.Source, r.Record.SourceID, r.Record.Attributes})
			}
			out := map[string]any{"rows": rows}
			if len(rows) == page {
				out["next"] = rows[page-1].Line
			}
			return out, nil
		})
}

func (h *server) stewardTools(b *toolbox) {
	add(b, tool{name: "decide_duplicate", title: "Decide on a possible duplicate", role: auth.Steward, write: true,
		about:   "Saves the decision about a pair from list_duplicates. merge puts both, and everything merged with them before, under one golden record. keep_apart is remembered, and the pair does not come back. Show the person the pair and ask first, unless they have told you how to decide. If it is not clear, leave the pair alone.",
		choices: map[string][]any{"decision": {"merge", "keep_apart"}}},
		func(ctx context.Context, v *visitor, in struct {
			PairID   int64  `json:"pair_id" jsonschema:"The pair_id from list_duplicates."`
			Decision string `json:"decision" jsonschema:"merge if they are the same thing, keep_apart if not."`
		}) (any, error) {
			return map[string]string{"saved": in.Decision}, h.store.Decide(ctx, in.PairID, in.Decision == "merge", v.actor)
		})

	add(b, tool{name: "split_record", title: "Split off a source record", role: auth.Steward, write: true,
		about: "Undoes a wrong merge: moves one source record out of its golden record into a new one. The two are not merged again."},
		func(ctx context.Context, v *visitor, in struct {
			ID int64 `json:"source_record_id" jsonschema:"The source_record_id from fetch."`
		}) (any, error) {
			id, err := h.store.Split(ctx, in.ID, v.actor)
			return map[string]string{"new_golden_id": id, "url": h.recordURL(id)}, err
		})

	set := func(ctx context.Context, v *visitor, id, attribute string, value *string) (any, error) {
		if !uuidPattern.MatchString(id) {
			return nil, store.ErrNotFound
		}
		err := h.store.SetValue(ctx, id, attribute, value, v.actor)
		if value == nil && errors.Is(err, store.ErrNotFound) {
			return nil, problem("This record has no correction of this attribute.")
		}
		return map[string]string{"id": id, "url": h.recordURL(id)}, err
	}
	add(b, tool{name: "correct_value", title: "Correct a golden value", role: auth.Steward, write: true,
		about: "Sets one value of a golden record by hand. It then counts whatever the sources send, until remove_correction. Only use a value that the person gave or confirmed. Tell them to have a wrong value corrected in the source system too."},
		func(ctx context.Context, v *visitor, in struct {
			ID        string `json:"id" jsonschema:"The id of the golden record."`
			Attribute string `json:"attribute" jsonschema:"The name of the attribute, such as address."`
			Value     string `json:"value" jsonschema:"The right value."`
		}) (any, error) {
			return set(ctx, v, in.ID, in.Attribute, &in.Value)
		})
	add(b, tool{name: "remove_correction", title: "Remove a correction", role: auth.Steward, write: true,
		about: "Removes the value that a person set by hand, so that the sources decide again."},
		func(ctx context.Context, v *visitor, in struct {
			ID        string `json:"id" jsonschema:"The id of the golden record."`
			Attribute string `json:"attribute" jsonschema:"The name of the attribute."`
		}) (any, error) {
			return set(ctx, v, in.ID, in.Attribute, nil)
		})

	type mapping struct {
		Source     string `json:"source" jsonschema:"The name of the source system."`
		SourceCode string `json:"source_code" jsonschema:"The code that this source uses."`
		Code       string `json:"code" jsonschema:"A standard code of the list."`
	}
	add(b, tool{name: "map_codes", title: "Map codes of a source", role: auth.Steward, write: true,
		about: "Says which standard code a code of a source stands for, such as HCM for 79. get_reference_data lists the ones without a mapping. An earlier mapping of the same code is replaced, all others stay. Every domain that uses the list is matched again afterwards, so send all mappings in one call."},
		func(ctx context.Context, v *visitor, in struct {
			List     string    `json:"list" jsonschema:"The name of the code list."`
			Mappings []mapping `json:"mappings" jsonschema:"The mappings to add."`
		}) (any, error) {
			if len(in.Mappings) == 0 {
				return nil, problem("There are no mappings to add.")
			}
			l, err := h.codeList(ctx, in.List)
			if err != nil {
				return nil, err
			}
			for _, x := range in.Mappings {
				l.Mappings = slices.DeleteFunc(l.Mappings, func(m store.Mapping) bool { return m.Source == x.Source && m.SourceCode == x.SourceCode })
				l.Mappings = append(l.Mappings, store.Mapping(x))
			}
			return map[string]int{"added": len(in.Mappings)}, h.store.SaveCodeList(ctx, *l, v.actor)
		})
}

func (h *server) adminTools(b *toolbox) {
	add(b, tool{name: "list_audit_log", title: "List the audit log", role: auth.Admin,
		about: "Lists who did what and when, newest first, 50 at a time. It never has the values of a record."},
		func(ctx context.Context, _ *visitor, in struct {
			Next int64 `json:"next,omitempty" jsonschema:"The next value of the previous answer, to get older entries. Leave it out at first."`
		}) (any, error) {
			found, err := h.store.ListAudit(ctx, in.Next, page)
			out := map[string]any{"entries": append([]store.AuditEntry{}, found...)}
			if len(found) == page {
				out["next"] = found[page-1].ID
			}
			return out, err
		})
}
