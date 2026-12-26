package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/1112145/open-mdm/internal/model"
)

type codeTable struct {
	standard map[[2]string]string // list, folded code -> code
	mapped   map[[3]string]string // list, source, folded source code -> code
}

func (t *codeTable) Translate(list, source, code string) (string, bool) {
	folded := strings.ToUpper(code)
	if c, ok := t.mapped[[3]string{list, source, folded}]; ok {
		return c, true
	}
	c, ok := t.standard[[2]string{list, folded}]
	return c, ok
}

func loadCodes(ctx context.Context, q querier, m *model.Model) (*codeTable, error) {
	t := &codeTable{map[[2]string]string{}, map[[3]string]string{}}
	var lists []string
	for _, a := range m.Attributes {
		if a.CodeList != "" {
			lists = append(lists, a.CodeList)
		}
	}
	if len(lists) == 0 {
		return t, nil
	}
	rows, err := q.Query(ctx, `SELECT list, '', code, code FROM codes WHERE list = ANY($1)
		UNION ALL SELECT list, source, source_code, code FROM code_mappings WHERE list = ANY($1)`, lists)
	if err != nil {
		return nil, err
	}
	var list, source, from, to string
	_, err = pgx.ForEachRow(rows, []any{&list, &source, &from, &to}, func() error {
		if source == "" {
			t.standard[[2]string{list, strings.ToUpper(from)}] = to
		} else {
			t.mapped[[3]string{list, source, strings.ToUpper(from)}] = to
		}
		return nil
	})
	return t, err
}

type Code struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}
type Mapping struct {
	Source     string `json:"source"`
	SourceCode string `json:"source_code"`
	Code       string `json:"code"`
}

// Unmapped is a source code that has no standard code yet.
type Unmapped struct {
	Source     string `json:"source"`
	SourceCode string `json:"source_code"`
	Records    int64  `json:"records"`
}

type CodeList struct {
	Name     string     `json:"name"`
	Label    string     `json:"label"`
	Codes    []Code     `json:"codes"`
	Mappings []Mapping  `json:"mappings"`
	Unmapped []Unmapped `json:"unmapped"`
}

func (s *Store) CodeLists(ctx context.Context) ([]CodeList, error) {
	rows, err := s.pool.Query(ctx, `SELECT name, label FROM code_lists ORDER BY name`)
	if err != nil {
		return nil, err
	}
	lists, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (CodeList, error) {
		l := CodeList{Codes: []Code{}, Mappings: []Mapping{}, Unmapped: []Unmapped{}}
		err := row.Scan(&l.Name, &l.Label)
		return l, err
	})
	if err != nil {
		return nil, err
	}
	models, err := s.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	for i := range lists {
		l := &lists[i]
		rows, err := s.pool.Query(ctx, `SELECT code, label FROM codes WHERE list = $1 ORDER BY code`, l.Name)
		if err != nil {
			return nil, err
		}
		if l.Codes, err = pgx.AppendRows(l.Codes, rows, pgx.RowToStructByPos[Code]); err != nil {
			return nil, err
		}
		if rows, err = s.pool.Query(ctx, `SELECT source, source_code, code FROM code_mappings WHERE list = $1 ORDER BY 1, 2`, l.Name); err != nil {
			return nil, err
		}
		if l.Mappings, err = pgx.AppendRows(l.Mappings, rows, pgx.RowToStructByPos[Mapping]); err != nil {
			return nil, err
		}
		for _, m := range models {
			for _, a := range m.Attributes {
				if a.CodeList != l.Name {
					continue
				}
				rows, err := s.pool.Query(ctx, `SELECT source, attributes->>$2 AS code, count(*) FROM source_records
					WHERE entity_type = $1 AND issues <> '{}' AND issues ? $2 GROUP BY 1, 2 ORDER BY 3 DESC LIMIT 200`, m.Name, a.Name)
				if err != nil {
					return nil, err
				}
				var u Unmapped
				if _, err := pgx.ForEachRow(rows, []any{&u.Source, &u.SourceCode, &u.Records}, func() error {
					l.Unmapped = append(l.Unmapped, u)
					return nil
				}); err != nil {
					return nil, err
				}
			}
		}
	}
	return lists, nil
}

// SaveCodeList replaces a list with its codes and mappings, then runs the
// domains that use it through matching again.
func (s *Store) SaveCodeList(ctx context.Context, l CodeList, actor string) error {
	if l.Name == "" || l.Label == "" {
		return fmt.Errorf("%w: a code list needs a name and a label", ErrInvalid)
	}
	codes, mappings := make([][]any, len(l.Codes)), make([][]any, len(l.Mappings))
	known := map[string]bool{}
	for i, c := range l.Codes {
		if c.Code == "" || known[c.Code] {
			return fmt.Errorf("%w: code %q is empty or listed twice", ErrInvalid, c.Code)
		}
		known[c.Code] = true
		codes[i] = []any{l.Name, c.Code, c.Label}
	}
	seen := map[[2]string]bool{}
	for i, m := range l.Mappings {
		k := [2]string{m.Source, m.SourceCode}
		if m.Source == "" || m.SourceCode == "" || !known[m.Code] || seen[k] {
			return fmt.Errorf("%w: mapping %s/%s is incomplete, repeated or points to an unknown code", ErrInvalid, m.Source, m.SourceCode)
		}
		seen[k] = true
		mappings[i] = []any{l.Name, m.Source, m.SourceCode, m.Code}
	}
	models, err := s.ListModels(ctx)
	if err != nil {
		return err
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO code_lists (name, label) VALUES ($1, $2)
			ON CONFLICT (name) DO UPDATE SET label = excluded.label`, l.Name, l.Label); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM codes WHERE list = $1`, l.Name); err != nil {
			return err
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"codes"}, []string{"list", "code", "label"}, pgx.CopyFromRows(codes)); err != nil {
			return err
		}
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"code_mappings"}, []string{"list", "source", "source_code", "code"}, pgx.CopyFromRows(mappings)); err != nil {
			return err
		}
		for _, m := range models {
			for _, a := range m.Attributes {
				if a.CodeList == l.Name {
					if err := startRematch(ctx, tx, m.Name, "Code list "+l.Name, actor); err != nil {
						return err
					}
					break
				}
			}
		}
		return audit(ctx, tx, actor, "change code list", "", "", map[string]any{"list": l.Name})
	})
	s.wake()
	return err
}
