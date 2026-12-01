package file

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

// EndOfLine represents a line ending mode defined in .editorconfig.
type EndOfLine int

const (
	EndOfLineUnset EndOfLine = iota
	EndOfLineLF
	EndOfLineCRLF
	EndOfLineCR
)

type editorConfigSection struct {
	pattern      *globMatcher
	hasEndOfLine bool
	endOfLine    EndOfLine
}

// EditorConfig holds parsed section rules from a .editorconfig file.
type EditorConfig struct {
	sections []editorConfigSection
}

// LoadEditorConfig loads and parses .editorconfig from dir.
// If no .editorconfig exists in dir, it returns (nil, false, nil).
func LoadEditorConfig(dir string) (*EditorConfig, bool, error) {
	path := filepath.Join(dir, ".editorconfig")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("read .editorconfig: %w", err)
	}

	ec, err := ParseEditorConfig(data)
	if err != nil {
		return nil, false, fmt.Errorf("parse .editorconfig: %w", err)
	}

	return ec, true, nil
}

// ParseEditorConfig parses raw .editorconfig file contents.
func ParseEditorConfig(data []byte) (*EditorConfig, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	ec := &EditorConfig{}
	var current *editorConfigSection

	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}

		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			rawPattern := trimmed[1 : len(trimmed)-1]
			if rawPattern == "" {
				current = nil
				continue
			}

			ec.sections = append(ec.sections, editorConfigSection{pattern: compileGlob(rawPattern)})
			current = &ec.sections[len(ec.sections)-1]
			continue
		}

		if current == nil {
			continue
		}

		key, val, ok := strings.Cut(trimmed, "=")
		if !ok {
			continue
		}

		key = strings.ToLower(strings.TrimSpace(key))
		val = strings.ToLower(strings.TrimSpace(val))

		if key == "end_of_line" {
			switch val {
			case "lf":
				current.hasEndOfLine = true
				current.endOfLine = EndOfLineLF
			case "crlf":
				current.hasEndOfLine = true
				current.endOfLine = EndOfLineCRLF
			case "cr":
				current.hasEndOfLine = true
				current.endOfLine = EndOfLineCR
			case "unset":
				current.hasEndOfLine = true
				current.endOfLine = EndOfLineUnset
			}
		}
	}

	return ec, nil
}

// EndOfLineForFile resolves the effective end_of_line rule for filePath relative to root.
// The second return value is false if no matching section sets end_of_line.
func (ec *EditorConfig) EndOfLineForFile(root, filePath string) (EndOfLine, bool) {
	if ec == nil {
		return EndOfLineUnset, false
	}

	absRoot, err := filepath.Abs(root)
	if err != nil {
		return EndOfLineUnset, false
	}

	var absFile string
	if filepath.IsAbs(filePath) || (len(filePath) > 0 && (os.IsPathSeparator(filePath[0]) || filepath.VolumeName(filePath) != "")) {
		resolved, err := filepath.Abs(filePath)
		if err != nil {
			return EndOfLineUnset, false
		}
		absFile = filepath.Clean(resolved)
	} else {
		absFile = filepath.Clean(filepath.Join(absRoot, filePath))
	}

	rel, err := filepath.Rel(absRoot, absFile)
	if err != nil {
		return EndOfLineUnset, false
	}

	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return EndOfLineUnset, false
	}

	var result EndOfLine
	matched := false
	for _, sec := range ec.sections {
		if sec.hasEndOfLine && sec.pattern.match(rel) {
			result = sec.endOfLine
			matched = true
		}
	}

	return result, matched
}

func hasUnescapedSlash(pattern string) bool {
	for i := 0; i < len(pattern); {
		if pattern[i] == '\\' {
			if i+1 < len(pattern) {
				_, size := utf8.DecodeRuneInString(pattern[i+1:])
				i += 1 + size
			} else {
				i++
			}
			continue
		}
		if pattern[i] == '/' {
			return true
		}
		_, size := utf8.DecodeRuneInString(pattern[i:])
		i += size
	}
	return false
}

type globOp uint8

const (
	opLiteral globOp = iota
	opAny
	opAnyNonSlash
	opCharClass
	opIntRange
	opSplit
	opJump
	opMatch
)

type runeRange struct {
	lo rune
	hi rune
}

type charClass struct {
	negated bool
	ranges  []runeRange
}

func (cc charClass) matches(r rune) bool {
	if cc.negated && r == '/' {
		return false
	}
	inRange := false
	for _, rr := range cc.ranges {
		if r >= rr.lo && r <= rr.hi {
			inRange = true
			break
		}
	}
	if cc.negated {
		return !inRange
	}
	return inRange
}

type globInst struct {
	op   globOp
	lit  string
	cc   charClass
	min  int64
	max  int64
	out  int
	out1 int
}

type globMatcher struct {
	insts []globInst
}

type globCompiler struct {
	insts []globInst
}

func (c *globCompiler) emit(inst globInst) int {
	c.insts = append(c.insts, inst)
	return len(c.insts) - 1
}

func (c *globCompiler) emitStar(op globOp) {
	loop := len(c.insts)
	splitIdx := c.emit(globInst{op: opSplit, out: loop + 1})
	c.emit(globInst{op: op})
	c.emit(globInst{op: opJump, out: loop})
	c.insts[splitIdx].out1 = len(c.insts)
}

func (c *globCompiler) emitOptionalAnyPrefix() {
	// Matches (?:.*/)?
	entrySplit := c.emit(globInst{op: opSplit})
	loop := len(c.insts)
	loopSplit := c.emit(globInst{op: opSplit, out1: loop + 1})
	c.emit(globInst{op: opAny})
	c.emit(globInst{op: opJump, out: loop})
	slashIdx := c.emit(globInst{op: opLiteral, lit: "/"})
	c.insts[loopSplit].out = slashIdx
	after := len(c.insts)
	c.insts[entrySplit].out = after
	c.insts[entrySplit].out1 = loop
}

func compileGlob(pattern string) *globMatcher {
	c := &globCompiler{}

	if !hasUnescapedSlash(pattern) {
		c.emitOptionalAnyPrefix()
	} else if strings.HasPrefix(pattern, "/") {
		pattern = pattern[1:]
	}

	c.emitGlob(pattern)
	c.emit(globInst{op: opMatch})

	return &globMatcher{insts: c.insts}
}

func (c *globCompiler) emitGlob(pattern string) {
	for i := 0; i < len(pattern); {
		switch pattern[i] {
		case '\\':
			if i+1 < len(pattern) {
				r, size := utf8.DecodeRuneInString(pattern[i+1:])
				c.emit(globInst{op: opLiteral, lit: string(r)})
				i += 1 + size
			} else {
				c.emit(globInst{op: opLiteral, lit: `\`})
				i++
			}

		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				j := i + 2
				for j < len(pattern) && pattern[j] == '*' {
					j++
				}
				if j < len(pattern) && pattern[j] == '/' {
					c.emitOptionalAnyPrefix()
					i = j + 1
				} else {
					c.emitStar(opAny)
					i = j
				}
			} else {
				c.emitStar(opAnyNonSlash)
				i++
			}

		case '?':
			c.emit(globInst{op: opAnyNonSlash})
			i++

		case '[':
			endIdx, negated := findClosingBracket(pattern, i)
			if endIdx == -1 {
				c.emit(globInst{op: opLiteral, lit: "["})
				i++
				continue
			}

			innerStart := i + 1
			if negated {
				innerStart++
			}
			cc := parseCharClass(pattern[innerStart:endIdx], negated)
			c.emit(globInst{op: opCharClass, cc: cc})
			i = endIdx + 1

		case '{':
			closeIdx, commas := findClosingBrace(pattern, i)
			if closeIdx != -1 {
				if len(commas) > 0 {
					c.emitBraceAlts(pattern, i, closeIdx, commas)
					i = closeIdx + 1
					continue
				}

				if minVal, maxVal, ok := parseIntRange(pattern[i+1 : closeIdx]); ok {
					c.emit(globInst{op: opIntRange, min: minVal, max: maxVal})
					i = closeIdx + 1
					continue
				}
			}

			c.emit(globInst{op: opLiteral, lit: "{"})
			i++

		default:
			r, size := utf8.DecodeRuneInString(pattern[i:])
			c.emit(globInst{op: opLiteral, lit: string(r)})
			i += size
		}
	}
}

func (c *globCompiler) emitBraceAlts(pattern string, openIdx, closeIdx int, commas []int) {
	alts := make([]string, 0, len(commas)+1)
	start := openIdx + 1
	for _, comma := range commas {
		alts = append(alts, pattern[start:comma])
		start = comma + 1
	}
	alts = append(alts, pattern[start:closeIdx])

	jumpsToEnd := make([]int, 0, len(alts)-1)
	prevSplit := -1

	for idx, alt := range alts {
		if idx < len(alts)-1 {
			splitIdx := c.emit(globInst{op: opSplit, out: len(c.insts) + 1})
			if prevSplit != -1 {
				c.insts[prevSplit].out1 = splitIdx
			}
			prevSplit = splitIdx
		} else if prevSplit != -1 {
			c.insts[prevSplit].out1 = len(c.insts)
		}

		c.emitGlob(alt)
		if idx < len(alts)-1 {
			jumpsToEnd = append(jumpsToEnd, c.emit(globInst{op: opJump}))
		}
	}

	endPC := len(c.insts)
	for _, j := range jumpsToEnd {
		c.insts[j].out = endPC
	}
}

func (g *globMatcher) match(s string) bool {
	if g == nil || len(g.insts) == 0 {
		return false
	}

	numInsts := len(g.insts)
	stride := len(s) + 1
	visited := make([]uint64, (numInsts*stride+63)/64)

	type nfaState struct {
		pc  int
		pos int
	}
	stack := make([]nfaState, 0, 32)
	push := func(pc, pos int) {
		idx := pc*stride + pos
		word, bit := idx/64, uint(idx%64)
		if visited[word]&(1<<bit) != 0 {
			return
		}
		visited[word] |= 1 << bit
		stack = append(stack, nfaState{pc: pc, pos: pos})
	}

	push(0, 0)
	for len(stack) > 0 {
		st := stack[len(stack)-1]
		stack = stack[:len(stack)-1]

		inst := g.insts[st.pc]
		switch inst.op {
		case opMatch:
			if st.pos == len(s) {
				return true
			}

		case opSplit:
			push(inst.out1, st.pos)
			push(inst.out, st.pos)

		case opJump:
			push(inst.out, st.pos)

		case opLiteral:
			if strings.HasPrefix(s[st.pos:], inst.lit) {
				push(st.pc+1, st.pos+len(inst.lit))
			}

		case opAny:
			if st.pos < len(s) {
				_, size := utf8.DecodeRuneInString(s[st.pos:])
				push(st.pc+1, st.pos+size)
			}

		case opAnyNonSlash:
			if st.pos < len(s) && s[st.pos] != '/' {
				_, size := utf8.DecodeRuneInString(s[st.pos:])
				push(st.pc+1, st.pos+size)
			}

		case opCharClass:
			if st.pos < len(s) {
				r, size := utf8.DecodeRuneInString(s[st.pos:])
				if inst.cc.matches(r) {
					push(st.pc+1, st.pos+size)
				}
			}

		case opIntRange:
			if st.pos >= len(s) {
				continue
			}
			switch {
			case s[st.pos] == '0':
				if inst.min <= 0 && 0 <= inst.max {
					push(st.pc+1, st.pos+1)
				}
			case s[st.pos] >= '1' && s[st.pos] <= '9':
				var val int64
				for end := st.pos; end < len(s) && s[end] >= '0' && s[end] <= '9'; end++ {
					d := int64(s[end] - '0')
					if val > (math.MaxInt64-d)/10 {
						break
					}
					val = val*10 + d
					if val > inst.max {
						break
					}
					if val >= inst.min {
						push(st.pc+1, end+1)
					}
				}
			case s[st.pos] == '-' && st.pos+1 < len(s) && s[st.pos+1] >= '1' && s[st.pos+1] <= '9':
				var val int64
				for end := st.pos + 1; end < len(s) && s[end] >= '0' && s[end] <= '9'; end++ {
					d := int64(s[end] - '0')
					if val < (math.MinInt64+d)/10 {
						break
					}
					val = val*10 - d
					if val < inst.min {
						break
					}
					if val <= inst.max {
						push(st.pc+1, end+1)
					}
				}
			}
		}
	}

	return false
}

func findClosingBracket(pattern string, openIdx int) (int, bool) {
	j := openIdx + 1
	negated := j < len(pattern) && pattern[j] == '!'
	if negated {
		j++
	}
	if j < len(pattern) && pattern[j] == ']' {
		j++
	}

	for j < len(pattern) {
		if pattern[j] == '\\' && j+1 < len(pattern) {
			_, size := utf8.DecodeRuneInString(pattern[j+1:])
			j += 1 + size
			continue
		}
		if pattern[j] == ']' {
			return j, negated
		}
		_, size := utf8.DecodeRuneInString(pattern[j:])
		j += size
	}

	return -1, false
}

func nextClassRune(inner string, k int) (rune, int) {
	if inner[k] == '\\' && k+1 < len(inner) {
		r, size := utf8.DecodeRuneInString(inner[k+1:])
		return r, k + 1 + size
	}
	r, size := utf8.DecodeRuneInString(inner[k:])
	return r, k + size
}

func parseCharClass(inner string, negated bool) charClass {
	var ranges []runeRange
	for k := 0; k < len(inner); {
		r1, k1 := nextClassRune(inner, k)
		if k1 < len(inner) && inner[k1] == '-' && k1+1 < len(inner) {
			r2, k2 := nextClassRune(inner, k1+1)
			if r1 <= r2 {
				ranges = append(ranges, runeRange{lo: r1, hi: r2})
			}
			k = k2
			continue
		}
		ranges = append(ranges, runeRange{lo: r1, hi: r1})
		k = k1
	}
	return charClass{negated: negated, ranges: ranges}
}

func findClosingBrace(pattern string, openIdx int) (int, []int) {
	depth := 1
	var commas []int

	for j := openIdx + 1; j < len(pattern); {
		if pattern[j] == '\\' && j+1 < len(pattern) {
			_, size := utf8.DecodeRuneInString(pattern[j+1:])
			j += 1 + size
			continue
		}

		switch pattern[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j, commas
			}
		case ',':
			if depth == 1 {
				commas = append(commas, j)
			}
		}

		_, size := utf8.DecodeRuneInString(pattern[j:])
		j += size
	}

	return -1, nil
}

func parseRangeBound(s string) (int64, bool) {
	if s == "" {
		return 0, false
	}
	start := 0
	if s[0] == '-' {
		start = 1
	}
	if start >= len(s) {
		return 0, false
	}
	for i := start; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseIntRange(inner string) (int64, int64, bool) {
	left, right, ok := strings.Cut(inner, "..")
	if !ok {
		return 0, 0, false
	}

	n1, ok1 := parseRangeBound(left)
	n2, ok2 := parseRangeBound(right)
	if !ok1 || !ok2 {
		return 0, 0, false
	}

	if n1 > n2 {
		n1, n2 = n2, n1
	}

	return n1, n2, true
}
