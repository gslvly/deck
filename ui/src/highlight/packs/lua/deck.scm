[(comment) (hash_bang_line)] @comment
(string) @string
(escape_sequence) @escape
[(number) (nil) (true) (false)] @number
["local" "function" "and" "or" "not" "in"] @keyword
[(break_statement) "do" "else" "elseif" "end" "for" "goto" "if" "repeat" "return" "then" "until" "while"] @keyword.control
(attribute) @keyword
((identifier) @variable.builtin (#match? @variable.builtin "^(self|_G|_ENV|_VERSION)$"))
(dot_index_expression field: (identifier) @property)
(field name: (identifier) @property)
(function_call name: [(identifier) @function (dot_index_expression field: (identifier) @function) (method_index_expression method: (identifier) @function)])
(function_declaration name: [(identifier) @definition (dot_index_expression field: (identifier) @definition) (method_index_expression method: (identifier) @definition)])
(function_declaration "end" @keyword)
(function_definition "end" @keyword)
(field name: (identifier) @definition value: (function_definition))
(assignment_statement (variable_list . name: [(identifier) @definition (dot_index_expression field: (identifier) @definition)]) (expression_list . value: (function_definition)))
