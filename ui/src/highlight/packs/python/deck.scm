(comment) @comment
(string) @string
(escape_sequence) @escape
(interpolation) @none
[(integer) (float) (none) (true) (false) (ellipsis)] @number
["and" "as" "async" "class" "def" "del" "from" "global" "import" "in" "is" "is not" "lambda" "nonlocal" "not" "not in" "or"] @keyword
["assert" "await" "break" "case" "continue" "elif" "else" "except" "finally" "for" "if" "match" "pass" "raise" "return" "try" "while" "with" "yield"] @keyword.control
[(for_statement "in" @keyword.control) (for_in_clause "in" @keyword.control)]
(attribute attribute: (identifier) @property)
(keyword_argument name: (identifier) @property)
(call function: [(identifier) @function (attribute attribute: (identifier) @function)])
((identifier) @type (#match? @type "^_?[A-Z].*[a-z]"))
((identifier) @constant (#match? @constant "^_?[A-Z][A-Z\\d_]+$"))
((identifier) @variable.builtin (#match? @variable.builtin "^(self|cls)$"))
[(type (identifier) @type) (generic_type (identifier) @type)]
[(decorator "@" @attribute) (decorator (identifier) @attribute) (decorator (attribute (identifier) @attribute)) (decorator (call function: [(identifier) @attribute (attribute (identifier) @attribute)]))]
(function_definition name: (identifier) @definition)
(class_definition name: (identifier) @definition)
