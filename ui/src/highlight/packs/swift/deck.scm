; 在官方规则后面，优先
["await" "break" "case" "continue" "fallthrough" "for" "guard" "if" "repeat" "return" "switch" "while" "do" (else) (throw_keyword) (catch_keyword) (try_operator) (default_keyword)] @keyword.control
["init" (super_expression)] @keyword
(enum_entry "case" @keyword)
(enum_entry name: (simple_identifier) @constant)
(prefix_expression operation: "." target: (simple_identifier) @constant)
((simple_identifier) @type (#match? @type "^[A-Z].*[a-z]"))
[(function_declaration name: (simple_identifier) @definition) (protocol_function_declaration name: (simple_identifier) @definition)
 (class_declaration name: (type_identifier) @definition) (protocol_declaration name: (type_identifier) @definition) (typealias_declaration name: (type_identifier) @definition)]
