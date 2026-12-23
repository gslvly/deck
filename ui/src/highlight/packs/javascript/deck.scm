; 在官方规则后面，优先。TypeScript 也用
["await" "break" "case" "catch" "continue" "do" "else" "finally" "for" "if" "return" "switch" "throw" "try" "while" "yield"] @keyword.control
(switch_default "default" @keyword.control)
(escape_sequence) @escape
((identifier) @constant (#match? @constant "^[A-Z][A-Z\\d_]+$"))
((identifier) @type (#match? @type "^(JSON|URL)$"))
(private_property_identifier) @property
(call_expression function: (member_expression property: (private_property_identifier) @function))
[(function_declaration name: (identifier) @definition) (generator_function_declaration name: (identifier) @definition) (function_expression name: (identifier) @definition)
 (class_declaration name: (_) @definition) (method_definition name: [(property_identifier) (private_property_identifier)] @definition)
 (variable_declarator name: (identifier) @definition value: [(function_expression) (arrow_function)])
 (pair key: (property_identifier) @definition value: [(function_expression) (arrow_function)])]
((method_definition name: (property_identifier) @keyword) (#eq? @keyword "constructor"))
