package scpt

// Syntax tree node types: the type byte of a 0x0d record. See
// docs/applescript/syntax-tree.md.
const (
	// Statements.
	nodeBlock       = 'k' // [line list]
	nodeLine        = 'l' // [statement, comment, comment text]
	nodeSet         = 'r' // set: [value, target]
	nodeCopy        = 's' // copy: [value, target]
	nodeReturn      = 'L' // [value]
	nodeIf          = 'Z' // [condition, then, else-if chain, else]
	nodeTell        = 'O' // [body, target]
	nodeTry         = 'Q' // [body, on error clause, handler body]
	nodeError       = 'R' // [_, message, labeled parameters]
	nodeExitRepeat  = 'S'
	nodeRepeat      = 'T' // [body]
	nodeRepeatTimes = 'U' // [body, count]
	nodeRepeatWhile = 'V' // [body, condition]
	nodeRepeatUntil = 'W' // [body, condition]
	nodeRepeatIn    = 'X' // repeat with x in: [body, variable, list]
	nodeRepeatFrom  = 'Y' // repeat with x from: [body, variable, from, to, by]
	nodeConsider    = 'P' // considering/ignoring: [body, considered, ignored]
	nodeTimeout     = 't' // with timeout: [body, seconds]
	nodeTransaction = 'u' // with transaction: [body, session]
	nodeUsingTerms  = 'w' // using terms from: [body, application]
	nodeUse         = 'x' // use: [name, target, options]
	nodeHandler     = 'i' // [signature, body]
	nodeScript      = 'h' // script object: [name, body]
	nodeProperty    = 'j' // [name, initial value]
	nodeGlobal      = 'p' // [names]
	nodeLocal       = 'q' // [names]

	// Expressions.
	nodeCall          = 'I' // command or handler call: [name, direct or positional, labeled]
	nodeContinue      = 'M' // continue: [call]
	nodeGet           = 'e' // explicit get: [value]
	nodeLiteral       = 'm' // [value]
	nodeVar           = 'o' // [identifier]
	nodeMe            = 'f'
	nodeIt            = 'g'
	nodeList          = 'J' // {…}: [cells]
	nodeLinkedList    = 'v' // […]: [cells]
	nodeRecord        = 'K' // [cells of key, value, next]
	nodeCoerce        = 'c' // as: [value, class]
	nodeNegate        = 'd' // unary minus: [value]
	nodeNot           = 'H' // [value]
	nodeRefTo         = 'N' // a reference to: [value]
	nodeOptionalParam = '~' // made by the bytecode decompiler: x : default

	// References.
	nodeOf        = 'n' // x of y: [part, container]
	nodeProp      = '1' // property or class as a value: [term]
	nodeEvery     = '2' // [class]
	nodeSome      = '3' // [class]
	nodeIndex     = '4' // x 3: [class, index]
	nodeKey       = '5' // x id 3, x named "a": [class, value, key form]
	nodeWhose     = '6' // [reference, condition]
	nodeRange     = '7' // x 1 thru 3: [class, start, end]
	nodeBefore    = '8' // [class]
	nodeAfter     = '9' // [class]
	nodeBeginning = ':'
	nodeEnd       = ';'
	nodeMiddle    = '<' // [class]

	// Operators: [left, right].
	nodePow        = 'a'
	nodeMul        = ']'
	nodeDiv        = '^'
	nodeIntDiv     = '_'
	nodeMod        = '`'
	nodeAdd        = '['
	nodeSub        = '\\'
	nodeConcat     = 'b'
	nodeLT         = 'A'
	nodeLE         = 'B'
	nodeGT         = '?'
	nodeGE         = '@'
	nodeEq         = '='
	nodeNE         = '>'
	nodeStartsWith = 'C'
	nodeEndsWith   = 'D'
	nodeContains   = 'E'
	nodeAnd        = 'F'
	nodeOr         = 'G'
)
