(comment) @comment
[(string) (bare_string) (subshell) (heredoc_body) (heredoc_beginning) (character) (string_array) (regex)] @string
[(simple_symbol) (delimited_symbol) (bare_symbol) (symbol_array)] @constant
(hash_key_symbol) @property
(escape_sequence) @escape
(interpolation) @none
[(integer) (float) (rational) (complex) (nil) (true) (false)] @number
[(self) (super) (file) (line) (encoding)] @variable.builtin
["alias" "and" "class" "def" "defined?" "do" "end" "in" "module" "not" "or" "undef" "BEGIN" "END"] @keyword
["begin" "break" "case" "else" "elsif" "ensure" "for" "if" "next" "redo" "rescue" "retry" "return" "then" "unless" "until" "when" "while" "yield"] @keyword.control
[(if "end" @keyword.control) (unless "end" @keyword.control) (case "end" @keyword.control) (begin "end" @keyword.control)]
[(instance_variable) (class_variable) (global_variable)] @property
(constant) @type
((constant) @constant (#match? @constant "^[A-Z][A-Z\\d_]+$"))
(call receiver: (_) method: (identifier) @function)
(call method: (identifier) @function arguments: (_))
((identifier) @keyword (#match? @keyword "^(include|extend|prepend|attr_reader|attr_writer|attr_accessor|private|protected|public|module_function|require|require_relative)$"))
((identifier) @keyword.control (#eq? @keyword.control "raise"))
[(method name: (_) @definition) (singleton_method name: (_) @definition) (class name: (_) @definition) (module name: (_) @definition)]
