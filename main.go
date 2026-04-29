package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type HeadingNode struct {
	Level    int            `json:"level" yaml:"level"`
	Name     string         `json:"name" yaml:"name"`
	Text     string         `json:"text" yaml:"text"`
	Children []*HeadingNode `json:"children,omitempty" yaml:"children,omitempty"`
}

type Document struct {
	Title    string         `json:"title,omitempty" yaml:"title,omitempty"`
	Headings []*HeadingNode `json:"headings" yaml:"headings"`
}

func parseMarkdown(r io.Reader) (*Document, error) {
	scanner := bufio.NewScanner(r)
	var root []*HeadingNode
	var stack []*HeadingNode

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)

		// Check if this is a heading
		if strings.HasPrefix(trimmed, "#") {
			// Count the number of # characters
			level := 0
			for i, ch := range trimmed {
				if ch == '#' {
					level = i + 1
				} else {
					break
				}
			}

			if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
				name := strings.TrimSpace(trimmed[level:])
				node := &HeadingNode{Level: level, Name: name}

				// Find the parent in the stack
				for len(stack) > 0 && stack[len(stack)-1].Level >= node.Level {
					stack = stack[:len(stack)-1]
				}
				if len(stack) == 0 {
					root = append(root, node)
				} else {
					parent := stack[len(stack)-1]
					parent.Children = append(parent.Children, node)
				}
				stack = append(stack, node)
			}
		} else if len(stack) > 0 {
			// Add content to the current heading
			if trimmed != "" {
				if stack[len(stack)-1].Text != "" {
					stack[len(stack)-1].Text += "\n"
				}
				stack[len(stack)-1].Text += trimmed
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	var title string
	if len(root) > 0 && root[0].Level == 1 {
		title = root[0].Name
	}

	return &Document{Title: title, Headings: root}, nil
}

func readInput(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(path)
}

func decodeDocument(path, inFormat string) (*Document, error) {
	b, err := readInput(path)
	if err != nil {
		return nil, err
	}
	var doc Document
	format := inFormat
	if format == "auto" {
		trim := strings.TrimSpace(string(b))
		if strings.HasPrefix(trim, "{") || strings.HasPrefix(trim, "[") {
			format = "json"
		} else {
			format = "yaml"
		}
	}

	switch format {
	case "json":
		if err := json.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
	case "yaml":
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported format: %s", format)
	}
	return &doc, nil
}

func renderMarkdown(doc *Document) string {
	var buf bytes.Buffer
	for i, h := range doc.Headings {
		if i > 0 {
			buf.WriteString("\n")
		}
		renderHeading(&buf, h)
	}
	return strings.TrimSpace(buf.String()) + "\n"
}

func renderHeading(buf *bytes.Buffer, n *HeadingNode) {
	lvl := n.Level
	if lvl < 1 {
		lvl = 1
	}
	if lvl > 6 {
		lvl = 6
	}
	buf.WriteString(strings.Repeat("#", lvl))
	buf.WriteString(" ")
	buf.WriteString(strings.TrimSpace(n.Name))
	buf.WriteString("\n")

	if t := strings.TrimSpace(n.Text); t != "" {
		buf.WriteString("\n")
		buf.WriteString(t)
		buf.WriteString("\n")
	}

	for _, c := range n.Children {
		buf.WriteString("\n")
		renderHeading(buf, c)
	}
}

func main() {
	var outputYAML bool
	root := &cobra.Command{
		Use:   "mdquery",
		Short: "Convert Markdown to queryable JSON/YAML (headings tree)",
		Long:  "Parse Markdown and output a structured representation of headings. Useful for querying with yq.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Legacy compatibility: `mdquery <file>` behaves as parse.
			path := "-"
			if len(args) == 1 {
				path = args[0]
			}
			raw, err := readInput(path)
			if err != nil {
				return err
			}
			doc, err := parseMarkdown(bytes.NewReader(raw))
			if err != nil {
				return err
			}
			if outputYAML {
				enc := yaml.NewEncoder(os.Stdout)
				enc.SetIndent(2)
				defer enc.Close()
				return enc.Encode(doc)
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(doc)
		},
	}
	root.PersistentFlags().BoolVarP(&outputYAML, "yaml", "y", false, "Output YAML instead of JSON")

	parseCmd := &cobra.Command{
		Use:   "parse <file>",
		Short: "Parse Markdown into structured JSON/YAML",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return root.RunE(cmd, args)
		},
	}

	queryCmd := &cobra.Command{
		Use:   "query <file>",
		Short: "Query headings by level and/or pattern",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := args[0]
			raw, err := readInput(path)
			if err != nil {
				return err
			}
			doc, err := parseMarkdown(bytes.NewReader(raw))
			if err != nil {
				return err
			}

			levelSpec, _ := cmd.Flags().GetString("level")
			pattern, _ := cmd.Flags().GetString("pattern")

			levelOK := func(lvl int) bool {
				if levelSpec == "" {
					return true
				}
				parts := strings.FieldsFunc(levelSpec, func(r rune) bool { return r == ',' || r == '-' })
				if len(parts) == 1 {
					n, _ := strconv.Atoi(parts[0])
					return lvl == n
				} else if len(parts) == 2 && strings.Contains(levelSpec, "-") {
					min, _ := strconv.Atoi(parts[0])
					max, _ := strconv.Atoi(parts[1])
					return lvl >= min && lvl <= max
				}
				for _, p := range parts {
					n, _ := strconv.Atoi(p)
					if lvl == n {
						return true
					}
				}
				return false
			}

			textOK := func(text string) bool {
				if pattern == "" {
					return true
				}
				matched, _ := filepath.Match(pattern, text)
				return matched
			}

			var matches []map[string]interface{}
			var dfs func(*HeadingNode, []string)
			dfs = func(node *HeadingNode, ancestors []string) {
				currentPath := append(ancestors, node.Name)
				if levelOK(node.Level) && textOK(node.Name) {
					matches = append(matches, map[string]interface{}{
						"level": node.Level,
						"name":  node.Name,
						"path":  strings.Join(currentPath, " > "),
					})
				}
				for _, child := range node.Children {
					dfs(child, currentPath)
				}
			}
			for _, rootNode := range doc.Headings {
				dfs(rootNode, []string{})
			}

			if outputYAML {
				enc := yaml.NewEncoder(os.Stdout)
				enc.SetIndent(2)
				defer enc.Close()
				return enc.Encode(matches)
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(matches)
		},
	}
	queryCmd.Flags().String("level", "", "Filter by heading level(s): single (2), range (1-3), or list (1,2,3)")
	queryCmd.Flags().String("pattern", "", "Glob pattern to match heading text (e.g., '*Zurich*')")

	var inFormat string
	renderCmd := &cobra.Command{
		Use:   "render <file>",
		Short: "Render structured JSON/YAML headings back into Markdown",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			doc, err := decodeDocument(args[0], inFormat)
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(os.Stdout, renderMarkdown(doc))
			return err
		},
	}
	renderCmd.Flags().StringVar(&inFormat, "in-format", "auto", "Input format: auto|json|yaml")

	root.AddCommand(parseCmd)
	root.AddCommand(queryCmd)
	root.AddCommand(renderCmd)

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
