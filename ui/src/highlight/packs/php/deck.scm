; 在官方规则后面，优先
["break" "case" "catch" "continue" "default" "do" "else" "elseif" "endfor" "endforeach" "endif" "endswitch" "endwhile" "exit" "finally" "for" "foreach" "goto" "if" "match" "return" "switch" "throw" "try" "while" "yield" "yield from"] @keyword.control
[(php_tag) (php_end_tag)] @keyword
(variable_name "$" @variable (name) @variable)
((variable_name) @keyword (#eq? @keyword "$this"))
((variable_name "$" @keyword (name) @keyword) @_name (#eq? @_name "$this"))
(escape_sequence) @escape
(argument name: (name) @property)
[(base_clause (name) @type) (class_interface_clause (name) @type) (use_declaration (name) @type) (class_constant_access_expression . (name) @type) (attribute (name) @attribute)]
(binary_expression operator: "instanceof" right: (name) @type)
(enum_case "case" @keyword)
(enum_case name: (name) @constant)
[(function_definition name: (name) @definition) (method_declaration name: (name) @definition) (class_declaration name: (name) @definition)
 (interface_declaration name: (name) @definition) (trait_declaration name: (name) @definition) (enum_declaration name: (name) @definition)]
