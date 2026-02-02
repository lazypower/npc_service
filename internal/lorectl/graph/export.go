package graph

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
)

// ToJSON exports the graph to JSON format.
func (g *Graph) ToJSON() ([]byte, error) {
	return json.MarshalIndent(g, "", "  ")
}

// ToJSONCompact exports the graph to compact JSON format.
func (g *Graph) ToJSONCompact() ([]byte, error) {
	return json.Marshal(g)
}

// ToDOT exports the graph to GraphViz DOT format.
func (g *Graph) ToDOT() string {
	var buf strings.Builder

	buf.WriteString("digraph LoreGraph {\n")
	buf.WriteString("  rankdir=LR;\n")
	buf.WriteString("  node [shape=box, style=rounded];\n")
	buf.WriteString("  edge [fontsize=10];\n\n")

	// Write nodes (claims)
	buf.WriteString("  // Claims\n")
	for id, claim := range g.Claims {
		label := truncateString(claim.ClaimText, 50)
		label = escapeLabel(label)

		// Color based on conflict status
		color := "lightblue"
		if len(claim.ConflictGroups) > 0 {
			color = "lightyellow"
		}
		if len(claim.Duplicates) > 0 {
			color = "lightgreen"
		}

		buf.WriteString(fmt.Sprintf("  \"%s\" [label=\"%s\", fillcolor=%s, style=filled];\n",
			id, label, color))
	}

	buf.WriteString("\n")

	// Write edges (relations)
	buf.WriteString("  // Relations\n")
	for _, rel := range g.Relations {
		label := escapeLabel(rel.Verb)

		buf.WriteString(fmt.Sprintf("  \"%s\" -> \"%s\" [label=\"%s\"];\n",
			rel.SourceClaimID, rel.TargetClaimID, label))
	}

	// Write conflict edges (dashed red)
	if len(g.Conflicts) > 0 {
		buf.WriteString("\n  // Conflicts\n")
		for _, conflict := range g.Conflicts {
			for i := 0; i < len(conflict.ClaimIDs); i++ {
				for j := i + 1; j < len(conflict.ClaimIDs); j++ {
					buf.WriteString(fmt.Sprintf("  \"%s\" -> \"%s\" [style=dashed, color=red, dir=none, label=\"conflict\"];\n",
						conflict.ClaimIDs[i], conflict.ClaimIDs[j]))
				}
			}
		}
	}

	buf.WriteString("}\n")
	return buf.String()
}

// ToCSV exports the graph to CSV format.
// Returns two CSV strings: nodes and edges.
func (g *Graph) ToCSV() (nodes []byte, edges []byte, err error) {
	// Nodes CSV
	var nodesBuf bytes.Buffer
	nodesWriter := csv.NewWriter(&nodesBuf)

	// Header
	err = nodesWriter.Write([]string{
		"claim_id", "claim_text", "evidence", "chunk_id",
		"incoming_count", "outgoing_count", "has_conflicts", "is_duplicate",
	})
	if err != nil {
		return nil, nil, err
	}

	for id, claim := range g.Claims {
		err = nodesWriter.Write([]string{
			id,
			claim.ClaimText,
			claim.Evidence,
			claim.ChunkID,
			fmt.Sprintf("%d", len(claim.IncomingRelations)),
			fmt.Sprintf("%d", len(claim.OutgoingRelations)),
			fmt.Sprintf("%t", len(claim.ConflictGroups) > 0),
			fmt.Sprintf("%t", claim.DuplicateOf != ""),
		})
		if err != nil {
			return nil, nil, err
		}
	}
	nodesWriter.Flush()

	// Edges CSV
	var edgesBuf bytes.Buffer
	edgesWriter := csv.NewWriter(&edgesBuf)

	// Header
	err = edgesWriter.Write([]string{
		"relation_id", "source_claim_id", "target_claim_id",
		"relation_type", "direction", "evidence",
	})
	if err != nil {
		return nil, nil, err
	}

	for id, rel := range g.Relations {
		err = edgesWriter.Write([]string{
			id,
			rel.SourceClaimID,
			rel.TargetClaimID,
			rel.Verb,
			rel.Direction,
			rel.Evidence,
		})
		if err != nil {
			return nil, nil, err
		}
	}
	edgesWriter.Flush()

	return nodesBuf.Bytes(), edgesBuf.Bytes(), nil
}

// ToMermaid exports the graph to Mermaid diagram format.
func (g *Graph) ToMermaid() string {
	var buf strings.Builder

	buf.WriteString("graph LR\n")

	// Write nodes
	for id, claim := range g.Claims {
		label := truncateString(claim.ClaimText, 40)
		label = escapeMermaidLabel(label)

		// Style based on status
		if len(claim.ConflictGroups) > 0 {
			buf.WriteString(fmt.Sprintf("  %s[\"%s\"]:::conflict\n", sanitizeID(id), label))
		} else if len(claim.Duplicates) > 0 {
			buf.WriteString(fmt.Sprintf("  %s[\"%s\"]:::merged\n", sanitizeID(id), label))
		} else {
			buf.WriteString(fmt.Sprintf("  %s[\"%s\"]\n", sanitizeID(id), label))
		}
	}

	buf.WriteString("\n")

	// Write edges
	for _, rel := range g.Relations {
		label := escapeMermaidLabel(rel.Verb)
		buf.WriteString(fmt.Sprintf("  %s -->|\"%s\"| %s\n",
			sanitizeID(rel.SourceClaimID),
			label,
			sanitizeID(rel.TargetClaimID)))
	}

	// Write styles
	buf.WriteString("\n")
	buf.WriteString("  classDef conflict fill:#ffcccc,stroke:#ff0000\n")
	buf.WriteString("  classDef merged fill:#ccffcc,stroke:#00ff00\n")

	return buf.String()
}

// Summary returns a text summary of the graph.
func (g *Graph) Summary() string {
	var buf strings.Builder

	buf.WriteString("=== Graph Summary ===\n\n")

	if g.DocID != "" {
		buf.WriteString(fmt.Sprintf("Document: %s\n", g.DocID))
	}

	buf.WriteString(fmt.Sprintf("Claims: %d\n", g.Stats.TotalClaims))
	buf.WriteString(fmt.Sprintf("Relations: %d\n", g.Stats.TotalRelations))
	buf.WriteString(fmt.Sprintf("Conflicts: %d\n", g.Stats.TotalConflicts))
	buf.WriteString(fmt.Sprintf("Duplicates Merged: %d\n", g.Stats.DuplicatesMerged))
	buf.WriteString(fmt.Sprintf("Orphan Claims: %d\n", g.Stats.OrphanClaims))
	buf.WriteString(fmt.Sprintf("Connected Components: %d\n", g.Stats.ConnectedComponents))

	if len(g.Conflicts) > 0 {
		buf.WriteString("\n=== Conflicts ===\n")
		for _, conflict := range g.Conflicts {
			buf.WriteString(fmt.Sprintf("\n[%s]\n", conflict.GroupID))
			buf.WriteString(fmt.Sprintf("  Reason: %s\n", conflict.Reason))
			buf.WriteString(fmt.Sprintf("  Claims: %v\n", conflict.ClaimIDs))
		}
	}

	return buf.String()
}

// Helper functions

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func escapeLabel(s string) string {
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	return s
}

func escapeMermaidLabel(s string) string {
	s = strings.ReplaceAll(s, "\"", "'")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "[", "(")
	s = strings.ReplaceAll(s, "]", ")")
	return s
}

func sanitizeID(id string) string {
	// Replace non-alphanumeric chars with underscore
	var result strings.Builder
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			result.WriteRune(r)
		} else {
			result.WriteRune('_')
		}
	}

	s := result.String()
	// Ensure it starts with a letter
	if len(s) > 0 && s[0] >= '0' && s[0] <= '9' {
		s = "n" + s
	}
	return s
}

// ExportFormat represents the export format type.
type ExportFormat string

const (
	FormatJSON    ExportFormat = "json"
	FormatDOT     ExportFormat = "dot"
	FormatCSV     ExportFormat = "csv"
	FormatMermaid ExportFormat = "mermaid"
	FormatSummary ExportFormat = "summary"
)

// Export exports the graph in the specified format.
func (g *Graph) Export(format ExportFormat) ([]byte, error) {
	switch format {
	case FormatJSON:
		return g.ToJSON()
	case FormatDOT:
		return []byte(g.ToDOT()), nil
	case FormatMermaid:
		return []byte(g.ToMermaid()), nil
	case FormatSummary:
		return []byte(g.Summary()), nil
	case FormatCSV:
		nodes, edges, err := g.ToCSV()
		if err != nil {
			return nil, err
		}
		// Combine with separator
		combined := append([]byte("=== NODES ===\n"), nodes...)
		combined = append(combined, []byte("\n=== EDGES ===\n")...)
		combined = append(combined, edges...)
		return combined, nil
	default:
		return nil, fmt.Errorf("unsupported export format: %s", format)
	}
}
