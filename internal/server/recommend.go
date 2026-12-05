package server

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"archanalyser/internal/analyze"
	"archanalyser/internal/graph"
	"archanalyser/internal/store"
	"archanalyser/internal/view"
)

// handleRecommendations suggests improvements for a scope: tags to add (JSON, CSV or an AWS CLI
// script the user runs himself: ArchAnalyser stays read-only), naming issues, findings by check.
func (s *Server) handleRecommendations(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	format := r.URL.Query().Get("format")
	if format != "" && format != "json" && format != "csv" && format != "sh" {
		badRequest(w, "format is json, csv or sh")
		return
	}
	g, cl := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	rec := cl.Recommend(g, recommendScope(g, scopeFromQuery(r)))
	if format == "" || format == "json" {
		writeJSON(w, http.StatusOK, rec)
		return
	}
	s.writeTags(w, r, a, sc, p.Name, g, rec, format)
}

// handleTagExport writes the tags chosen among the suggestions of a scope (all when ids or keys
// are left out) as a CSV file or an AWS CLI script.
func (s *Server) handleTagExport(w http.ResponseWriter, r *http.Request, a *Auth) {
	sc, p := s.scan(w, a, r.PathValue("id"), false)
	if sc == nil {
		return
	}
	var in struct {
		Format string   `json:"format"`
		IDs    []string `json:"ids"`
		Keys   []string `json:"keys"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Format != "csv" && in.Format != "sh" {
		badRequest(w, "format is csv or sh")
		return
	}
	g, cl := s.loadScanWith(w, sc)
	if g == nil {
		return
	}
	rec := cl.Recommend(g, recommendScope(g, scopeFromQuery(r)))
	pickSuggestions(rec, in.IDs, in.Keys)
	if len(rec.Suggestions) == 0 {
		badRequest(w, "no tag to add in this selection")
		return
	}
	s.writeTags(w, r, a, sc, p.Name, g, rec, in.Format)
}

// pickSuggestions keeps the chosen resources and tag keys; nil keeps them all. Only suggestions
// computed here can be written: the selection cannot add a resource or a value.
func pickSuggestions(rec *analyze.Recommendations, ids, keys []string) {
	keep := func(list []string) map[string]bool {
		if list == nil {
			return nil
		}
		m := map[string]bool{}
		for _, v := range list {
			m[v] = true
		}
		return m
	}
	idSet, keySet := keep(ids), keep(keys)
	out := rec.Suggestions[:0]
	for _, sg := range rec.Suggestions {
		if idSet != nil && !idSet[sg.ID] {
			continue
		}
		if keySet != nil {
			tags := map[string]string{}
			for k, v := range sg.Tags {
				if keySet[k] {
					tags[k] = v
				}
			}
			sg.Tags = tags
		}
		if len(sg.Tags) > 0 {
			out = append(out, sg)
		}
	}
	rec.Suggestions = out
}

func (s *Server) writeTags(w http.ResponseWriter, r *http.Request, a *Auth, sc *store.Scan, project string, g *graph.Scan, rec *analyze.Recommendations, format string) {
	name := safeFile(project) + "-tags-" + sc.CreatedAt[:10]
	detail := fmt.Sprintf("%s %s, %d resources", sc.ID, format, len(rec.Suggestions))
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, name))
		s.audit(r, a, "export.tags", project, detail)
		writeTagsCSV(w, rec)
		return
	}
	account := ""
	if len(g.Accounts) == 1 {
		account = g.Accounts[0].ID
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.sh"`, name))
	s.audit(r, a, "export.tags", project, detail)
	w.Write([]byte(TagScript(rec, project, sc.CreatedAt[:10], account)))
}

// recommendScope is what a scope covers for recommendations: the resources it matches directly
// (a program's own resources, not the neighbours shown around them), or a whole entry point path.
func recommendScope(g *graph.Scan, sp view.Scope) map[string]bool {
	if sp.Kind == "" || sp.Kind == "all" {
		return nil
	}
	all, seeds := view.Scoped(g, sp)
	if sp.Kind == "entry" {
		return all
	}
	return seeds
}

// noFormula neutralises spreadsheet formulas (CSV injection); encoding/csv does the quoting.
func noFormula(v string) string {
	if v != "" && strings.ContainsAny(v[:1], "=+-@\t\r") {
		return "'" + v
	}
	return v
}

func writeTagsCSV(w http.ResponseWriter, rec *analyze.Recommendations) {
	w.Write([]byte("\ufeff")) // UTF-8 mark for spreadsheets
	cw := csv.NewWriter(w)
	cw.Write([]string{"arn", "type", "name", "region", "key", "value"})
	for _, sg := range rec.Suggestions {
		keys := make([]string, 0, len(sg.Tags))
		for k := range sg.Tags {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			cw.Write([]string{noFormula(sg.ID), sg.Type, noFormula(sg.Name), sg.Region, noFormula(k), noFormula(sg.Tags[k])})
		}
	}
	cw.Flush()
}

// shellQuote quotes a value for a POSIX shell.
func shellQuote(v string) string {
	return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'"
}

func oneLine(v string) string {
	return strings.Map(func(r rune) rune {
		// "!" would trigger bash history expansion when the script is pasted
		if r < 0x20 || r == 0x7f || r == '!' {
			return ' '
		}
		return r
	}, v)
}

// tagScriptBody runs inside a subshell, so that "exit" ends the script and not the terminal it was
// pasted in. Each call tags up to 20 resources; a resource that fails is tried alone to learn why.
const tagScriptBody = `ok=0
failed=0
step=0
failures=''
tab=$(printf '\t')
if ! caller=$(aws sts get-caller-identity --query Account --output text 2>&1); then
  echo "The AWS CLI cannot sign in: $caller" >&2
  exit 2
fi
if [ -n "$account" ] && [ "$caller" != "$account" ]; then
  echo "These resources are in account $account, but the AWS CLI is signed in to account $caller." >&2
  exit 2
fi

# fail ARN MESSAGE
fail() {
  failed=$((failed + 1))
  failures="$failures  $1
    $(printf '%s' "$2" | tr '\n' ' ')
"
}

# tag_one REGION TAGS ARN
tag_one() {
  if msg=$(aws resourcegroupstaggingapi tag-resources --region "$1" --tags "$2" --resource-arn-list "$3" \
      --query 'FailedResourcesMap.*.[ErrorCode,ErrorMessage] | [0]' --output text 2>&1) && [ "$msg" = None ]; then
    ok=$((ok + 1))
  else
    fail "$3" "$msg"
  fi
}

# tag REGION TAGS ARN...
tag() {
  region=$1
  tags=$2
  shift 2
  step=$((step + 1))
  echo "[$step/$calls] $region, $# resources: $tags"
  if refused=$(aws resourcegroupstaggingapi tag-resources --region "$region" --tags "$tags" --resource-arn-list "$@" \
      --query 'keys(FailedResourcesMap || ` + "`{}`" + `)' --output text 2>&1); then
    for arn in "$@"; do
      case "$tab$refused$tab" in
        *"$tab$arn$tab"*) tag_one "$region" "$tags" "$arn" ;;
        *) ok=$((ok + 1)) ;;
      esac
    done
  else
    case $refused in
      *AccessDenied*|*UnauthorizedOperation*|*ExpiredToken*|*InvalidClientTokenId*|*credentials*)
        for arn in "$@"; do fail "$arn" "$refused"; done ;;
      *)
        # one refused resource (deleted since the scan) fails the whole call
        for arn in "$@"; do tag_one "$region" "$tags" "$arn"; done ;;
    esac
  fi
}
`

const tagScriptEnd = `
echo
if [ "$failed" -eq 0 ]; then
  echo "Done: $ok resources tagged."
  exit 0
fi
echo "Done: $ok resources tagged, $failed not tagged:"
printf '%s' "$failures"
exit 1
)
`

// TagScript writes a shell script that adds the suggested tags with the AWS CLI, 20 resources per
// call grouped by region and tag set. It goes on when a resource cannot be tagged, lists the
// failures at the end (exit status 1), and stops at once if the CLI is signed in to another
// account (exit status 2). It runs as a file or pasted in AWS CloudShell.
func TagScript(rec *analyze.Recommendations, project, date, account string) string {
	type group struct {
		region, tags string
		arns, names  []string
	}
	groups := map[string]*group{}
	for _, sg := range rec.Suggestions {
		tags, _ := json.Marshal(sg.Tags) // keys sorted
		k := sg.Region + "\x00" + string(tags)
		if groups[k] == nil {
			groups[k] = &group{region: sg.Region, tags: string(tags)}
		}
		groups[k].arns = append(groups[k].arns, sg.ID)
		groups[k].names = append(groups[k].names, sg.Name)
	}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	calls := 0
	for _, k := range keys {
		calls += (len(groups[k].arns) + 19) / 20
	}
	b.WriteString("#!/bin/sh\n")
	fmt.Fprintf(&b, "# Tags suggested by ArchAnalyser for %s (scan of %s): %d resources.\n", oneLine(project), date, len(rec.Suggestions))
	b.WriteString("# Review them, then run this script in AWS CloudShell or any shell with the AWS CLI v2, as an\n")
	b.WriteString("# identity allowed to tag: tag:TagResources and the tagging permission of each service (for\n")
	b.WriteString("# example lambda:TagResource). A resource that cannot be tagged (deleted since the scan,\n")
	b.WriteString("# permission missing) does not stop it: the failures are listed at the end.\n")
	b.WriteString("# ArchAnalyser itself only reads.\n(\n")
	fmt.Fprintf(&b, "account=%s\ncalls=%d\n", shellQuote(account), calls)
	b.WriteString(tagScriptBody)
	for _, k := range keys {
		g := groups[k]
		for i := 0; i < len(g.arns); i += 20 {
			end := min(i+20, len(g.arns))
			names := strings.Join(g.names[i:end], ", ")
			if len(names) > 300 {
				names = names[:300] + "…"
			}
			fmt.Fprintf(&b, "\n# %s\n", oneLine(names))
			fmt.Fprintf(&b, "tag %s %s", shellQuote(g.region), shellQuote(g.tags))
			for _, arn := range g.arns[i:end] {
				fmt.Fprintf(&b, " \\\n  %s", shellQuote(arn))
			}
			b.WriteString("\n")
		}
	}
	b.WriteString(tagScriptEnd)
	return b.String()
}
