; 在官方规则后面，优先
["await" "break" "case" "catch" "continue" "default" "do" "else" "finally" "for" "foreach" "goto" "if" "return" "switch" "throw" "try" "when" "while" "yield"] @keyword.control
["and" "or" "not"] @keyword
(default_expression "default" @keyword)
(preproc_if "if" @keyword)
(member_access_expression expression: (identifier) @type (#match? @type "^[A-Z]"))
(member_access_expression name: (identifier) @property)
(enum_member_declaration name: (identifier) @constant)
(argument name: (identifier) @property)
(invocation_expression function: [(identifier) @function (generic_name (identifier) @function)
  (member_access_expression name: [(identifier) @function (generic_name (identifier) @function)])
  (conditional_access_expression (member_binding_expression name: (identifier) @function))])
[(method_declaration name: (identifier) @definition) (local_function_statement name: (identifier) @definition) (constructor_declaration name: (identifier) @definition)
 (destructor_declaration name: (identifier) @definition) (class_declaration name: (identifier) @definition) (interface_declaration name: (identifier) @definition)
 (struct_declaration name: (identifier) @definition) (record_declaration name: (identifier) @definition) (enum_declaration name: (identifier) @definition) (delegate_declaration name: (identifier) @definition)]
