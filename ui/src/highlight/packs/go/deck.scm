(identifier) @variable
(field_identifier) @property
(type_identifier) @type
(package_identifier) @namespace
(comment) @comment
[(interpreted_string_literal) (raw_string_literal) (rune_literal)] @string
(escape_sequence) @escape
[(int_literal) (float_literal) (imaginary_literal) (true) (false) (nil) (iota)] @number
["chan" "const" "func" "import" "interface" "map" "package" "struct" "type" "var"] @keyword
["break" "case" "continue" "default" "defer" "else" "fallthrough" "for" "go" "goto" "if" "range" "return" "select" "switch"] @keyword.control
(call_expression function: [(identifier) @function (selector_expression field: (field_identifier) @function)])
[(function_declaration name: (identifier) @definition) (method_declaration name: (field_identifier) @definition) (method_elem name: (field_identifier) @definition)
 (type_spec name: (type_identifier) @definition) (type_alias name: (type_identifier) @definition)]
