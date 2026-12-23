; 在官方规则后面，优先
(jump_expression) @none
[(jump_expression ["return" "return@" "throw" "break" "continue"]) "for" "do" "while" "if" "else" "when" "try" "catch" "finally"] @keyword.control
["as" "as?" "is" "in" "constructor" "init" "by" "companion" "where" "package"] @keyword
(getter "get" @keyword)
(setter "set" @keyword)
((simple_identifier) @type (#match? @type "^[A-Z].*[a-z]"))
((simple_identifier) @constant (#match? @constant "^[A-Z][A-Z\\d_]+$"))
(value_argument . (simple_identifier) @property . "=")
[(function_declaration . (simple_identifier) @definition) (function_declaration (simple_identifier) @definition) (class_declaration (type_identifier) @definition) (object_declaration (type_identifier) @definition)]
